package files

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// Пути: config.json и папка состояния — по XDG, иначе в home; файл проекта — имя папки
// и хеш пути, у «a-b» и «a/b» разные, небезопасные символы заменены.
func TestPaths(t *testing.T) {
	env := map[string]string{}
	getenv := func(k string) string { return env[k] }
	if got := ConfigPath(getenv, "/h"); got != "/h/.config/bdv/config.json" {
		t.Fatalf("config = %q", got)
	}
	if got := StateDir(getenv, "/h"); got != "/h/.local/state/bdv/projects" {
		t.Fatalf("state = %q", got)
	}
	env["XDG_CONFIG_HOME"], env["XDG_STATE_HOME"] = "/x", "/s"
	if got := ConfigPath(getenv, "/h"); got != "/x/bdv/config.json" {
		t.Fatalf("xdg config = %q", got)
	}
	dir := StateDir(getenv, "/h")
	if dir != "/s/bdv/projects" {
		t.Fatalf("xdg state = %q", dir)
	}
	a, b := ProjectFile(dir, "/p/a-b", ".json"), ProjectFile(dir, "/p/a/b", ".json")
	if a == b || filepath.Dir(a) != dir || !strings.HasPrefix(filepath.Base(a), "a-b-") || !strings.HasSuffix(a, ".json") {
		t.Fatalf("files: %s %s", a, b)
	}
	if c := ProjectFile(dir, "/p/проект", ".view.json"); strings.ContainsAny(filepath.Base(c), "/ проект") || !strings.HasSuffix(c, ".view.json") {
		t.Fatalf("unsafe name: %s", c)
	}
}

// WriteAtomic пишет файл целиком (папки создаются) и не оставляет временных файлов.
func TestWriteAtomic(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a", "b")
	p := filepath.Join(dir, "x.json")
	for _, body := range []string{"one\n", "two\n"} {
		if err := WriteAtomic(p, []byte(body)); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(p); string(b) != body {
			t.Fatalf("content %q, want %q", b, body)
		}
	}
	if es, _ := os.ReadDir(dir); len(es) != 1 {
		t.Fatalf("leftovers: %v", es)
	}
}

// Разделы config.json: чтение отсутствующего — без ошибки, запись сохраняет прочие
// разделы, битый файл не затирается.
func TestSections(t *testing.T) {
	p := filepath.Join(t.TempDir(), "bdv", "config.json")
	var v map[string]string
	if err := LoadSection(p, "keys", &v); err != nil || v != nil {
		t.Fatalf("missing: %v %v", v, err)
	}
	if err := SaveSection(p, "keys", map[string]string{"copy_id": "i"}); err != nil {
		t.Fatal(err)
	}
	if err := SaveSection(p, "agent", map[string]string{"command": "/go"}); err != nil {
		t.Fatal(err)
	}
	if err := LoadSection(p, "keys", &v); err != nil || v["copy_id"] != "i" {
		t.Fatalf("keys: %v %v", v, err)
	}
	if err := os.WriteFile(p, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SaveSection(p, "keys", v); err == nil {
		t.Fatal("broken file overwritten")
	}
	if b, _ := os.ReadFile(p); string(b) != "{" {
		t.Fatalf("broken file changed: %q", b)
	}
}

// Два bdv пишут разные разделы одновременно — ни один раздел не теряется: чтение,
// правка и запись идут под блокировкой файла.
func TestSaveSectionConcurrent(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	const n = 12
	var wg sync.WaitGroup
	errs := make(chan error, n*5)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range 5 {
				errs <- SaveSection(p, fmt.Sprintf("s%d", i), j)
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	var top map[string]int
	b, _ := os.ReadFile(p)
	if err := json.Unmarshal(b, &top); err != nil {
		t.Fatal(err)
	}
	for i := range n {
		if top[fmt.Sprintf("s%d", i)] != 4 {
			t.Fatalf("section s%d lost: %s", i, b)
		}
	}
	if _, err := os.Stat(p + ".lock"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("lock left behind: %v", err)
	}
}

// Блокировка от упавшего bdv (старше lockStale) снимается; свежая чужая — запись ждёт
// и отказывает, а не пишет мимо неё.
func TestSaveSectionLock(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	old := time.Now().Add(-time.Hour)
	if err := os.WriteFile(p+".lock", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p+".lock", old, old); err != nil {
		t.Fatal(err)
	}
	if err := SaveSection(p, "keys", 1); err != nil {
		t.Fatalf("stale lock: %v", err)
	}
	prev := lockWait
	lockWait = 50 * time.Millisecond
	t.Cleanup(func() { lockWait = prev })
	if err := os.WriteFile(p+".lock", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SaveSection(p, "keys", 2); !errors.Is(err, ErrLocked) {
		t.Fatalf("fresh lock: %v", err)
	}
	var v int
	if err := LoadSection(p, "keys", &v); err != nil || v != 1 {
		t.Fatalf("written past the lock: %d %v", v, err)
	}
}

// Зависшую блокировку не удалось снять (нет прав, её держит другая программа) — запись
// отказывает через lockWait, а не крутится вечно.
func TestSaveSectionLockNotRemovable(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	// Непустая папка на месте блокировки: os.Remove её не удалит.
	if err := os.MkdirAll(filepath.Join(p+".lock", "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(p+".lock", old, old); err != nil {
		t.Fatal(err)
	}
	prev := lockWait
	lockWait = 50 * time.Millisecond
	t.Cleanup(func() { lockWait = prev })
	done := make(chan error, 1)
	go func() { done <- SaveSection(p, "keys", 1) }()
	select {
	case err := <-done:
		if !errors.Is(err, ErrLocked) {
			t.Fatalf("err = %v, want ErrLocked", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("SaveSection hangs on a lock it cannot remove")
	}
}

// Файлы bdv — только владельцу: в записях отправок id сессий и пути проектов.
func TestWriteAtomicPrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("права unix")
	}
	p := filepath.Join(t.TempDir(), "x.json")
	if err := WriteAtomic(p, []byte("{}\n")); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(p); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v %v", st.Mode(), err)
	}
}

// Временные файлы WriteAtomic, забытые упавшим bdv, убирает RemoveStaleTemps; свежие
// (их может писать другой bdv) и прочие файлы папки — нет.
func TestRemoveStaleTemps(t *testing.T) {
	dir := t.TempDir()
	keep := filepath.Join(dir, "a-1.json")
	if err := WriteAtomic(keep, []byte("{}\n")); err != nil {
		t.Fatal(err)
	}
	oldTmp, newTmp := filepath.Join(dir, ".a-1.json-1.tmp"), filepath.Join(dir, ".a-1.json-2.tmp")
	for _, p := range []string{oldTmp, newTmp} {
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-2 * time.Hour)
	for _, p := range []string{oldTmp, keep} {
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	RemoveStaleTemps(dir)
	for p, want := range map[string]bool{keep: true, oldTmp: false, newTmp: true} {
		if _, err := os.Stat(p); (err == nil) != want {
			t.Errorf("%s: есть=%v, нужно %v", filepath.Base(p), err == nil, want)
		}
	}
}
