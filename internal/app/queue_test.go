package app

import (
	"errors"
	tea "github.com/charmbracelet/bubbletea"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/nizom333/bdv/internal/agent"
)

// fixtureQueue — группа rel: a, затем b (ждёт a); c — вне группы.
const fixtureQueue = `[
{"id":"a","title":"Схема","status":"open","priority":1,"issue_type":"task","labels":["group:rel"],
 "created_at":"2026-11-01T10:00:00Z","updated_at":"2026-11-01T10:00:00Z"},
{"id":"b","title":"API","status":"open","priority":1,"issue_type":"task","labels":["group:rel"],
 "dependencies":[{"issue_id":"b","depends_on_id":"a","type":"blocks"}],
 "created_at":"2026-11-02T10:00:00Z","updated_at":"2026-11-02T10:00:00Z"},
{"id":"c","title":"Экран","status":"open","priority":2,"issue_type":"task",
 "created_at":"2026-11-03T10:00:00Z","updated_at":"2026-11-03T10:00:00Z"}
]`

// fixtureQueueStatus — fixtureQueue со статусами a и b.
func fixtureQueueStatus(a, b string) string {
	s := strings.Replace(fixtureQueue, `"title":"Схема","status":"open"`, `"title":"Схема","status":"`+a+`"`, 1)
	return strings.Replace(s, `"title":"API","status":"open"`, `"title":"API","status":"`+b+`"`, 1)
}

// queueClock — часы теста: идут, только когда тест их двигает.
type queueClock struct{ t time.Time }

func (c *queueClock) now() time.Time { return c.t }

// queueHarness — проект /p/proj с группой rel и аккаунтом main; клавиши — во вкладке
// «Спеки» на строке группы.
func queueHarness(t *testing.T, f *fakeAgents, clock *queueClock) *harness {
	t.Helper()
	if f.accs == nil {
		f.accs = []agent.Account{accMain}
	}
	h := newHarness(t, fixtureQueue, func(o *Options) {
		o.Agents = f
		o.ProjectDir = "/p/proj"
		o.Project = "proj"
		o.Now = clock.now
	})
	h.keys("]")
	h.wantSelected("group:rel")
	return h
}

// wait двигает часы и отдаёт таймеры (опрос), пока cond не станет истинным.
func wait(h *harness, clock *queueClock, cond func() bool) {
	h.t.Helper()
	for range 12 {
		if cond() {
			return
		}
		clock.t = clock.t.Add(6 * time.Second)
		h.tick()
	}
	h.t.Fatalf("condition not met; top bar %q, status %q", h.topBar(), h.statusLine())
}

func bgSession(id string, busy bool) agent.Session {
	return agent.Session{Account: accMain, ID: id, Name: id, SessionID: "s-" + id, Busy: busy,
		Route: agent.Route{Kind: agent.Background, Target: id}}
}

// Очередь группы: задачи по порядку выполнения, каждая в новой фоновой сессии;
// следующая — когда bd закрыл задачу и её сессия больше не работает; всё сделано —
// очередь удаляется.
func TestQueueRunsGroupInOrder(t *testing.T) {
	clock := &queueClock{t: fixedNow}
	f := &fakeAgents{launched: agent.Launched{ID: "q1", Name: "a"}}
	h := queueHarness(t, f, clock)
	h.keys("a")
	h.wantView("Queue", "# rel", "Enter start", "when done")
	h.keys("enter")
	h.wantNoView("Enter start")
	if len(f.launches) != 1 || !strings.HasPrefix(f.launches[0], "/h/.claude|/p/proj|a|/implement a — when done") {
		t.Fatalf("launches = %q", f.launches)
	}
	if f.systems[0] != agent.ProgressPrompt("a") {
		t.Fatalf("session rule = %q", f.systems[0])
	}
	if !strings.Contains(h.topBar(), "▶ queue # rel 0/2") {
		t.Fatalf("top bar %q", h.topBar())
	}
	if f.queue == nil || f.queue.Current != "a" || f.queue.ID != "q1" || f.queue.PID != os.Getpid() {
		t.Fatalf("saved queue %+v", f.queue)
	}
	// a закрыта, но её сессия ещё работает (коммитит): b не запускается.
	f.listing = agent.Listing{Sessions: []agent.Session{bgSession("q1", true)}}
	h.fake.SetList(fixtureQueueStatus("closed", "open"))
	for range 4 {
		clock.t = clock.t.Add(6 * time.Second)
		h.tick()
	}
	if len(f.launches) != 1 {
		t.Fatalf("next started while the session works: %q", f.launches)
	}
	// Сессия закончила — запускается b.
	f.listing = agent.Listing{}
	f.launched = agent.Launched{ID: "q2", Name: "b"}
	wait(h, clock, func() bool { return len(f.launches) == 2 })
	if !strings.Contains(f.launches[1], "|b|/implement b") {
		t.Fatalf("second launch %q", f.launches[1])
	}
	// b закрыта — очередь завершена и удалена.
	h.fake.SetList(fixtureQueueStatus("closed", "closed"))
	wait(h, clock, func() bool { return f.queue == nil })
	h.wantStatus("queue rel finished: 2")
	if strings.Contains(h.topBar(), "queue") {
		t.Fatalf("top bar %q", h.topBar())
	}
}

// Сессия закончила, а задача открыта — пауза с причиной; Space в окне продолжает.
func TestQueuePausesWhenSessionEnds(t *testing.T) {
	clock := &queueClock{t: fixedNow}
	f := &fakeAgents{launched: agent.Launched{ID: "q1", Name: "a"}}
	h := queueHarness(t, f, clock)
	h.keys("a", "enter")
	f.listing = agent.Listing{} // сессии в claude agents нет: закончила
	wait(h, clock, func() bool { return f.queue != nil && f.queue.State == agent.QueuePaused })
	if f.queue.Reason != agent.PauseSessionEnded {
		t.Fatalf("reason %q", f.queue.Reason)
	}
	if !strings.Contains(h.topBar(), "⏸ queue # rel") {
		t.Fatalf("top bar %q", h.topBar())
	}
	h.keys("a")
	h.wantView("session a ended but a is open", "Space resume")
	f.listing = agent.Listing{Sessions: []agent.Session{bgSession("q1", true)}}
	h.keys("space")
	if f.queue.State != agent.QueueRunning {
		t.Fatalf("state %q", f.queue.State)
	}
}

// Очередь шла в bdv, которого больше нет: при старте — пауза «bdv был закрыт».
func TestQueuePausedAfterBdvClosed(t *testing.T) {
	clock := &queueClock{t: fixedNow}
	f := &fakeAgents{queue: &agent.Queue{Project: "/p/proj", Kind: "group", Target: "rel", Command: agent.DefaultQueueCommand,
		Account: accMain.Dir, State: agent.QueueRunning, Current: "a", ID: "q1", Name: "a", PID: 1 << 30}}
	h := queueHarness(t, f, clock)
	if f.queue.State != agent.QueuePaused || f.queue.Reason != agent.PauseBdvClosed {
		t.Fatalf("queue %+v", f.queue)
	}
	h.keys("a")
	h.wantView("bdv was closed")
	if len(f.launches) != 0 {
		t.Fatalf("launched while paused: %q", f.launches)
	}
}

// Остановить: x, затем y — очередь удаляется, сессия не трогается.
func TestQueueStop(t *testing.T) {
	clock := &queueClock{t: fixedNow}
	f := &fakeAgents{launched: agent.Launched{ID: "q1", Name: "a"}}
	h := queueHarness(t, f, clock)
	h.keys("a", "enter", "a", "x")
	h.wantView("y — stop the queue")
	h.keys("y")
	if f.queue != nil || len(f.stopped) != 0 {
		t.Fatalf("queue %+v stopped %q", f.queue, f.stopped)
	}
	h.wantStatus("queue rel stopped")
}

// Все открытые задачи ждут блокеров вне группы — нечего запускать.
func TestQueueNothingReady(t *testing.T) {
	clock := &queueClock{t: fixedNow}
	f := &fakeAgents{}
	h := queueHarness(t, f, clock)
	h.fake.SetList(fixtureQueueStatus("in_progress", "open"))
	h.keys("r", "a", "enter")
	h.wantView("no tasks ready to take")
	if len(f.launches) != 0 {
		t.Fatalf("launches %q", f.launches)
	}
}

// У эпика в окне агента — строка «Очередь по тикетам»: Enter открывает окно очереди.
func TestEpicAgentWindowOffersQueue(t *testing.T) {
	f := &fakeAgents{accs: []agent.Account{accMain}}
	h := newFlatHarness(t, fixtureMain, func(o *Options) { o.Agents = f; o.ProjectDir = "/p/proj" })
	h.wantSelected("ep")
	h.keys("a")
	h.wantView("Queue of tickets", "New session")
	h.keys("k", "enter")
	h.wantView("Queue", "Order", "Enter start")
}

// Задача закрыта, а список сессий не прочитался: неизвестно, работает ли сессия, —
// следующая не запускается.
func TestQueueWaitsWhenSessionListFails(t *testing.T) {
	clock := &queueClock{t: fixedNow}
	f := &fakeAgents{launched: agent.Launched{ID: "q1", Name: "a"}}
	h := queueHarness(t, f, clock)
	h.keys("a", "enter")
	f.listing = agent.Listing{Errors: []agent.AccountError{{Account: accMain, Err: errors.New("timeout")}}}
	h.fake.SetList(fixtureQueueStatus("closed", "open"))
	for range 6 {
		clock.t = clock.t.Add(6 * time.Second)
		h.tick()
	}
	if len(f.launches) != 1 {
		t.Fatalf("advanced without a session list: %q", f.launches)
	}
	f.listing = agent.Listing{}
	wait(h, clock, func() bool { return len(f.launches) == 2 })
}

// Очередь остановили в другом bdv (файла нет): этот перестаёт её вести.
func TestQueueStoppedElsewhere(t *testing.T) {
	clock := &queueClock{t: fixedNow}
	f := &fakeAgents{launched: agent.Launched{ID: "q1", Name: "a"}}
	h := queueHarness(t, f, clock)
	h.keys("a", "enter")
	f.listing = agent.Listing{Sessions: []agent.Session{bgSession("q1", true)}}
	f.queue = nil
	clock.t = clock.t.Add(11 * time.Second)
	h.tick()
	if strings.Contains(h.topBar(), "queue") {
		t.Fatalf("top bar %q", h.topBar())
	}
	h.fake.SetList(fixtureQueueStatus("closed", "open"))
	for range 4 {
		clock.t = clock.t.Add(6 * time.Second)
		h.tick()
	}
	if len(f.launches) != 1 {
		t.Fatalf("launches %q", f.launches)
	}
}

// Очередь ведёт другой bdv; он вышел — этот видит паузу «bdv был закрыт», а не
// «ведёт другой bdv» навсегда.
func TestQueueOwnerDiedWhileObserving(t *testing.T) {
	clock := &queueClock{t: fixedNow}
	f := &fakeAgents{queue: &agent.Queue{Project: "/p/proj", Kind: "group", Target: "rel", Command: agent.DefaultQueueCommand,
		Account: accMain.Dir, State: agent.QueueRunning, Current: "a", ID: "q1", Name: "a", PID: os.Getppid()}}
	h := queueHarness(t, f, clock)
	if !strings.Contains(h.topBar(), "run by another bdv") {
		t.Fatalf("top bar %q", h.topBar())
	}
	f.queue.PID = 1 << 30 // тот bdv вышел
	clock.t = clock.t.Add(11 * time.Second)
	h.tick()
	if f.queue.State != agent.QueuePaused || f.queue.Reason != agent.PauseBdvClosed {
		t.Fatalf("queue %+v", f.queue)
	}
	if !strings.Contains(h.topBar(), "⏸ queue # rel") {
		t.Fatalf("top bar %q", h.topBar())
	}
}

// Группы больше нет — пауза «цели нет», а верхняя строка по-прежнему пишет её как
// группу: «# rel».
func TestQueueTargetGoneKeepsGroupName(t *testing.T) {
	clock := &queueClock{t: fixedNow}
	f := &fakeAgents{launched: agent.Launched{ID: "q1", Name: "a"}}
	h := queueHarness(t, f, clock)
	h.keys("a", "enter")
	h.fake.SetList(strings.ReplaceAll(fixtureQueue, `"group:rel"`, `"x"`))
	wait(h, clock, func() bool { return f.queue != nil && f.queue.Reason == agent.PauseTargetGone })
	if !strings.Contains(h.topBar(), "⏸ queue # rel") {
		t.Fatalf("top bar %q", h.topBar())
	}
}

// Узкое окно: ход очереди в верхней строке важнее имени проекта — имя сокращается или
// уходит, очередь видна целиком.
func TestQueueBarBeatsProjectName(t *testing.T) {
	clock := &queueClock{t: fixedNow}
	f := &fakeAgents{launched: agent.Launched{ID: "q1", Name: "a"}}
	h := queueHarness(t, f, clock)
	h.m.o.Project = "very-long-project-name-for-the-top-bar"
	h.keys("a", "enter")
	for _, w := range []int{60, 80} {
		h.send(tea.WindowSizeMsg{Width: w, Height: 24})
		if top := h.topBar(); !strings.Contains(top, "▶ queue # rel 0/2") {
			t.Fatalf("очередь не видна в %d колонках: %q", w, top)
		}
	}
}
