package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigPath(t *testing.T) {
	env := map[string]string{}
	getenv := func(k string) string { return env[k] }
	if got := ConfigPath(getenv, "/h"); got != "/h/.config/bdv/config.json" {
		t.Fatalf("path = %q", got)
	}
	env["XDG_CONFIG_HOME"] = "/x"
	if got := ConfigPath(getenv, "/h"); got != "/x/bdv/config.json" {
		t.Fatalf("xdg path = %q", got)
	}
}

func TestConfigMissingFileIsDefault(t *testing.T) {
	cfg, err := LoadConfig(filepath.Join(t.TempDir(), "nope", "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Template() != "/implement {id}" || cfg.SpecTemplate() != "/implement-spec {id}" {
		t.Fatalf("template = %q, spec = %q", cfg.Template(), cfg.SpecTemplate())
	}
}

func TestConfigRoundTripKeepsOtherKeys(t *testing.T) {
	p := filepath.Join(t.TempDir(), "bdv", "config.json")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(`{"future":{"x":1},"agent":{"command":"/go {short}"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(p)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Template() != "/go {short}" {
		t.Fatalf("template = %q", cfg.Template())
	}
	cfg.LastAccount = "/h/.claude-office"
	cfg.SpecCommand = "/spec {id}"
	if err := SaveConfig(p, cfg); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	for _, want := range []string{`"future"`, `"last_account": "/h/.claude-office"`, `"command": "/go {short}"`, `"spec_command": "/spec {id}"`} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("saved file lacks %s:\n%s", want, b)
		}
	}
}

func TestConfigBrokenFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(p, []byte(`{broken`), 0o644)
	if _, err := LoadConfig(p); err == nil {
		t.Fatal("broken file must be an error")
	}
	// Битый файл не перезаписывается.
	if err := SaveConfig(p, Config{Command: "x"}); err == nil {
		t.Fatal("save over broken file must fail")
	}
	b, _ := os.ReadFile(p)
	if string(b) != `{broken` {
		t.Fatalf("broken file overwritten: %s", b)
	}
}

func TestExpandCommand(t *testing.T) {
	cases := []struct{ tpl, want string }{
		{"/implement {id}", "/implement nexus-app-rus"},
		{"/implement {short} — {title}", "/implement rus — Объявить разрешение"},
		{"", "/implement nexus-app-rus"},
	}
	for _, c := range cases {
		got := Config{Command: c.tpl}.Expand("nexus-app-rus", "rus", "Объявить разрешение")
		if got != c.want {
			t.Errorf("Expand(%q) = %q, want %q", c.tpl, got, c.want)
		}
	}
}
