package view

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Вид сохраняется и читается обратно; файла нет — ok=false; битый файл — тоже ok=false.
func TestSaveLoad(t *testing.T) {
	dir := t.TempDir()
	p := File(dir, "/work/app")
	if _, ok := Load(p); ok {
		t.Fatal("нет файла — ok должно быть false")
	}
	s := State{Project: "/work/app", Tab: "specs", Hidden: []string{"deferred"}, ShowClosed: true, GroupByPriority: true}
	if err := Save(p, s); err != nil {
		t.Fatal(err)
	}
	got, ok := Load(p)
	if !ok || !reflect.DeepEqual(got, s) {
		t.Fatalf("got %+v ok %v", got, ok)
	}
	if err := os.WriteFile(p, []byte("{битый"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := Load(p); ok {
		t.Fatal("битый файл — ok должно быть false")
	}
}

// Файл вида — рядом с записями отправок проекта: <папка>-<хеш>.view.json; у разных
// проектов разные файлы.
func TestFile(t *testing.T) {
	a, b := File("/s", "/work/app"), File("/s", "/other/app")
	if filepath.Dir(a) != "/s" || !strings.HasPrefix(filepath.Base(a), "app-") || !strings.HasSuffix(a, ".view.json") {
		t.Fatalf("a = %s", a)
	}
	if a == b {
		t.Fatalf("одинаковые файлы у разных проектов: %s", a)
	}
}

// Prune удаляет файлы вида проектов, которых нет на диске, и битые; чужие файлы папки
// (записи отправок, очередь) не трогает.
func TestPrune(t *testing.T) {
	dir := t.TempDir()
	live := t.TempDir()
	keep, gone := File(dir, live), File(dir, filepath.Join(live, "нет"))
	for _, s := range []State{{Project: live}, {Project: filepath.Join(live, "нет")}} {
		if err := Save(File(dir, s.Project), s); err != nil {
			t.Fatal(err)
		}
	}
	broken := filepath.Join(dir, "x-00000000.view.json")
	other := filepath.Join(dir, "x-00000000.json")
	for _, p := range []string{broken, other} {
		if err := os.WriteFile(p, []byte("{"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	oldTmp, newTmp := filepath.Join(dir, ".view-1.json"), filepath.Join(dir, ".view-2.json")
	for _, p := range []string{oldTmp, newTmp} {
		if err := os.WriteFile(p, []byte("{"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	hourAgo := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(oldTmp, hourAgo, hourAgo); err != nil {
		t.Fatal(err)
	}
	Prune(dir)
	for p, want := range map[string]bool{keep: true, gone: false, broken: false, other: true, oldTmp: false, newTmp: true} {
		if _, err := os.Stat(p); (err == nil) != want {
			t.Errorf("%s: есть=%v, нужно %v", filepath.Base(p), err == nil, want)
		}
	}
}

// Папки проекта нет вместе с родителем — похоже на отключённый диск: свежий вид
// остаётся, вид, не тронутый 90 дней, удаляется.
func TestPruneUnmounted(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(t.TempDir(), "Volumes", "Диск") // нет на диске
	fresh, stale := filepath.Join(root, "a"), filepath.Join(root, "b")
	for _, p := range []string{fresh, stale} {
		if err := Save(File(dir, p), State{Project: p}); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-91 * 24 * time.Hour)
	if err := os.Chtimes(File(dir, stale), old, old); err != nil {
		t.Fatal(err)
	}
	Prune(dir)
	if _, err := os.Stat(File(dir, fresh)); err != nil {
		t.Errorf("свежий вид проекта на отключённом диске удалён: %v", err)
	}
	if _, err := os.Stat(File(dir, stale)); err == nil {
		t.Error("вид, не тронутый 90 дней, остался")
	}
}
