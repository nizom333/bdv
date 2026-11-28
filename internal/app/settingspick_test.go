package app

import (
	"slices"

	tea "github.com/charmbracelet/bubbletea"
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

// Выбор текущего значения — ничего не меняется: ни подтверждения, ни записи; Esc из
// списка — тоже без записи.
func TestSettingsPickCurrentIsNoop(t *testing.T) {
	h := settingsHarness(t, fixtureMain)
	h.openSettings()
	h.gotoSetting("backup.enabled")
	h.keys("enter", "enter")
	if h.m.set.mode != setMain {
		t.Fatalf("текущее значение ушло в подтверждение: режим %v", h.m.set.mode)
	}
	h.keys("enter", "j", "esc")
	if h.m.set.mode != setMain {
		t.Fatalf("Esc не закрыл список: режим %v", h.m.set.mode)
	}
	h.wantCount("config-set", 0)
}

// Открытый список вариантов не сдвигает описание и строку про окружение.
func TestSettingsPickKeepsBottom(t *testing.T) {
	h := settingsHarness(t, fixtureMain)
	h.openSettings()
	h.gotoSetting("issue_id_mode")
	desc := h.lineOf("issue_id_mode")
	h.keys("enter")
	if got := h.lineOf("· issue_id_mode"); got != desc {
		t.Fatalf("описание сдвинулось: %d → %d\n%s", desc, got, h.view())
	}
}

// Маленькое окно: выбранная строка видна, описание уступает ей место.
func TestSettingsTinyWindowShowsRow(t *testing.T) {
	h := settingsHarness(t, fixtureMain)
	for _, sz := range [][2]int{{24, 6}, {40, 7}} {
		h.send(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		h.openSettings()
		h.gotoSetting("backup.enabled")
		h.wantFits(sz[0], sz[1], "маленькое окно")
		h.wantView("Backups")
		h.keys("esc")
	}
}

// Ключ bd в описании не рвётся на дефисе.
func TestSettingsDescKeyWhole(t *testing.T) {
	h := settingsHarness(t, fixtureMain)
	h.send(tea.WindowSizeMsg{Width: 60, Height: 30})
	h.openSettings()
	h.gotoSetting("create.require-description")
	h.wantView("create.require-description")
}
