package agent

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// fakeHome — домашняя папка с папками конфигурации Claude Code: dirs с подпапкой
// sessions/ считаются аккаунтами, bare — нет.
func fakeHome(t *testing.T, dirs []string, bare ...string) string {
	t.Helper()
	home := t.TempDir()
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(home, d, "sessions"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range bare {
		if err := os.MkdirAll(filepath.Join(home, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

func names(as []Account) []string {
	var out []string
	for _, a := range as {
		n := a.Name
		if a.Main {
			n = "<main>"
		}
		out = append(out, n+"="+a.Dir)
	}
	return out
}

func TestAccountsDetected(t *testing.T) {
	home := fakeHome(t, []string{".claude", ".claude-office"}, ".claude-flow")
	got := Accounts(Config{}, home)
	want := []string{
		"<main>=" + filepath.Join(home, ".claude"),
		"office=" + filepath.Join(home, ".claude-office"),
	}
	if !slices.Equal(names(got), want) {
		t.Fatalf("accounts = %v, want %v", names(got), want)
	}
}

func TestAccountsMainWithoutDir(t *testing.T) {
	// Основной аккаунт есть всегда: claude создаст ~/.claude при первом запуске.
	home := fakeHome(t, nil)
	got := Accounts(Config{}, home)
	if len(got) != 1 || !got[0].Main {
		t.Fatalf("accounts = %v, want only main", names(got))
	}
}

func TestAccountsConfigRenamesAndHides(t *testing.T) {
	home := fakeHome(t, []string{".claude", ".claude-office", ".claude-old"})
	cfg := Config{Accounts: []AccountConf{
		{Name: "offc", Dir: "~/.claude-office"},
		{Dir: filepath.Join(home, ".claude-old"), Hidden: true},
		{Name: "work", Dir: "~/elsewhere/claude"},
		{Name: "личный", Dir: "~/.claude"},
	}}
	got := Accounts(cfg, home)
	want := []string{
		"личный=" + filepath.Join(home, ".claude"),
		"offc=" + filepath.Join(home, ".claude-office"),
		"work=" + filepath.Join(home, "elsewhere/claude"),
	}
	gotN := []string{}
	for _, a := range got {
		gotN = append(gotN, a.Name+"="+a.Dir)
	}
	if !slices.Equal(gotN, want) {
		t.Fatalf("accounts = %v, want %v", gotN, want)
	}
	if !got[0].Main || got[1].Main {
		t.Fatalf("main flag wrong: %+v", got)
	}
}

func TestAccountEnv(t *testing.T) {
	base := []string{"PATH=/bin", "CLAUDE_CONFIG_DIR=/x/old", "HOME=/h"}
	main := Account{Main: true, Dir: "/h/.claude"}
	if got := main.Env(base); !slices.Equal(got, []string{"PATH=/bin", "HOME=/h"}) {
		t.Fatalf("main env = %v: CLAUDE_CONFIG_DIR must be removed, not set", got)
	}
	extra := Account{Name: "office", Dir: "/h/.claude-office"}
	want := []string{"PATH=/bin", "HOME=/h", "CLAUDE_CONFIG_DIR=/h/.claude-office"}
	if got := extra.Env(base); !slices.Equal(got, want) {
		t.Fatalf("extra env = %v, want %v", got, want)
	}
}
