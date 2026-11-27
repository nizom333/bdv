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
	// В папке live есть что-то кроме удалённого проекта: это не пустая точка монтирования.
	if err := os.Mkdir(filepath.Join(live, "сосед"), 0o755); err != nil {
		t.Fatal(err)
	}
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

// Похоже на отключённый диск — вид ждёт 90 дней, даже если родитель папки проекта на
// месте: проект — корень тома (родитель Volumes, mnt, media), или родитель — пустая
// папка (точка монтирования Linux без диска).
func TestPruneMountPoints(t *testing.T) {
	dir, base := t.TempDir(), t.TempDir()
	for _, d := range []string{"Volumes/Другой", "mnt/usb"} {
		if err := os.MkdirAll(filepath.Join(base, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	projects := []string{
		filepath.Join(base, "Volumes", "Диск"),    // корень тома
		filepath.Join(base, "mnt", "usb", "proj"), // пустая точка монтирования
	}
	for _, p := range projects {
		if err := Save(File(dir, p), State{Project: p}); err != nil {
			t.Fatal(err)
		}
	}
	Prune(dir)
	for _, p := range projects {
		if _, err := os.Stat(File(dir, p)); err != nil {
			t.Errorf("%s: вид удалён сразу: %v", p, err)
		}
	}
}

// Touch отмечает, что проект открывали: 90 дней считаются от последнего открытия,
// а не от последней смены вида.
func TestTouch(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(t.TempDir(), "Volumes", "Диск", "proj")
	f := File(dir, p)
	if err := Save(f, State{Project: p}); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-100 * 24 * time.Hour)
	if err := os.Chtimes(f, old, old); err != nil {
		t.Fatal(err)
	}
	Touch(f)
	Prune(dir)
	if _, err := os.Stat(f); err != nil {
		t.Fatalf("вид недавно открытого проекта удалён: %v", err)
	}
}
