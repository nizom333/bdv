package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/nizom333/bdv/internal/prefs"
)

// fixtureLong — ep с двумя детьми, у каждого описание из 60 абзацев.
func fixtureLong() string {
	paras := make([]string, 60)
	for i := range paras {
		paras[i] = fmt.Sprintf("Абзац %02d", i+1)
	}
	desc, _ := json.Marshal(strings.Join(paras, "\n\n"))
	return fmt.Sprintf(`[
{"id":"ep","title":"Команды и таблица","status":"in_progress","priority":1,"issue_type":"epic",
 "created_at":"2026-11-01T10:00:00Z","updated_at":"2026-11-10T10:00:00Z"},
{"id":"ep.1","title":"Карточка Записи","status":"open","priority":2,"issue_type":"task","parent":"ep","description":%[1]s,
 "created_at":"2026-11-02T10:00:00Z","updated_at":"2026-11-11T10:00:00Z"},
{"id":"ep.2","title":"Вторая длинная","status":"open","priority":2,"issue_type":"task","parent":"ep","description":%[1]s,
 "created_at":"2026-11-03T10:00:00Z","updated_at":"2026-11-12T10:00:00Z"}
]`, desc)
}

func wheel(x int, b tea.MouseButton) tea.MouseMsg {
	return tea.MouseMsg{X: x, Y: 3, Button: b, Action: tea.MouseActionPress}
}

func (h *harness) wantFocus(want string) {
	h.t.Helper()
	if got := h.m.Focus(); got != want {
		h.t.Fatalf("Focus = %q, want %q", got, want)
	}
}

func TestTabFocus(t *testing.T) {
	h := newHarness(t, fixtureMain)
	h.wantFocus("tree")
	h.keys("tab")
	h.wantFocus("detail")
	h.keys("tab")
	h.wantFocus("tree")
}

func TestDetailFocusKeysDoNotTouchTree(t *testing.T) {
	h := newFlatHarness(t, fixtureMain)
	h.keys("tab", "j", "h", "l", "down")
	h.wantSelected("ep")
	h.wantIDs("ep", "ep.1", "bl", "lone", "old", "old.1")
	// Цифры работают и в фокусе карточки.
	h.keys("1")
	h.wantSelected("ep.1")
	h.wantFocus("detail")
}

func TestDetailScroll(t *testing.T) {
	h := newHarness(t, fixtureLong())
	h.send(tea.WindowSizeMsg{Width: 120, Height: 20})
	h.keys("j")
	h.wantCardOf("ep.1", "Карточка Записи")
	h.wantCard("Абзац 01")
	h.keys("tab", "pgdown")
	h.wantSelected("ep.1")
	h.wantNoCard("Карточка Записи", "Абзац 01")
	h.keys("pgup")
	h.wantCardOf("ep.1", "Карточка Записи")
	// j прокручивает на строку: шапка уходит, курсор дерева на месте.
	h.keys("j")
	h.wantSelected("ep.1")
	h.wantNoCard("Карточка Записи")
	h.keys("k")
	h.wantCardOf("ep.1", "Карточка Записи")
}

func TestDetailScrollResetsOnSelect(t *testing.T) {
	h := newHarness(t, fixtureLong())
	h.send(tea.WindowSizeMsg{Width: 120, Height: 20})
	h.keys("j", "tab", "pgdown")
	h.wantNoCard("Абзац 01")
	h.keys("tab", "j")
	h.wantSelected("ep.2")
	// Верх карточки новой задачи снова виден.
	h.wantCardOf("ep.2", "Вторая длинная")
	h.wantCard("Абзац 01")
}

// Колесо над деревом двигает выбор, карточка — за ним; фокус остаётся на дереве.
// Дальше концов списка выбор не уходит, выбранная строка всегда видна.
func TestWheelOverTreeMovesSelection(t *testing.T) {
	h := newFlatHarness(t, fixtureMany(40))
	h.send(tea.WindowSizeMsg{Width: 120, Height: 20})
	h.send(wheel(5, tea.MouseButtonWheelDown))
	h.send(wheel(5, tea.MouseButtonWheelDown))
	h.wantSelected(h.m.rows[2].Key())
	h.wantCardOf(h.m.rows[2].Key(), h.m.rows[2].Issue.Title)
	h.send(wheel(5, tea.MouseButtonWheelUp))
	h.wantSelected(h.m.rows[1].Key())
	h.wantFocus("tree")
	for range 60 {
		h.send(wheel(5, tea.MouseButtonWheelDown))
	}
	h.wantSelected(h.m.rows[len(h.m.rows)-1].Key())
	h.wantCursorVisible(strings.TrimPrefix(h.m.SelectedID(), "proj-"))
	for range 60 {
		h.send(wheel(5, tea.MouseButtonWheelUp))
	}
	h.wantSelected(h.m.rows[0].Key())
}

// scrollWheel — настройка «колесо листает список» (prefs.WheelScroll).
func scrollWheel(o *Options) { o.Prefs.Wheel = prefs.WheelScroll }

// С настройкой «листает список» колесо над деревом листает список, а выбор и карточку
// не трогает: карточка не мелькает от каждого щелчка колеса. Клавиша возвращает список
// к выбранной строке.
func TestWheelOverTreeScrollsList(t *testing.T) {
	h := newFlatHarness(t, fixtureMany(40), scrollWheel)
	h.send(tea.WindowSizeMsg{Width: 120, Height: 20})
	sel := h.m.SelectedID()
	h.send(wheel(5, tea.MouseButtonWheelDown))
	h.send(wheel(5, tea.MouseButtonWheelDown))
	h.wantSelected(sel)
	if h.m.offset != 6 {
		t.Fatalf("offset %d, want 6", h.m.offset)
	}
	h.send(wheel(5, tea.MouseButtonWheelUp))
	if h.m.offset != 3 {
		t.Fatalf("offset %d, want 3", h.m.offset)
	}
	h.wantFocus("tree")
	h.keys("j")
	h.wantCursorVisible(strings.TrimPrefix(h.m.SelectedID(), "proj-"))
	// Дальше конца списка колесо не уводит.
	for range 30 {
		h.send(wheel(5, tea.MouseButtonWheelDown))
	}
	if max := len(h.m.rows) - h.m.treeHeight(); h.m.offset != max {
		t.Fatalf("offset %d, want %d", h.m.offset, max)
	}
}

func TestWheelOverDetailDoesNotMoveCursor(t *testing.T) {
	h := newHarness(t, fixtureLong())
	h.send(tea.WindowSizeMsg{Width: 120, Height: 20})
	h.keys("j")
	h.send(wheel(100, tea.MouseButtonWheelDown))
	h.wantSelected("ep.1")
	h.wantFocus("tree")
	h.wantNoCard("Карточка Записи")
	h.send(wheel(100, tea.MouseButtonWheelUp))
	h.wantCardOf("ep.1", "Карточка Записи")
}

// Отпускание кнопки и прочие кнопки, кроме левой и колеса, ничего не делают.
func TestMouseReleaseIgnored(t *testing.T) {
	h := newFlatHarness(t, fixtureMain)
	h.send(tea.MouseMsg{X: 5, Y: h.frameTop() + 3, Button: tea.MouseButtonLeft, Action: tea.MouseActionRelease})
	h.send(tea.MouseMsg{X: 5, Y: h.frameTop() + 3, Button: tea.MouseButtonWheelDown, Action: tea.MouseActionRelease})
	h.send(tea.MouseMsg{X: 5, Y: h.frameTop() + 3, Button: tea.MouseButtonRight, Action: tea.MouseActionPress})
	h.wantSelected("ep")
}

func TestNarrowMode(t *testing.T) {
	h := newFlatHarness(t, fixtureMain)
	h.send(tea.WindowSizeMsg{Width: 70, Height: 30})
	// Одна панель: дерево, карточки нет.
	if n := strings.Count(h.viewLines()[h.frameTop()], "╭"); n != 1 || !strings.Contains(h.treeTitle(), "Tasks (6)") {
		t.Fatalf("в узком режиме не одно дерево:\n%s", h.view())
	}
	h.keys("enter")
	h.wantFocus("detail")
	h.wantCardOf("ep", "Команды и таблица")
	h.wantNoView("Tasks (6)")
	h.keys("esc")
	h.wantFocus("tree")
	h.wantView("Tasks (6)")
	// Дерево занимает всю ширину, а не 30 колонок.
	h.wantView("Контекст компании для длинного")
}

func TestNarrowExpandWithoutEnter(t *testing.T) {
	h := newFlatHarness(t, fixtureMain)
	h.send(tea.WindowSizeMsg{Width: 70, Height: 30})
	h.keys("space")
	h.wantIDs("ep", "bl", "lone", "old", "old.1")
	h.keys("l")
	h.wantIDs("ep", "ep.1", "bl", "lone", "old", "old.1")
	h.keys("h")
	h.wantIDs("ep", "bl", "lone", "old", "old.1")
	h.wantFocus("tree")
}

func TestNarrowWheelActsOnShownPane(t *testing.T) {
	h := newHarness(t, fixtureLong())
	h.send(tea.WindowSizeMsg{Width: 70, Height: 20})
	// Дерево на всю ширину: колесо двигает выбор при любом X.
	h.send(wheel(50, tea.MouseButtonWheelDown))
	h.wantSelected("ep.1")
	h.keys("enter")
	h.wantCardOf("ep.1", "Карточка Записи")
	// Карточка на всю ширину: колесо прокручивает её даже при малом X.
	h.send(wheel(5, tea.MouseButtonWheelDown))
	h.wantSelected("ep.1")
	h.wantNoCard("Карточка Записи")
}

func TestNarrowEscOrder(t *testing.T) {
	h := newFlatHarness(t, fixtureMain)
	h.send(tea.WindowSizeMsg{Width: 70, Height: 30})
	// Ввод важнее: Esc сбрасывает запрос и оставляет карточку.
	h.keys("enter", "/", "з", "а", "п")
	h.wantSelected("ep.1")
	h.keys("esc")
	h.wantFocus("detail")
	h.wantNoView("/зап")
	h.keys("esc")
	h.wantFocus("tree")
	// Закреплённый фильтр: первый Esc уводит из карточки, второй сбрасывает фильтр.
	h.keys("/", "з", "а", "п", "enter")
	h.wantFocus("tree")
	h.keys("enter")
	h.wantFocus("detail")
	h.keys("esc")
	h.wantFocus("tree")
	h.wantView("filter: зап")
	h.keys("esc")
	h.wantNoView("filter:")
	h.wantIDs("ep", "ep.1", "bl", "lone", "old", "old.1")
}

func TestHelpScreen(t *testing.T) {
	h := newHarness(t, fixtureMain)
	h.keys("?")
	h.wantView("Tab", "copy ID")
	h.keys("x")
	h.wantNoView("copy ID")
	h.wantView("Tasks (6)")
}

func TestHelpSwallowsKey(t *testing.T) {
	h := newFlatHarness(t, fixtureMain)
	h.keys("?", "q")
	if h.quit {
		t.Fatal("q, закрывший справку, завершил программу")
	}
	h.keys("?", "j")
	h.wantSelected("ep")
	h.wantNoView("copy ID")
}

func TestHelpFits80x24(t *testing.T) {
	h := newHarness(t, fixtureMain)
	h.send(tea.WindowSizeMsg{Width: 120, Height: 40})
	h.keys("?")
	h.wantView("copy ID", "back to tree", "quit", "Tab", "follow link", "clear")
	for _, l := range strings.Split(h.view(), "\n") {
		if w := ansi.StringWidth(l); w > 120 {
			t.Fatalf("ширина строки справки %d > 120: %q", w, l)
		}
	}
}

func TestHelpNarrow(t *testing.T) {
	h := newHarness(t, fixtureMain)
	h.send(tea.WindowSizeMsg{Width: 70, Height: 30})
	h.keys("?")
	for i := 0; i < 80 && !strings.Contains(h.view(), "back to tree"); i++ {
		h.keys("j")
	}
	h.wantView("back to tree")
}

func TestHelpScrollsWhenShort(t *testing.T) {
	h := newHarness(t, fixtureMain)
	h.send(tea.WindowSizeMsg{Width: 60, Height: 12})
	h.keys("?")
	h.wantView("move")
	h.wantNoView("back to tree")
	// Клавиши прокрутки не закрывают справку.
	for i := 0; i < 20 && !strings.Contains(h.view(), "back to tree"); i++ {
		h.keys("pgdown")
	}
	h.wantView("back to tree")
	h.wantNoView("move")
	for i := 0; i < 20 && !strings.Contains(h.view(), "move"); i++ {
		h.keys("pgup")
	}
	h.wantView("move")
	// Любая другая клавиша закрывает её и проглатывается.
	h.keys("q")
	if h.quit {
		t.Fatal("q, закрывший справку, завершил программу")
	}
	h.wantNoView("move")
	h.wantView("Tasks (6)")
}

// Прокрутка колесом («листает список») держится до первой клавиши: обновление списка и новый размер окна
// не возвращают его к выбору.
func TestWheelOffsetSurvivesRefresh(t *testing.T) {
	h := newFlatHarness(t, fixtureMany(40), scrollWheel)
	h.send(tea.WindowSizeMsg{Width: 120, Height: 20})
	h.send(wheel(5, tea.MouseButtonWheelDown))
	h.send(wheel(5, tea.MouseButtonWheelDown))
	h.fake.SetList(fixtureMany(41)) // список изменился
	h.tick()
	if h.m.offset != 6 {
		t.Fatalf("после обновления offset %d, want 6", h.m.offset)
	}
	h.send(tea.WindowSizeMsg{Width: 121, Height: 20})
	if h.m.offset != 6 {
		t.Fatalf("после resize offset %d, want 6", h.m.offset)
	}
	h.keys("j")
	if h.m.offset == 6 {
		t.Fatal("клавиша не вернула список к выбору")
	}
}
