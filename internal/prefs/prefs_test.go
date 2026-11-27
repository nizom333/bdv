package prefs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nizom333/bdv/internal/i18n"
)

// Раздел ui читается и пишется, другие разделы config.json остаются.
func TestLoadSave(t *testing.T) {
	p := filepath.Join(t.TempDir(), "bdv", "config.json")
	if got, err := Load(p); err != nil || got != (Prefs{}) {
		t.Fatalf("нет файла: %+v %v", got, err)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(`{"keys":{"copy_command":"K"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Save(p, Prefs{Lang: "ru", Card: CardBottom}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), `"copy_command": "K"`) {
		t.Fatalf("раздел keys пропал:\n%s", b)
	}
	if got, err := Load(p); err != nil || got != (Prefs{Lang: "ru", Card: CardBottom}) {
		t.Fatalf("load %+v %v", got, err)
	}
}

// Язык: BDV_LANG главнее настройки, настройка главнее LANG; без них — LANG.
func TestLang(t *testing.T) {
	env := func(kv ...string) func(string) string {
		m := map[string]string{}
		for i := 0; i+1 < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return func(k string) string { return m[k] }
	}
	cases := []struct {
		getenv func(string) string
		pref   string
		want   i18n.Lang
	}{
		{env("LANG", "ru_RU.UTF-8"), "", i18n.RU},
		{env("LANG", "ru_RU.UTF-8"), "en", i18n.EN},
		{env("LANG", "en_US.UTF-8"), "ru", i18n.RU},
		{env("BDV_LANG", "en", "LANG", "ru_RU.UTF-8"), "ru", i18n.EN},
	}
	for i, c := range cases {
		if got := (Prefs{Lang: c.pref}).Language(c.getenv); got != c.want {
			t.Errorf("%d: %v, want %v", i, got, c.want)
		}
	}
}
