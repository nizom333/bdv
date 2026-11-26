package app

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/nizom333/bdv/internal/bd"
)

// Русская раскладка (ЙЦУКЕН, «Русская — ПК»): буквы и знаки читаются как клавиши на
// тех же местах QWERTY — экран тот же, что после английской клавиши.
func TestRussianLayoutActsLikeQwerty(t *testing.T) {
	pairs := []struct{ ru, en string }{
		{"о", "j"}, // вниз
		{"ь", "m"}, // комментарий
		{",", "?"}, // клавиша «?» в русской раскладке печатает «,»
		{".", "/"}, // клавиша «/» — «.»
		{"ы", "s"}, // настройки
		{"с", "c"}, // закрытые
		{"К", "R"}, // готовые
		{"ъ", "]"}, // вкладка
	}
	for _, p := range pairs {
		ru, en := newFlatHarness(t, fixtureMain), newFlatHarness(t, fixtureMain)
		ru.keys(p.ru)
		en.keys(p.en)
		if ru.view() != en.view() {
			t.Errorf("%q не как %q:\n%s\n---\n%s", p.ru, p.en, ru.view(), en.view())
		}
	}
}

// В строке поиска русские буквы — текст, а не клавиши.
func TestRussianLayoutTypesInSearch(t *testing.T) {
	h := newFlatHarness(t, fixtureMain)
	h.keys(".", "к", "о", "н", "т")
	h.wantIDs("lone")
}

// Настройки bd — s (как в окне агента); «,» — справка: в русской раскладке на месте
// «?» печатается «,».
func TestSettingsKeyIsS(t *testing.T) {
	h := newFlatHarness(t, fixtureMain)
	h.keys(",")
	h.wantView("Help")
	h.keys("esc", "s")
	h.wantView("◆ Settings")
}

// z прячет карточку: дерево на весь экран, дальше как в узком режиме — Enter открывает
// карточку, Esc возвращает; z ещё раз — две панели. В русской раскладке — «я».
func TestHideCardKey(t *testing.T) {
	h := newFlatHarness(t, fixtureMain)
	panes := func() int { return strings.Count(h.viewLines()[h.frameTop()], "╭") }
	if panes() != 2 {
		t.Fatalf("panes = %d:\n%s", panes(), h.view())
	}
	h.keys("z")
	if panes() != 1 {
		t.Fatalf("z: panes = %d:\n%s", panes(), h.view())
	}
	h.wantNoView("Description") // карточки нет
	h.keys("j", "enter")
	h.wantCard("Карточка Записи")
	h.keys("esc")
	if panes() != 1 || strings.Contains(h.view(), "created ") {
		t.Fatalf("esc: back to the tree:\n%s", h.view())
	}
	h.keys("я")
	if panes() != 2 {
		t.Fatalf("я: panes = %d", panes())
	}
}

// Уже 80 колонок карточка и так скрыта: z ничего не переключает (иначе после
// расширения окна карточка неожиданно осталась бы скрытой).
func TestHideCardKeyNarrowIsNoop(t *testing.T) {
	h := newFlatHarness(t, fixtureMain)
	h.send(tea.WindowSizeMsg{Width: 70, Height: 30})
	h.keys("z")
	h.send(tea.WindowSizeMsg{Width: 120, Height: 30})
	if n := strings.Count(h.viewLines()[h.frameTop()], "╭"); n != 2 {
		t.Fatalf("panes = %d", n)
	}
}

// Запрос bd show, отменённый сменой выбора, — не ошибка: карточка не пишет «failed to
// load links», а при возврате к задаче подробности запрашиваются снова.
func TestDetailCancelledBySelectionIsSilent(t *testing.T) {
	h := newFlatHarness(t, fixtureMain)
	h.holdShow = true
	h.keys("j") // ep.1: bd show в пути
	held := h.held
	h.held = nil
	h.holdShow = false
	h.keys("j", "k") // ушли и вернулись: запрос ep.1 отменён
	for _, msg := range held {
		if sm, ok := msg.(showMsg); ok {
			sm.err = fmt.Errorf("bd show: %w", context.Canceled)
			sm.d = bd.Detail{}
			h.send(sm)
		}
	}
	h.wantSelected("ep.1")
	h.wantNoCard("failed to load links")
}

// Опрос с тем же ответом bd list ничего не перестраивает, но время «updated» идёт:
// видно, что bdv жив и данные свежие.
func TestPollUnchangedUpdatesTime(t *testing.T) {
	now := fixedNow
	h := newFlatHarness(t, fixtureMain, func(o *Options) { o.Now = func() time.Time { return now } })
	h.keys("j")
	h.wantStatus("updated " + now.Local().Format("15:04:05"))
	now = now.Add(time.Minute)
	h.tick()
	h.wantStatus("updated " + now.Local().Format("15:04:05"))
	h.wantSelected("ep.1")
}
