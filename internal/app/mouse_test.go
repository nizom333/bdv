package app

import (
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/nizom333/bdv/internal/agent"
	"github.com/nizom333/bdv/internal/i18n"
)

// pressS отправляет S напрямую в Update, выполняет его команду и возвращает её
// сообщения (пачка разворачивается): команды Bubble Tea, которые переключают перехват
// мыши, а побочные команды пишут сырые последовательности в Options.Term (h.term).
func (h *harness) pressS() []tea.Msg {
	h.t.Helper()
	m, cmd := h.m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("S")})
	h.m = m.(Model)
	if cmd == nil {
		h.t.Fatal("S не вернул команду")
	}
	var out []tea.Msg
	var walk func(c tea.Cmd)
	walk = func(c tea.Cmd) {
		if c == nil {
			return
		}
		switch msg := c().(type) {
		case tea.BatchMsg:
			for _, c := range msg {
				walk(c)
			}
		case nil:
		default:
			out = append(out, msg)
		}
	}
	walk(cmd)
	return out
}

// hasMsgType — среди msgs есть сообщение того же типа, что want.
func hasMsgType(msgs []tea.Msg, want tea.Msg) bool {
	for _, m := range msgs {
		if reflect.TypeOf(m) == reflect.TypeOf(want) {
			return true
		}
	}
	return false
}

func wheelDown(x int) tea.MouseMsg {
	return tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown, X: x, Y: 5}
}

// S выключает перехват (tea.DisableMouse) и включает обратно (tea.EnableMouseCellMotion);
// по умолчанию перехват включён, пометка «mouse off» только при выключенном.
func TestMouseToggleCmd(t *testing.T) {
	h := newFlatHarness(t, fixtureMain)
	h.wantNoStatus("mouse off")
	if msgs := h.pressS(); !hasMsgType(msgs, tea.DisableMouse()) {
		t.Fatalf("S при включённом перехвате: %#v, want tea.DisableMouse", msgs)
	}
	h.wantStatus("mouse off")
	if msgs := h.pressS(); !hasMsgType(msgs, tea.EnableMouseCellMotion()) || hasMsgType(msgs, tea.DisableMouse()) {
		t.Fatalf("S при выключенном перехвате: %#v, want tea.EnableMouseCellMotion", msgs)
	}
	h.wantNoStatus("mouse off")
}

// Колесо в alt screen при выключенном перехвате терминал превращает в ↑/↓ (режим
// alternate scroll, DECSET 1007), и курсор дерева ехал бы. S выключает 1007 вместе
// с перехватом и включает обратно, только если выключал сам; AltScrollOff говорит main,
// что 1007 надо вернуть при выходе.
func TestMouseToggleAlternateScroll(t *testing.T) {
	h := newFlatHarness(t, fixtureMain)
	if h.m.AltScrollOff() || h.term.Len() != 0 {
		t.Fatalf("до S: AltScrollOff=%v, term=%q", h.m.AltScrollOff(), h.term.String())
	}
	h.pressS()
	if got := h.term.String(); got != "\x1b[?1007l" || !h.m.AltScrollOff() {
		t.Fatalf("S выкл: term=%q AltScrollOff=%v", got, h.m.AltScrollOff())
	}
	h.term.Reset()
	h.pressS()
	if got := h.term.String(); got != "\x1b[?1007h" || h.m.AltScrollOff() {
		t.Fatalf("S вкл: term=%q AltScrollOff=%v", got, h.m.AltScrollOff())
	}
}

// Пока перехват выключен, события мыши ничего не делают; после включения — как раньше.
func TestMouseIgnoredWhileOff(t *testing.T) {
	h := longTreeHarness(t)
	h.pressS()
	h.send(wheelDown(5))
	h.wantOffset(0)
	h.pressS()
	h.send(wheelDown(5))
	h.wantOffset(wheelStep)
}

// longTreeHarness — дерево длиннее окна, колесо его листает (offset; scrollWheel).
func longTreeHarness(t *testing.T) *harness {
	t.Helper()
	h := newFlatHarness(t, fixtureMany(40), scrollWheel)
	h.send(tea.WindowSizeMsg{Width: 120, Height: 20})
	return h
}

// wantOffset — первая видимая строка дерева.
func (h *harness) wantOffset(want int) {
	h.t.Helper()
	if h.m.offset != want {
		h.t.Fatalf("offset %d, want %d", h.m.offset, want)
	}
}

// S в поиске, справке и поле комментария — не переключатель.
func TestMouseToggleIgnoredInTypingHelpComment(t *testing.T) {
	h := longTreeHarness(t)
	h.keys("/", "S")
	h.wantStatus("/S")
	h.keys("esc", "?", "S", "m", "S")
	h.wantBox("S")
	h.keys("esc")
	h.wantNoStatus("mouse off")
	h.send(wheelDown(5))
	h.wantOffset(wheelStep)
}

func TestMouseOffRU(t *testing.T) {
	h := newFlatHarness(t, fixtureMain, func(o *Options) { o.Lang = i18n.RU })
	h.pressS()
	h.wantStatus("мышь выкл")
}

// Окно поверх экрана забирает мышь: колесо под окном очереди или под строкой имени
// группы дерево не двигает.
func TestOverlaysTakeTheWheel(t *testing.T) {
	f := &fakeAgents{accs: []agent.Account{accMain}}
	h := newFlatHarness(t, fixtureMain, func(o *Options) { o.Agents = f; o.ProjectDir = "/p/proj" })
	h.wantSelected("ep")
	h.keys("a", "k", "enter")
	h.wantView("Queue", "Enter start")
	h.send(wheelDown(5))
	h.keys("esc")
	h.wantSelected("ep")
	h.keys("t")
	h.wantStatus("group")
	h.send(wheelDown(5))
	h.keys("esc")
	h.wantSelected("ep")
}

func click(x, y int) tea.MouseMsg {
	return tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: x, Y: y}
}

// rowY — строка экрана с i-й видимой строкой списка: под верхней рамкой.
func (h *harness) rowY(i int) int { return h.frameTop() + 1 + i }

// Клик по строке выбирает задачу, и карточка показывает её. Второй клик по выбранной
// строке — как Enter (эпик сворачивается и раскрывается); первый клик по строке, где
// выбор уже стоял, только запоминается.
func TestClickSelectsTask(t *testing.T) {
	h := newFlatHarness(t, fixtureMain)
	h.wantIDs("ep", "ep.1", "bl", "lone", "old", "old.1")
	h.send(click(5, h.rowY(2)))
	h.wantSelected("bl")
	h.wantCardOf("bl", "Блокер")
	h.send(click(5, h.rowY(0)))
	h.wantSelected("ep")
	h.wantIDs("ep", "ep.1", "bl", "lone", "old", "old.1")
	h.send(click(5, h.rowY(0)))
	h.wantIDs("ep", "bl", "lone", "old", "old.1")
	// После Enter следующий клик — снова первый.
	h.send(click(5, h.rowY(0)))
	h.wantIDs("ep", "bl", "lone", "old", "old.1")
	h.send(click(5, h.rowY(0)))
	h.wantIDs("ep", "ep.1", "bl", "lone", "old", "old.1")
	// Клавиша между кликами сбрасывает первый: клик после неё снова только выбирает.
	h.send(click(5, h.rowY(2)))
	h.keys("j", "k")
	h.send(click(5, h.rowY(2)))
	h.wantSelected("bl")
	h.wantIDs("ep", "ep.1", "bl", "lone", "old", "old.1")
}

// Клик мимо строк ничего не делает: рамка, верхняя строка, пустое место под списком,
// карточка.
func TestClickOutsideRows(t *testing.T) {
	h := newFlatHarness(t, fixtureMain)
	tw := h.m.treeWidth()
	for _, c := range []tea.MouseMsg{
		click(0, h.rowY(2)),              // левая граница
		click(tw-1, h.rowY(2)),           // правая граница
		click(5, 0),                      // верхняя строка
		click(5, h.frameTop()),           // верхняя рамка
		click(5, h.rowY(10)),             // под последней строкой
		click(tw+5, h.rowY(2)),           // карточка
		click(5, h.rowY(h.m.treeRows())), // нижняя рамка
	} {
		h.send(c)
		h.wantSelected("ep")
	}
}

// Клик по списку, пока в фокусе карточка, переводит фокус на список.
func TestClickFocusesTree(t *testing.T) {
	h := newFlatHarness(t, fixtureMain)
	h.keys("tab")
	h.wantFocus("detail")
	h.send(click(5, h.rowY(3)))
	h.wantFocus("tree")
	h.wantSelected("lone")
}

// Пролистанный колесом список («листает список»): клик выбирает строку под курсором,
// а не строку с тем же номером от начала списка.
func TestClickAfterWheelScroll(t *testing.T) {
	h := longTreeHarness(t)
	h.send(wheelDown(5))
	h.send(click(5, h.rowY(1)))
	h.wantSelected(h.m.rows[wheelStep+1].Key())
	h.wantCursorVisible(strings.TrimPrefix(h.m.SelectedID(), "proj-"))
}

// Узкий режим: клик выбирает задачу, второй клик открывает карточку; по открытой
// карточке клик ничего не выбирает.
func TestClickNarrow(t *testing.T) {
	h := newFlatHarness(t, fixtureMain)
	h.send(tea.WindowSizeMsg{Width: 70, Height: 30})
	h.send(click(5, h.rowY(2)))
	h.wantSelected("bl")
	h.wantFocus("tree")
	h.send(click(5, h.rowY(2)))
	h.wantFocus("detail")
	h.wantCardOf("bl", "Блокер")
	h.send(click(5, h.rowY(0)))
	h.wantSelected("bl")
	h.wantFocus("detail")
}

// Поверх экрана (справка, поле комментария) клик дерево не трогает.
func TestClickBlockedByOverlays(t *testing.T) {
	h := newFlatHarness(t, fixtureMain)
	h.keys("?")
	h.send(click(5, h.rowY(2)))
	h.keys("esc")
	h.wantSelected("ep")
	h.keys("m")
	h.send(click(5, h.rowY(2)))
	h.keys("esc")
	h.wantSelected("ep")
}
