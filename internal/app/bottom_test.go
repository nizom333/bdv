package app

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/nizom333/bdv/internal/prefs"
)

// bottomHarness — карточка под списком (настройка ui.card = bottom).
func bottomHarness(t *testing.T, fixture string) *harness {
	t.Helper()
	return newFlatHarness(t, fixture, func(o *Options) { o.Prefs = prefs.Prefs{Card: prefs.CardBottom} })
}

// Карточка снизу: список сверху, карточка под ним, обе рамки во всю ширину окна;
// высота окна поделена между ними, экран ровно в окно.
func TestCardBottom(t *testing.T) {
	h := bottomHarness(t, fixtureMain)
	h.wantFits(120, 40, "снизу")
	ls := h.viewLines()
	top := h.frameTop()
	if !strings.HasPrefix(ls[top], "╭─ ◆ Tasks") || ansi.StringWidth(ls[top]) != 120 || !strings.HasSuffix(ls[top], "╮") {
		t.Fatalf("верх списка: %q", ls[top])
	}
	card := -1
	for i := top + 1; i < len(ls); i++ {
		if strings.HasPrefix(ls[i], "╭─ ep ") {
			card = i
			break
		}
	}
	if card < 0 || card < top+5 {
		t.Fatalf("карточки под списком нет:\n%s", h.view())
	}
	if !strings.Contains(ls[card+1], "Команды и таблица") {
		t.Fatalf("карточка ep:\n%s", h.view())
	}
	h.keys("j")
	h.wantView("╭─ ep.1 ", "Карточка Записи")
	// Узкое окно — по-прежнему одна панель.
	h.send(tea.WindowSizeMsg{Width: 70, Height: 30})
	if n := strings.Count(h.viewLines()[h.frameTop()], "╭"); n != 1 {
		t.Fatalf("в узком окне не одна панель:\n%s", h.view())
	}
}

// Колесо над списком двигает выбор (с настройкой «листает список» — листает его), над
// карточкой — прокручивает карточку.
func TestCardBottomWheel(t *testing.T) {
	h := bottomHarness(t, fixtureMany(40))
	first := h.m.SelectedID()
	h.send(tea.MouseMsg{X: 10, Y: 38, Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown})
	h.wantSelected(first)
	h.send(tea.MouseMsg{X: 10, Y: h.frameTop() + 2, Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown})
	h.wantSelected(h.m.rows[1].Key())

	h = newFlatHarness(t, fixtureMany(40), func(o *Options) {
		o.Prefs = prefs.Prefs{Card: prefs.CardBottom, Wheel: prefs.WheelScroll}
	})
	h.send(tea.MouseMsg{X: 10, Y: h.frameTop() + 2, Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown})
	if h.m.offset != wheelStep {
		t.Fatalf("колесо над списком: offset %d", h.m.offset)
	}
	h.send(tea.MouseMsg{X: 10, Y: 38, Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown})
	if h.m.offset != wheelStep {
		t.Fatalf("колесо над карточкой сдвинуло список: offset %d", h.m.offset)
	}
}

// Карточка снизу: клик по строке списка выбирает задачу, клик по карточке — ничего.
func TestCardBottomClick(t *testing.T) {
	h := bottomHarness(t, fixtureMany(40))
	h.send(click(10, h.frameTop()+1+2))
	h.wantSelected(h.m.rows[2].Key())
	h.send(click(10, 38))
	h.wantSelected(h.m.rows[2].Key())
}

// Поле комментария не перекидывает карточку снизу вправо: раскладка та же, экран ровно
// в окно; если карточке не хватает места, она прячется, список остаётся.
func TestCardBottomWithComment(t *testing.T) {
	for _, ht := range []int{18, 22, 25, 30} {
		h := bottomHarness(t, fixtureMain)
		h.send(tea.WindowSizeMsg{Width: 120, Height: ht})
		if !h.m.bottom() {
			t.Fatalf("%d строк: карточка не снизу", ht)
		}
		h.keys("m")
		if !h.m.bottom() {
			t.Fatalf("%d строк: поле комментария перекинуло карточку вправо", ht)
		}
		h.wantFits(120, ht, "снизу с комментарием")
		h.keys("esc")
		h.wantFits(120, ht, "снизу после комментария")
	}
}
