package app

import (
	"slices"
	"strings"
	"testing"
)

// lineOf — номер строки экрана, где есть s; -1 — нет.
func (h *harness) lineOf(s string) int {
	return slices.IndexFunc(h.viewLines(), func(l string) bool { return strings.Contains(l, s) })
}

// Описание выбранной настройки — в постоянном месте внизу, а не под строкой: при
// движении курсора строки списка не сдвигаются («прыгало»).
func TestSettingsListDoesNotJump(t *testing.T) {
	h := settingsHarness(t, fixtureMain)
	h.openSettings()
	// Под выбранной строкой сразу следующая настройка: описание не вставляется в список.
	if p, m := h.lineOf("ID prefix"), h.lineOf("ID mode"); m != p+1 {
		t.Fatalf("между «ID prefix» и «ID mode» что-то вставлено: %d, %d\n%s", p, m, h.view())
	}
	before := h.lineOf("Custom types")
	h.keys("j")
	if after := h.lineOf("Custom types"); after != before {
		t.Fatalf("строка «Custom types» сдвинулась: %d → %d", before, after)
	}
	h.wantView("issue_id_mode") // описание с ключом — внизу
}

// Варианты (enum и да/нет) — выбор из раскрывающегося списка, затем подтверждение y.
func TestSettingsEnumPicker(t *testing.T) {
	h := settingsHarness(t, fixtureMain)
	h.openSettings()
	h.keys("j") // ID mode
	h.keys("enter")
	h.wantView("● hash", "○ counter")
	h.keys("j", "enter")
	h.wantView("issue_id_mode", "counter", "y")
	if h.m.set.mode != setConfirm {
		t.Fatalf("после выбора нет подтверждения: режим %v", h.m.set.mode)
	}
}

// У разделов настроек — значки.
func TestSettingsSectionIcons(t *testing.T) {
	h := settingsHarness(t, fixtureMain)
	h.openSettings()
	h.wantView("# IDs", "◐ Statuses & types", "✎ Creating issues")
}
