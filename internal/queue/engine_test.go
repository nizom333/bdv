package queue

import (
	"testing"
	"time"

	"github.com/nizom333/bdv/internal/agent"
	"github.com/nizom333/bdv/internal/bd"
	"github.com/nizom333/bdv/internal/tree"
)

const (
	self  = 100 // PID этого bdv
	other = 200 // PID другого bdv того же проекта
)

var (
	t0  = time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	acc = agent.Account{Dir: "/h/.claude", Main: true}
)

// group — группа rel: a, затем b (ждёт a); статусы a и b.
func group(a, b string) *tree.Forest {
	return tree.Build([]bd.Issue{
		{ID: "a", Title: "Схема", Status: a, Labels: []string{"group:rel"}, CreatedAt: t0},
		{ID: "b", Title: "API", Status: b, Labels: []string{"group:rel"}, CreatedAt: t0.Add(time.Hour),
			Dependencies: []bd.Dep{{IssueID: "b", DependsOnID: "a", Type: "blocks"}}},
	})
}

// alive — живы только self и other.
func alive(pid int) bool { return pid == self || pid == other }

func newQueue() agent.Queue {
	return agent.Queue{Project: "/p", Kind: "group", Target: "rel", Command: "/implement {id}",
		Account: acc.Dir, Started: t0}
}

// started — движок этого bdv с запущенной очередью группы rel.
func started(t *testing.T) *Engine {
	t.Helper()
	e := New(self, alive)
	e.Start(newQueue())
	return &e
}

func view(f *tree.Forest, now time.Time) View {
	return View{Forest: f, ListAt: now, Accounts: []agent.Account{acc}, Now: now}
}

// Очередь берёт первую готовую задачу и, пока её запуск не ответил, больше ничего
// не запускает.
func TestStepLaunchesFirstReady(t *testing.T) {
	e := started(t)
	d := e.Step(view(group("open", "open"), t0))
	if d.Kind != Launch || d.Issue.ID != "a" || d.Account.Dir != acc.Dir {
		t.Fatalf("decision %+v", d)
	}
	if q := e.Queue(); q.Current != "a" || q.Since != t0 || q.PID != self || q.State != agent.QueueRunning {
		t.Fatalf("queue %+v", q)
	}
	if d := e.Step(view(group("open", "open"), t0)); d.Kind != Wait {
		t.Fatalf("second step while launching: %+v", d)
	}
}

// Ответ запуска: удачный запоминает сессию задачи; запоздалый — для другой задачи —
// не применяется.
func TestLaunchOKRemembersSession(t *testing.T) {
	e := started(t)
	e.Step(view(group("open", "open"), t0))
	if e.LaunchOK("b", agent.Launched{ID: "x", Name: "x"}) {
		t.Fatal("answer for another task applied")
	}
	if !e.LaunchOK("a", agent.Launched{ID: "q1", Name: "a"}) {
		t.Fatal("answer not applied")
	}
	if q := e.Queue(); q.ID != "q1" || q.Name != "a" || e.Launching() {
		t.Fatalf("queue %+v launching %v", q, e.Launching())
	}
}

// Сессия не запустилась — пауза с ошибкой; задача снова не текущая.
func TestLaunchFailedPauses(t *testing.T) {
	e := started(t)
	e.Step(view(group("open", "open"), t0))
	if !e.LaunchFailed("a", "no claude") {
		t.Fatal("failure not applied")
	}
	q := e.Queue()
	if q.State != agent.QueuePaused || q.Reason != agent.PauseLaunchFailed || q.Detail != "no claude" || q.Current != "" {
		t.Fatalf("queue %+v", q)
	}
}

// Аккаунта очереди больше нет — пауза «не запустилась» с именем его папки.
func TestStepPausesWithoutAccount(t *testing.T) {
	e := started(t)
	v := view(group("open", "open"), t0)
	v.Accounts = nil
	d := e.Step(v)
	if q := e.Queue(); d.Kind != Paused || q.Reason != agent.PauseLaunchFailed || q.Detail != ".claude" {
		t.Fatalf("decision %+v queue %+v", d, q)
	}
}

func bg(id string, busy bool) agent.Session {
	return agent.Session{Account: acc, ID: id, Name: id, Busy: busy}
}

// launched — очередь, у которой сессия q1 задачи a запущена в t0.
func launched(t *testing.T) *Engine {
	t.Helper()
	e := started(t)
	e.Step(view(group("open", "open"), t0))
	e.LaunchOK("a", agent.Launched{ID: "q1", Name: "a"})
	return e
}

// Задача закрыта, а её сессия ещё работает (коммитит) — следующая не запускается;
// очередь просит список сессий, собранный после того, как закрытие замечено.
// Сессия закончила — запускается следующая, закрытая — в Done.
func TestClosedTaskWaitsForItsSession(t *testing.T) {
	e := launched(t)
	closed := group("closed", "open")
	t1 := t0.Add(30 * time.Second)
	d := e.Step(view(closed, t1))
	if d.Kind != ListSessions || d.Account.Dir != acc.Dir {
		t.Fatalf("closed noticed: %+v", d)
	}
	// Список, собранный до того, как закрытие замечено, не в счёт.
	e.Sessions(agent.Listing{}, t1.Add(-time.Second))
	if d := e.Step(view(closed, t1)); d.Kind != Wait {
		t.Fatalf("stale listing: %+v", d)
	}
	e.Sessions(agent.Listing{Sessions: []agent.Session{bg("q1", true)}}, t1.Add(time.Second))
	if d := e.Step(view(closed, t1.Add(time.Second))); d.Kind != Wait {
		t.Fatalf("session busy: %+v", d)
	}
	e.Sessions(agent.Listing{}, t1.Add(6*time.Second))
	d = e.Step(view(closed, t1.Add(6*time.Second)))
	if d.Kind != Launch || d.Issue.ID != "b" {
		t.Fatalf("session ended: %+v", d)
	}
	if q := e.Queue(); len(q.Done) != 1 || q.Done[0] != "a" || q.Current != "b" || q.ID != "" {
		t.Fatalf("queue %+v", q)
	}
}

// Список сессий не прочитался: неизвестно, работает ли сессия, — ждать.
func TestClosedTaskWaitsWhenSessionListFails(t *testing.T) {
	e := launched(t)
	closed := group("closed", "open")
	t1 := t0.Add(30 * time.Second)
	e.Step(view(closed, t1))
	e.Sessions(agent.Listing{Errors: []agent.AccountError{{Account: acc}}}, t1.Add(time.Second))
	if d := e.Step(view(closed, t1.Add(time.Second))); d.Kind != Wait {
		t.Fatalf("decision %+v", d)
	}
}

// Задача открыта, а её сессии нет в списке. Сразу после запуска это не в счёт (список
// мог собраться до запуска); потом — ещё раз читается bd (закрытие могло не дойти), и
// если по списку задач, запрошенному после пропажи, задача всё ещё открыта, — пауза.
func TestOpenTaskWithEndedSessionPauses(t *testing.T) {
	e := launched(t)
	open := group("open", "open")
	e.Sessions(agent.Listing{}, t0.Add(LaunchGrace/2))
	if d := e.Step(view(open, t0.Add(LaunchGrace/2))); d.Kind != Wait {
		t.Fatalf("within grace: %+v", d)
	}
	t1 := t0.Add(LaunchGrace + time.Second)
	e.Sessions(agent.Listing{}, t1)
	if d := e.Step(view(open, t1)); d.Kind != ReloadTasks {
		t.Fatalf("session gone: %+v", d)
	}
	// Список задач, запрошенный до пропажи, — ещё не ответ.
	v := view(open, t1)
	v.ListAt = t1.Add(-time.Second)
	if d := e.Step(v); d.Kind != Wait {
		t.Fatalf("stale task list: %+v", d)
	}
	d := e.Step(view(open, t1.Add(time.Second)))
	if q := e.Queue(); d.Kind != Paused || q.Reason != agent.PauseSessionEnded || q.Detail != "a" {
		t.Fatalf("decision %+v queue %+v", d, q)
	}
}

// Сессия открытой задачи снова в списке — пропажа забыта.
func TestOpenTaskSessionBackForgetsEnd(t *testing.T) {
	e := launched(t)
	open := group("open", "open")
	t1 := t0.Add(LaunchGrace + time.Second)
	e.Sessions(agent.Listing{}, t1)
	e.Step(view(open, t1))
	e.Sessions(agent.Listing{Sessions: []agent.Session{bg("q1", true)}}, t1.Add(time.Second))
	e.Step(view(open, t1.Add(time.Second)))
	e.Sessions(agent.Listing{}, t1.Add(2*time.Second))
	if d := e.Step(view(open, t1.Add(2*time.Second))); d.Kind != ReloadTasks {
		t.Fatalf("end not forgotten: %+v", d)
	}
}

// Все открытые задачи ждут блокеров — пауза «нечего брать».
func TestStepPausesWhenNothingReady(t *testing.T) {
	e := started(t)
	d := e.Step(view(group("in_progress", "open"), t0))
	if q := e.Queue(); d.Kind != Paused || q.Reason != agent.PauseNoReady {
		t.Fatalf("decision %+v queue %+v", d, q)
	}
}

// Пауза «нечего брать» сама не снимается: блокер закрылся — очередь стоит, пока Space
// её не продолжит; тогда она берёт освободившуюся задачу.
func TestNoReadyResumesBySpace(t *testing.T) {
	e := started(t)
	e.Step(view(group("in_progress", "open"), t0)) // b ждёт a — пауза
	free := group("closed", "open")
	if d := e.Step(view(free, t0.Add(time.Minute))); d.Kind != Wait || e.Queue().Reason != agent.PauseNoReady {
		t.Fatalf("resumed by itself: %+v %+v", d, e.Queue())
	}
	if got := e.Toggle(); got != Resumed {
		t.Fatalf("toggle = %v", got)
	}
	if d := e.Step(view(free, t0.Add(2*time.Minute))); d.Kind != Launch || d.Issue.ID != "b" {
		t.Fatalf("after Space: %+v", d)
	}
}

// Всё закрыто — очередь закончена: движок её забывает, решение несёт её итог.
func TestStepFinishesWhenAllClosed(t *testing.T) {
	e := launched(t)
	e.Step(view(group("closed", "closed"), t0.Add(time.Minute)))
	e.Sessions(agent.Listing{}, t0.Add(time.Minute+time.Second))
	d := e.Step(view(group("closed", "closed"), t0.Add(time.Minute+time.Second)))
	if d.Kind != Finished || d.Queue == nil || d.Queue.Target != "rel" || len(d.Queue.Done) != 1 {
		t.Fatalf("decision %+v", d)
	}
	if e.Queue() != nil {
		t.Fatalf("queue kept: %+v", e.Queue())
	}
}

// Группы больше нет — пауза «цели нет».
func TestStepPausesWhenTargetGone(t *testing.T) {
	e := started(t)
	d := e.Step(view(tree.Build([]bd.Issue{{ID: "c", Status: "open"}}), t0))
	if q := e.Queue(); d.Kind != Paused || q.Reason != agent.PauseTargetGone {
		t.Fatalf("decision %+v queue %+v", d, q)
	}
}

func fileQueue(pid int) *agent.Queue {
	q := newQueue()
	q.State, q.PID, q.Current, q.ID = agent.QueueRunning, pid, "a", "q1"
	return &q
}

// Очередь в файле шла в bdv, которого больше нет, — пауза «bdv был закрыт», её надо
// записать; шла в живом другом bdv — этот только показывает её.
func TestSyncOwnership(t *testing.T) {
	e := New(self, alive)
	if !e.Sync(fileQueue(300)) {
		t.Fatal("dead owner: not saved")
	}
	if q := e.Queue(); q.State != agent.QueuePaused || q.Reason != agent.PauseBdvClosed || e.Taken() {
		t.Fatalf("dead owner: %+v", q)
	}
	e = New(self, alive)
	if e.Sync(fileQueue(other)) || !e.Taken() || e.Driver() {
		t.Fatalf("live owner: taken %v driver %v", e.Taken(), e.Driver())
	}
	if d := e.Step(view(group("open", "open"), t0)); d.Kind != Wait {
		t.Fatalf("stepped another bdv's queue: %+v", d)
	}
	if e.Sync(nil); e.Queue() != nil {
		t.Fatal("file removed, queue kept")
	}
}

// Ведущий остаётся ведущим, пока файл за ним: остановили в другом bdv (файла нет) —
// очереди нет, но идущий запуск не забыт; продолжил другой bdv — ведёт он.
func TestSyncDriver(t *testing.T) {
	e := started(t)
	e.Step(view(group("open", "open"), t0)) // запуск a идёт
	e.Sync(nil)
	if e.Queue() != nil || !e.Launching() {
		t.Fatalf("stopped elsewhere: queue %+v launching %v", e.Queue(), e.Launching())
	}
	e = launched(t)
	e.Sync(fileQueue(other))
	if e.Driver() || e.Queue().PID != other {
		t.Fatalf("taken over: %+v", e.Queue())
	}
	e = launched(t)
	f := fileQueue(self)
	f.Current = "stale"
	e.Sync(f)
	if e.Queue().Current != "a" {
		t.Fatalf("driver replaced by its own file: %+v", e.Queue())
	}
}

// Space: идущая — на паузу «по клавише»; на паузе — продолжает этот bdv. Сессии задачи
// нет (закончила, не запустилась, ответ запуска потерян) — задача снова в очереди.
func TestToggle(t *testing.T) {
	e := launched(t)
	if got := e.Toggle(); got != PausedByUser || e.Queue().Reason != agent.PauseUser {
		t.Fatalf("pause: %v %+v", got, e.Queue())
	}
	if got := e.Toggle(); got != Resumed || e.Queue().State != agent.QueueRunning || e.Queue().Current != "a" {
		t.Fatalf("resume keeps live session: %v %+v", got, e.Queue())
	}
	e.pause(agent.PauseSessionEnded, "a")
	e.Toggle()
	if q := e.Queue(); q.Current != "" || q.ID != "" {
		t.Fatalf("ended session's task not requeued: %+v", q)
	}
	e = fresh()
	fq := fileQueue(300)
	e.Sync(fq) // пауза «bdv был закрыт»
	e.Toggle()
	if q := e.Queue(); q.PID != self || !e.Driver() || q.Current != "a" {
		t.Fatalf("resumed here: %+v", q)
	}
	e = fresh()
	e.Sync(fileQueue(other))
	if got := e.Toggle(); got != Elsewhere {
		t.Fatalf("another bdv's queue: %v", got)
	}
}

// x, y: очереди нет, но идущий запуск не забыт — новая не стартует, пока он не ответил.
func TestStopKeepsLaunching(t *testing.T) {
	e := started(t)
	e.Step(view(group("open", "open"), t0))
	e.Stop()
	if e.Queue() != nil || !e.Launching() {
		t.Fatalf("queue %+v launching %v", e.Queue(), e.Launching())
	}
	if err := e.CanStart(group("open", "open"), tree.GroupSet, "rel"); err != ErrLaunching {
		t.Fatalf("CanStart = %v", err)
	}
}

// Новая очередь: одна на проект; нужна хотя бы одна готовая задача.
func TestCanStart(t *testing.T) {
	e := New(self, alive)
	if err := e.CanStart(group("open", "open"), tree.GroupSet, "rel"); err != nil {
		t.Fatalf("ready group: %v", err)
	}
	if err := e.CanStart(group("in_progress", "open"), tree.GroupSet, "rel"); err != ErrNothing {
		t.Fatalf("nothing ready: %v", err)
	}
	if err := e.CanStart(group("open", "open"), tree.GroupSet, "nope"); err != ErrNothing {
		t.Fatalf("no target: %v", err)
	}
	e.Sync(fileQueue(other))
	if err := e.CanStart(group("open", "open"), tree.GroupSet, "rel"); err != ErrBusy {
		t.Fatalf("another queue: %v", err)
	}
}

// Опрос: ведущий спрашивает сессии текущей задачи не чаще SessionsEvery и не два
// запроса разом; force — сразу.
func TestWantSessions(t *testing.T) {
	e := launched(t)
	accs := []agent.Account{acc}
	if a, ok := e.WantSessions(t0, accs, false); !ok || a.Dir != acc.Dir {
		t.Fatal("first poll")
	}
	if _, ok := e.WantSessions(t0, accs, true); ok {
		t.Fatal("second request while one is pending")
	}
	e.Sessions(agent.Listing{}, t0)
	if _, ok := e.WantSessions(t0.Add(SessionsEvery-time.Second), accs, false); ok {
		t.Fatal("polled too soon")
	}
	if _, ok := e.WantSessions(t0.Add(time.Second), accs, true); !ok {
		t.Fatal("forced")
	}
	e = fresh()
	e.Sync(fileQueue(other))
	if _, ok := e.WantSessions(t0, accs, false); ok {
		t.Fatal("polled for another bdv's queue")
	}
}

// fresh — движок этого bdv без очереди.
func fresh() *Engine {
	e := New(self, alive)
	return &e
}

// force спрашивает сессии, даже если очередь уже на паузе (Space продолжил, а шаг сразу
// поставил её на паузу): окно на паузе показывает, ждёт ли сессия человека.
func TestWantSessionsForcedWhilePaused(t *testing.T) {
	e := launched(t)
	e.Toggle() // пауза по клавише
	if _, ok := e.WantSessions(t0, []agent.Account{acc}, false); ok {
		t.Fatal("polled a paused queue")
	}
	if _, ok := e.WantSessions(t0, []agent.Account{acc}, true); !ok {
		t.Fatal("forced request refused")
	}
}
