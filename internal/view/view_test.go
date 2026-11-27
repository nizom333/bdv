package view

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Вид сохраняется и читается обратно. Нет файла — ErrNotExist, битый — ErrBroken,
// не прочитался — другая ошибка: main отличает «вида нет» от «вид есть, но недоступен».
func TestSaveLoad(t *testing.T) {
	dir := t.TempDir()
	p := File(dir, "/work/app")
	if _, err := Load(p); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("нет файла: %v", err)
	}
	s := State{Project: "/work/app", Tab: "specs", Hidden: []string{"deferred"}, ShowClosed: true, GroupByPriority: true}
	if err := Save(p, s); err != nil {
		t.Fatal(err)
	}
	got, err := Load(p)
	if err != nil || !reflect.DeepEqual(got, s) {
		t.Fatalf("got %+v err %v", got, err)
	}
	if err := os.WriteFile(p, []byte("{битый"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(p); !errors.Is(err, ErrBroken) {
		t.Fatalf("битый файл: %v", err)
	}
	if err := os.Chmod(p, 0o000); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadFile(p); err == nil {
		t.Skip("файл читается и без прав (root)")
	}
	if _, err := Load(p); err == nil || errors.Is(err, ErrBroken) || errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("нечитаемый файл: %v", err)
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
	// Временные файлы записи (files.WriteAtomic): свежий может писать другой bdv.
	oldTmp, newTmp := filepath.Join(dir, ".a-1.view.json-1.tmp"), filepath.Join(dir, ".a-1.json-2.tmp")
	for _, p := range []string{oldTmp, newTmp} {
		if err := os.WriteFile(p, []byte("{"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Проект в папке «.view»: его файл вида — не временный, хоть имя и с точки.
	dot := filepath.Join(live, ".view")
	if err := os.Mkdir(dot, 0o755); err != nil {
		t.Fatal(err)
	}
	dotView := File(dir, dot)
	if err := Save(dotView, State{Project: dot}); err != nil {
		t.Fatal(err)
	}
	hourAgo := time.Now().Add(-2 * time.Hour)
	for _, p := range []string{oldTmp, dotView} {
		if err := os.Chtimes(p, hourAgo, hourAgo); err != nil {
			t.Fatal(err)
		}
	}
	Prune(dir)
	for p, want := range map[string]bool{keep: true, gone: false, broken: false, other: true, oldTmp: false, newTmp: true, dotView: true} {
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
// месте: проект — корень тома (родитель — каталог томов от корня или /media/<user>),
// или родитель — пустая папка (точка монтирования Linux без диска). Папка с именем
// media не у корня — обычная папка: удалённый из неё проект убирается сразу.
func TestPruneMountPoints(t *testing.T) {
	dir, base := t.TempDir(), t.TempDir()
	vols, media := filepath.Join(base, "Volumes"), filepath.Join(base, "media")
	m := mounts{roots: []string{vols, media}, userRoots: []string{media}}
	for _, d := range []string{"Volumes/Другой", "media/u/Флешка", "mnt/usb", "home/media/сосед"} {
		if err := os.MkdirAll(filepath.Join(base, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	wait := []string{
		filepath.Join(vols, "Диск"),               // корень тома
		filepath.Join(media, "u", "Диск"),         // /media/<user>/<том>
		filepath.Join(base, "mnt", "usb", "proj"), // пустая точка монтирования
	}
	gone := filepath.Join(base, "home", "media", "proj") // media не у корня
	for _, p := range append(wait, gone) {
		if err := Save(File(dir, p), State{Project: p}); err != nil {
			t.Fatal(err)
		}
	}
	pruneWith(dir, m)
	for _, p := range wait {
		if _, err := os.Stat(File(dir, p)); err != nil {
			t.Errorf("%s: вид удалён сразу: %v", p, err)
		}
	}
	if _, err := os.Stat(File(dir, gone)); err == nil {
		t.Errorf("%s: удалённый проект не убран", gone)
	}
}

// Ссылка на проект на отключённом диске: сама ссылка на месте — проект не удалён.
func TestPruneSymlinkKept(t *testing.T) {
	dir, base := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(base, "сосед"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "proj")
	if err := os.Symlink(filepath.Join(base, "нет-диска", "proj"), link); err != nil {
		t.Skip(err)
	}
	if err := Save(File(dir, link), State{Project: link}); err != nil {
		t.Fatal(err)
	}
	Prune(dir)
	if _, err := os.Stat(File(dir, link)); err != nil {
		t.Fatalf("вид проекта-ссылки удалён: %v", err)
	}
	// Ссылка висит 90 дней — диска уже нет: вид убирается.
	old := time.Now().Add(-91 * 24 * time.Hour)
	if err := os.Chtimes(File(dir, link), old, old); err != nil {
		t.Fatal(err)
	}
	Prune(dir)
	if _, err := os.Stat(File(dir, link)); err == nil {
		t.Fatal("вид висячей ссылки остался через 90 дней")
	}
}

// Файл вида не читается (нет доступа, занят другим bdv) — не повод его удалять;
// удаляется только прочитанный битый файл.
func TestPruneUnreadableKept(t *testing.T) {
	dir := t.TempDir()
	p := File(dir, filepath.Join(t.TempDir(), "нет"))
	if err := os.WriteFile(p, []byte("{}"), 0o000); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadFile(p); err == nil {
		t.Skip("файл читается и без прав (root)")
	}
	Prune(dir)
	if _, err := os.Lstat(p); err != nil {
		t.Fatalf("нечитаемый вид удалён: %v", err)
	}
	// Не читается дольше 90 дней — уже не временная помеха: файл убирается.
	old := time.Now().Add(-91 * 24 * time.Hour)
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatal(err)
	}
	Prune(dir)
	if _, err := os.Lstat(p); err == nil {
		t.Fatal("нечитаемый 90 дней вид остался")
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

// Каталоги томов по умолчанию — от корня: /Volumes, /mnt, /media, /run/media, их
// <user> у /media и /run/media, корень диска; одноимённые папки глубже — обычные.
func TestDefaultMountDirs(t *testing.T) {
	for p, want := range map[string]bool{
		"/Volumes": true, "/mnt": true, "/media": true, "/run/media": true,
		"/media/u": true, "/run/media/u": true, "/": true,
		"/Users/u": false, "/home/u/media": false, "/home/u/Volumes": false, "/mnt/usb": false,
	} {
		if got := defaultMounts.isMountDir(filepath.FromSlash(p)); got != want {
			t.Errorf("%s: каталог томов = %v, want %v", p, got, want)
		}
	}
}
