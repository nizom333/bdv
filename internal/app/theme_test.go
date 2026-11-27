package app

import (
	"reflect"
	"testing"

	"github.com/nizom333/bdv/internal/card"
	"github.com/nizom333/bdv/internal/prefs"
	"github.com/nizom333/bdv/internal/theme"
)

// Тема из настроек ставится при запуске: цвета статусов и рамок — из неё; новая модель
// без темы возвращает цвета терминала.
func TestThemeFromPrefs(t *testing.T) {
	newHarness(t, fixtureMain, func(o *Options) { o.Prefs = prefs.Prefs{Theme: "nord"} })
	if got := card.StatusColor("closed"); got != theme.Lookup("nord").Status["closed"] {
		t.Fatalf("closed = %v", got)
	}
	newHarness(t, fixtureMain)
	if got := card.StatusColor("closed"); got != theme.Lookup("").Status["closed"] {
		t.Fatalf("после темы по умолчанию closed = %v", got)
	}
}

// Цвета — выбор из списка на странице «bdv», с образцами; тема меняется сразу и
// сохраняется.
func TestThemePicker(t *testing.T) {
	var saved []prefs.Prefs
	h := prefsHarness(t, &saved)
	h.openSettings()
	h.keys("tab", "j", "j", "enter")
	h.wantView("● Terminal", "○ Nord", "○ Gruvbox", "○ Solarized", "○ Dracula")
	h.keys("j", "j", "enter")
	if want := []prefs.Prefs{{Theme: "gruvbox"}}; !reflect.DeepEqual(saved, want) {
		t.Fatalf("saved %+v", saved)
	}
	if got := card.StatusColor("blocked"); got != theme.Lookup("gruvbox").Status["blocked"] {
		t.Fatalf("blocked = %v", got)
	}
	h.keys("u")
	if got := card.StatusColor("blocked"); got != theme.Lookup("").Status["blocked"] {
		t.Fatalf("u: blocked = %v", got)
	}
}
