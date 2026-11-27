package testbd

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Два поддельных bd — один и тот же файл скрипта (macOS проверяет каждый новый
// исполняемый файл при первом запуске, ~0,3 с), а ответы и записи вызовов у каждого свои.
func TestFakesShareTheScript(t *testing.T) {
	a, b := New(t), New(t) // PATH — у последнего, b
	ra, err := filepath.EvalSymlinks(filepath.Join(a.Dir, "bin", "bd"))
	if err != nil {
		t.Fatal(err)
	}
	rb, err := filepath.EvalSymlinks(filepath.Join(b.Dir, "bin", "bd"))
	if err != nil {
		t.Fatal(err)
	}
	if ra != rb {
		t.Fatalf("scripts differ: %s vs %s", ra, rb)
	}
	a.SetList(`[{"id":"from-a"}]`)
	b.SetList(`[{"id":"from-b"}]`)
	out, err := exec.Command(filepath.Join(a.Dir, "bin", "bd"), "list", "--json").Output()
	if err != nil || !strings.Contains(string(out), "from-a") {
		t.Fatalf("a: %q %v", out, err)
	}
	out, err = exec.Command("bd", "list", "--json").Output()
	if err != nil || !strings.Contains(string(out), "from-b") {
		t.Fatalf("b via PATH: %q %v", out, err)
	}
	if a.Count("list") != 1 || b.Count("list") != 1 {
		t.Fatalf("calls: a=%d b=%d", a.Count("list"), b.Count("list"))
	}
}

// Общий скрипт подменили или удалили (другая версия testbd) — New ставит правильный.
func TestFakeRestoresSharedScript(t *testing.T) {
	// Свой кеш: настоящий общий файл в это время запускают тесты других пакетов. Подмена
	// пакетной переменной безопасна, пока тесты пакета не идут параллельно (t.Parallel).
	prev := cacheDir
	cacheDir = t.TempDir()
	t.Cleanup(func() { cacheDir = prev })
	a := New(t)
	shared, err := filepath.EvalSymlinks(filepath.Join(a.Dir, "bin", "bd"))
	if err != nil {
		t.Fatal(err)
	}
	if real, _ := filepath.EvalSymlinks(cacheDir); !strings.HasPrefix(shared, real+string(filepath.Separator)) {
		t.Fatalf("bd is not the shared script: %s", shared)
	}
	if err := os.WriteFile(shared, []byte("#!/bin/sh\nexit 3\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	b := New(t)
	b.SetList(`[{"id":"ok"}]`)
	out, err := exec.Command("bd", "list").Output()
	if err != nil || !strings.Contains(string(out), "ok") {
		t.Fatalf("after tampering: %q %v", out, err)
	}
}

// Повторная установка (SetPbcopy дважды) не пишет сквозь ссылку в общий файл.
func TestReinstallKeepsSharedScript(t *testing.T) {
	prev := cacheDir
	cacheDir = t.TempDir()
	t.Cleanup(func() { cacheDir = prev })
	f := New(t)
	out := f.SetPbcopy()
	shared, err := filepath.EvalSymlinks(filepath.Join(f.Dir, "bin", "pbcopy"))
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(shared, old, old); err != nil {
		t.Fatal(err)
	}
	f.SetPbcopy()
	if st, err := os.Stat(shared); err != nil || !st.ModTime().Equal(old) {
		t.Fatalf("shared pbcopy rewritten in place: %v %v", st.ModTime(), err)
	}
	cmd := exec.Command("pbcopy")
	cmd.Stdin = strings.NewReader("hi")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(out); string(b) != "hi" {
		t.Fatalf("pbcopy.out = %q", b)
	}
}
