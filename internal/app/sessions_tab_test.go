package app

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/nizom333/bdv/internal/agent"
)

// sessionsHarness — bdv с подменой сессий на вкладке «Сессии»: ep.1 отправлялась в
// proj-free, bl — в сессию, которой уже нет (закрытая).
func sessionsHarness(t *testing.T) (*harness, *fakeAgents) {
	t.Helper()
	f := newFakeAgents()
	at := time.Date(2026, 11, 26, 19, 0, 0, 0, time.UTC)
	f.records = []agent.Dispatch{
		{Project: "/p/proj", Issue: "ep.1", Account: accMain.Dir, SessionID: "proj-free", Name: "proj-free", At: at},
		{Project: "/p/proj", Issue: "bl", Account: accOffice.Dir, SessionID: "gone-1", Name: "old-session", At: at},
	}
	h := agentHarness(t, f)
	h.keys("[") // последняя вкладка — «Сессии»
	h.wantTab("sessions")
	return h, f
}

func TestSessionsTabLists(t *testing.T) {
	h, _ := sessionsHarness(t)
	h.wantView("Sessions (6)", "proj-free", "rh-free", "ghost", "proj-busy", "proj-bg", "old-session")
	h.wantNoView("other-free") // другой проект
	// Закрытая — та, куда bdv отправлял задачу; у живой — её задача.
	if l := h.treeLineOf("old-session"); !containsAll(l, "✕", "bl", "closed") {
		t.Fatalf("closed row = %q", l)
	}
	if l := h.treeLineOf("proj-free"); !containsAll(l, "●", "ep.1", "Herdr") {
		t.Fatalf("live row = %q", l)
	}
	// Карточка выбранной: где работает, папка, id, задачи bdv в ней и команда.
	h.wantCard("proj-free", "free", "Herdr", "/p/proj/sub", "proj-free", "Tasks", "Карточка Записи",
		"cd '/p/proj/sub' && claude --resume proj-free")
}

func TestSessionsTabCopyAndOpen(t *testing.T) {
	h, f := sessionsHarness(t)
	h.keys("c")
	if !slices.Equal(h.copied, []string{"cd '/p/proj/sub' && claude --resume proj-free"}) {
		t.Fatalf("copied = %v", h.copied)
	}
	// Длинный текст окошко переносит: оно не шире половины экрана.
	h.wantCopyBox("copied: cd '/p/proj/sub' && claude --resume proj-free — paste it in a new terminal")
	if _, bw := h.copyBoxText(); bw > h.m.width/2+2 {
		t.Fatalf("copy box %d wide on a %d screen", bw, h.m.width)
	}
	h.tick() // окошко закрывает правый край верхних строк списка
	h.keys("o")
	if !slices.Equal(f.opened, []string{"/h/.claude|hc attach x"}) {
		t.Fatalf("opened = %v", f.opened)
	}
	// Куда здесь не открыть (Desktop) — o копирует команду.
	h.keys("j", "j")
	h.wantSelectedName(t, "ghost")
	h.keys("o")
	if len(h.copied) != 2 {
		t.Fatalf("copied = %v", h.copied)
	}
}

func TestSessionsTabStopAsksFirst(t *testing.T) {
	h, f := sessionsHarness(t)
	h.keys("x")
	h.wantStatus("Stop proj-free?")
	h.keys("n")
	if len(f.stopped) != 0 {
		t.Fatalf("stopped without y: %v", f.stopped)
	}
	h.keys("x", "y")
	if !slices.Equal(f.stopped, []string{"proj-free"}) {
		t.Fatalf("stopped = %v", f.stopped)
	}
	h.wantStatus("stopped: proj-free")
}

func TestSessionsTabForgetClosed(t *testing.T) {
	h, f := sessionsHarness(t)
	h.keys("G")
	h.wantSelectedName(t, "old-session")
	h.keys("x", "y")
	if len(f.records) != 1 || f.records[0].Issue != "ep.1" {
		t.Fatalf("records = %+v", f.records)
	}
	h.wantStatus("forgotten: old-session")
	if strings.Contains(strings.Join(h.treeLines(), "\n"), "old-session") {
		t.Fatalf("forgotten session still listed:\n%s", h.view())
	}
}

func TestSessionsTabDigitJumpsToTask(t *testing.T) {
	h, _ := sessionsHarness(t)
	h.keys("1")
	h.wantTab("tasks")
	h.wantSelected("ep.1")
}

// wantSelectedName — на вкладке «Сессии» выбрана сессия name: её имя в заголовке
// карточки.
func (h *harness) wantSelectedName(t *testing.T, name string) {
	t.Helper()
	if got := h.cardTitle(); !strings.Contains(got, name) {
		t.Fatalf("выбрана %q, want %s", got, name)
	}
}

func containsAll(s string, subs ...string) bool {
	for _, x := range subs {
		if !strings.Contains(s, x) {
			return false
		}
	}
	return true
}

// Колесо и клик после x выбор не двигают: вопрос остаётся о той же сессии, y её
// останавливает.
func TestSessionsTabWheelKeepsConfirm(t *testing.T) {
	h, f := sessionsHarness(t)
	h.keys("x")
	h.send(tea.MouseMsg{X: 5, Y: 6, Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown})
	h.send(click(5, h.rowY(1)))
	h.wantSelectedName(t, "proj-free")
	h.keys("y")
	if !slices.Equal(f.stopped, []string{"proj-free"}) {
		t.Fatalf("stopped = %v", f.stopped)
	}
}

// Аккаунт не ответил — его сессии не «закрыты»: запись о них не показывается как ✕.
func TestSessionsTabErroredAccountNotClosed(t *testing.T) {
	f := newFakeAgents()
	f.listing.Errors = []agent.AccountError{{Account: accOffice, Err: errors.New("not logged in")}}
	f.records = []agent.Dispatch{{Project: "/p/proj", Issue: "bl", Account: accOffice.Dir, SessionID: "alive", Name: "rh-alive"}}
	h := agentHarness(t, f)
	h.keys("[")
	h.wantNoView("rh-alive")
}

// Закрытая фоновая с sessionId поднимается через --resume в своей папке (подпапке).
func TestSessionsTabClosedResumeUsesSessionAndCwd(t *testing.T) {
	f := newFakeAgents()
	f.records = []agent.Dispatch{{Project: "/p/proj", Issue: "bl", Account: accMain.Dir, SessionID: "sid-1", ID: "bg1",
		Name: "old-bg", Cwd: "/p/proj/.claude/worktrees/w"}}
	h := agentHarness(t, f)
	h.keys("[", "G", "c")
	if !slices.Equal(h.copied, []string{"cd '/p/proj/.claude/worktrees/w' && claude --resume sid-1"}) {
		t.Fatalf("copied = %v", h.copied)
	}
}

// Свои клавиши во вкладке «Сессии»: open_session на O — O открывает, o молчит;
// c и x — клавиши самой вкладки и не меняются, даже если «закрытые» отданы H;
// подтверждение y после x — как есть, даже если y отдана другому действию.
func TestSessionsTabCustomKeys(t *testing.T) {
	f := newFakeAgents()
	h := agentHarness(t, f, func(o *Options) {
		o.Keys = map[string]string{"open_session": "O", "copy_id": "u", "toggle_closed": "H"}
	})
	h.keys("[")
	h.wantTab("sessions")
	h.keys("o")
	if len(f.opened) != 0 {
		t.Fatalf("прежняя o открыла: %v", f.opened)
	}
	h.keys("O")
	if len(f.opened) != 1 {
		t.Fatalf("O не открыла: %v", f.opened)
	}
	h.keys("H")
	if len(h.copied) != 0 {
		t.Fatalf("H скопировала команду сессии: %v", h.copied)
	}
	h.keys("c")
	if len(h.copied) != 1 {
		t.Fatalf("c не скопировала команду сессии: %v", h.copied)
	}
	h.wantCard("O — ")
	h.keys("x", "y")
	if len(f.stopped) != 1 {
		t.Fatalf("x, y не остановили: %v", f.stopped)
	}
}
