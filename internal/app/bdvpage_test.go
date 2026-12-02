package app

import (
	"reflect"
	"strings"
	"testing"

	"github.com/nizom333/bdv/internal/prefs"
)

// prefsHarness — настройки с записью настроек интерфейса в saved.
func prefsHarness(t *testing.T, saved *[]prefs.Prefs) *harness {
	t.Helper()
	return settingsHarness(t, fixtureMain, func(o *Options) {
		o.SavePrefs = func(p prefs.Prefs) error {
			*saved = append(*saved, p)
			return nil
		}
	})
}

// Страница «bdv»: раздел «Интерфейс» (язык, где карточка) и раздел «Клавиши».
func TestBdvPageSections(t *testing.T) {
	var saved []prefs.Prefs
	h := prefsHarness(t, &saved)
	h.openSettings()
	h.keys("tab")
	h.wantView("bdv · all projects", "Interface", "Language", "system (English)", "Task card", "right of the list",
		"Mouse wheel", "moves the selection", "Keys", "copy agent command")
}

// Где карточка — выбор из списка: Enter раскрывает варианты, j и Enter выбирают,
// значение сохраняется сразу, и карточка переезжает под список.
func TestBdvPageCardBottom(t *testing.T) {
	var saved []prefs.Prefs
	h := prefsHarness(t, &saved)
	h.openSettings()
	h.keys("tab", "j", "enter")
	h.wantView("● right of the list", "○ below the list")
	h.keys("j", "enter")
	if want := []prefs.Prefs{{Card: prefs.CardBottom}}; !reflect.DeepEqual(saved, want) {
		t.Fatalf("saved %+v", saved)
	}
	h.wantView("Task card", "below the list")
	h.keys("u")
	if len(saved) != 2 || saved[1] != (prefs.Prefs{}) {
		t.Fatalf("u: saved %+v", saved)
	}
	h.keys("enter", "j", "enter", "esc")
	if !h.m.bottom() {
		t.Fatalf("карточка не снизу:\n%s", h.view())
	}
}

// Колесо мыши — выбор из списка: «двигает выбор» по умолчанию, «листает список»
// сохраняется сразу, и колесо над деревом начинает листать список, не трогая выбор.
func TestBdvPageWheel(t *testing.T) {
	var saved []prefs.Prefs
	h := prefsHarness(t, &saved)
	h.openSettings()
	h.keys("tab")
	h.wantView("Mouse wheel", "moves the selection")
	h.keys("j", "j", "j", "enter")
	h.wantView("● moves the selection", "○ scrolls the list")
	h.keys("j", "enter")
	if want := []prefs.Prefs{{Wheel: prefs.WheelScroll}}; !reflect.DeepEqual(saved, want) {
		t.Fatalf("saved %+v", saved)
	}
	h.wantView("Mouse wheel", "scrolls the list")
	h.keys("esc")
	sel := h.m.SelectedID()
	h.send(wheelDown(5))
	h.wantSelected(sel)
	h.keys("s", "tab", "j", "j", "j", "u")
	if len(saved) != 2 || saved[1] != (prefs.Prefs{}) {
		t.Fatalf("u: saved %+v", saved)
	}
	h.keys("esc")
	h.send(wheelDown(5))
	if h.m.SelectedID() == sel {
		t.Fatal("после u колесо не двигает выбор")
	}
}

// Язык меняется сразу: весь интерфейс по-русски, и выбор сохраняется.
func TestBdvPageLanguage(t *testing.T) {
	var saved []prefs.Prefs
	h := prefsHarness(t, &saved)
	h.openSettings()
	h.keys("tab", "enter")
	h.wantView("system (English)", "English", "Русский")
	h.keys("j", "j", "enter")
	if want := []prefs.Prefs{{Lang: "ru"}}; !reflect.DeepEqual(saved, want) {
		t.Fatalf("saved %+v", saved)
	}
	h.wantView("Интерфейс", "Язык", "Русский")
	h.keys("esc")
	if !strings.Contains(h.statusLine(), "? справка") {
		t.Fatalf("строка статуса не по-русски: %q", h.statusLine())
	}
	// Esc в списке вариантов — отмена без записи.
	h.openSettings()
	h.keys("tab", "enter", "j", "esc")
	if len(saved) != 1 {
		t.Fatalf("Esc записал: %+v", saved)
	}
}

// BDV_LANG главнее настройки и на лету: выбор сохраняется, но интерфейс остаётся на
// языке BDV_LANG, и строка «Язык» говорит почему. Смена цветов язык не трогает.
func TestBdvPageLanguageLocked(t *testing.T) {
	var saved []prefs.Prefs
	h := settingsHarness(t, fixtureMain, func(o *Options) {
		o.LangLocked = true
		o.Prefs = prefs.Prefs{Lang: "ru"}
		o.SavePrefs = func(p prefs.Prefs) error { saved = append(saved, p); return nil }
	})
	h.openSettings()
	h.keys("tab")
	h.wantView("Language", "BDV_LANG")
	h.keys("j", "j", "enter", "j", "enter") // цвета → Nord
	h.wantView("Interface", "Language")
	if len(saved) != 1 || saved[0].Lang != "ru" {
		t.Fatalf("saved %+v", saved)
	}
}

// Приоритет — выбор вида из списка с образцами P1; выбор сохраняется сразу, и список
// с карточкой переходят на него. u возвращает код со словом.
func TestBdvPagePriority(t *testing.T) {
	var saved []prefs.Prefs
	h := prefsHarness(t, &saved)
	h.openSettings()
	h.keys("tab")
	h.wantView("Priority", "code and word")
	h.keys("j", "j", "j", "j", "enter")
	// Образцы — колонками: короткие подписи разной ширины добиты пробелами.
	h.wantView("● code and word  P1     ·  P1 · high", "○ words          high   ·  high",
		"○ bars           ▮▮▮▯   ·  ▮▮▮▯ high", "○ code only      P1     ·  P1")
	h.keys("j", "enter")
	if want := []prefs.Prefs{{Priority: "words"}}; !reflect.DeepEqual(saved, want) {
		t.Fatalf("saved %+v", saved)
	}
	h.wantView("Priority", "words")
	h.keys("esc")
	h.wantView("▾ critical · 1", "▾ high · ")
	h.wantNoView("P0 ·", "P1 ·")
	h.keys("s", "tab", "j", "j", "j", "j", "u", "esc")
	if len(saved) != 2 || saved[1] != (prefs.Prefs{}) {
		t.Fatalf("u: saved %+v", saved)
	}
	h.wantView("▾ P1 · high · ")
}
