// Пакет queue — движок очереди: задачи группы или эпика по одной, каждая в новой
// фоновой сессии (claude --bg). Следующая — когда bd закрыл задачу и её сессия больше
// не работает: две сессии не правят репозиторий разом.
//
// Движок только решает: по тому, что видит bdv (лес задач, когда запрошен его список,
// список сессий аккаунта очереди, время), Step говорит, что делать дальше. Запускает
// сессии, читает bd и пишет файл очереди вызывающий (app/queue.go); он же рисует окно.
package queue

import (
	"errors"
	"slices"
	"time"

	"github.com/nizom333/bdv/internal/agent"
	"github.com/nizom333/bdv/internal/bd"
	"github.com/nizom333/bdv/internal/tree"
)

// SessionsEvery — как часто ведущий bdv спрашивает сессии аккаунта очереди: список
// собирается дольше секунды, а очередь ждёт конца сессии без спешки.
const SessionsEvery = 5 * time.Second

// LaunchGrace — сколько после запуска сессии её отсутствие в claude agents не значит,
// что она закончила: список мог собраться до запуска.
const LaunchGrace = 20 * time.Second

// Engine — очередь проекта, как её видит этот bdv. Нулевое значение не годится: New.
type Engine struct {
	q     *agent.Queue
	pid   int
	alive func(int) bool
	r     run
}

// run — то, что очередь видела, но не пишет в файл: когда заметила закрытие задачи и
// пропажу сессии, последний список сессий её аккаунта, идут ли его запрос и запуск.
type run struct {
	closedAt, endedAt time.Time
	live              agent.Listing
	liveAt            time.Time
	livePending       bool
	launching         bool
}

// New — движок bdv с PID pid; alive говорит, жив ли процесс (bdv, ведущий очередь).
func New(pid int, alive func(int) bool) Engine { return Engine{pid: pid, alive: alive} }

// View — что видит bdv на шаге очереди.
type View struct {
	Forest   *tree.Forest    // nil — задачи ещё не прочитаны
	ListAt   time.Time       // когда запрошен список задач, из которого Forest
	Accounts []agent.Account // все аккаунты (и скрытые): очередь ищет свой по папке
	Now      time.Time
}

// Kind — что делать по решению Step.
type Kind int

const (
	Wait         Kind = iota // ничего
	Launch                   // запустить сессию для Issue в Account; очередь изменилась — записать
	Paused                   // очередь встала на паузу (Reason, Detail): записать и сказать почему
	ListSessions             // запросить сессии Account и отдать их Sessions
	ReloadTasks              // перечитать задачи: список, запрошенный после этого решения
	Finished                 // всё сделано: очереди больше нет (Queue — какой она была)
)

// Decision — решение шага.
type Decision struct {
	Kind    Kind
	Issue   *bd.Issue
	Account agent.Account
	Queue   *agent.Queue
}

// Почему новая очередь не стартует (CanStart).
var (
	ErrLaunching = errors.New("a queue launch is still running")
	ErrBusy      = errors.New("the project already has a queue")
	ErrNothing   = errors.New("no task ready to take")
)

// Toggled — итог Toggle.
type Toggled int

const (
	PausedByUser Toggled = iota // на паузе: записать
	Resumed                     // продолжает этот bdv: записать, Step, WantSessions(force)
	Elsewhere                   // идёт в другом bdv: не трогать
)

// Queue — очередь, nil — нет. Только читать: менять её — методами движка.
func (e Engine) Queue() *agent.Queue { return e.q }

// Driver — этот bdv ведёт очередь (другой bdv того же проекта только показывает её).
func (e Engine) Driver() bool { return e.q != nil && e.q.PID == e.pid }

// Taken — очередь идёт в другом живом bdv: этот её не трогает.
func (e Engine) Taken() bool {
	return e.q != nil && e.q.State == agent.QueueRunning && !e.Driver() && e.alive(e.q.PID)
}

// Sync сверяет очередь с файлом проекта fq (nil — файла нет): её могли запустить,
// остановить или перехватить в другом bdv. Ведущий остаётся ведущим, пока файл за ним.
// Чужая идущая очередь, чей bdv вышел, встаёт на паузу «bdv был закрыт»; save — её
// надо записать. При старте bdv — то же: очередь прошлого запуска на паузе.
func (e *Engine) Sync(fq *agent.Queue) (save bool) {
	if e.Driver() {
		switch {
		case fq == nil:
			e.q = nil // остановили в другом bdv
			e.forget()
		case fq.PID != e.pid:
			e.q = fq // продолжил другой bdv: он и ведёт
		}
		return false
	}
	e.q = fq
	if fq != nil && fq.State == agent.QueueRunning && fq.PID != e.pid && !e.alive(fq.PID) {
		fq.State, fq.Reason, fq.Detail = agent.QueuePaused, agent.PauseBdvClosed, ""
		return true
	}
	return false
}

// Launching — запуск сессии ещё не ответил: новая очередь не стартует.
func (e Engine) Launching() bool { return e.r.launching }

// CanStart — можно ли начать новую очередь цели kind/target по лесу f.
func (e Engine) CanStart(f *tree.Forest, kind, target string) error {
	switch {
	case e.r.launching:
		return ErrLaunching
	case e.q != nil:
		return ErrBusy
	}
	if rows, ok := Rows(f, kind, target); !ok || tree.NextReady(rows) == nil {
		return ErrNothing
	}
	return nil
}

// Start — новая очередь q: идёт, ведёт её этот bdv.
func (e *Engine) Start(q agent.Queue) {
	q.State, q.PID = agent.QueueRunning, e.pid
	e.q = &q
	e.r = run{}
}

// Toggle — Space: пауза идущей или продолжение. Продолжает этот bdv (он и ведёт дальше).
// Только при Queue() != nil.
func (e *Engine) Toggle() Toggled {
	q := e.q
	if q.State == agent.QueueRunning {
		if !e.Driver() {
			return Elsewhere
		}
		q.State, q.Reason, q.Detail = agent.QueuePaused, agent.PauseUser, ""
		return PausedByUser
	}
	if q.Current != "" && (q.ID == "" || q.Reason == agent.PauseSessionEnded || q.Reason == agent.PauseLaunchFailed) {
		// Сессии задачи нет (закончила, не запустилась, ответ запуска потерян): задача
		// снова в очереди — открытая и готовая получит новую сессию.
		clearCurrent(q)
	}
	q.State, q.Reason, q.Detail, q.PID = agent.QueueRunning, "", "", e.pid
	e.forget()
	return Resumed
}

// Stop — x, y: очереди больше нет; сессия не трогается. Идущий запуск не забывается:
// пока он не ответил, новая очередь не стартует.
func (e *Engine) Stop() {
	e.q = nil
	e.forget()
}

// forget забывает увиденное, кроме идущего запуска: его ответ придёт всё равно.
func (e *Engine) forget() { e.r = run{launching: e.r.launching} }

// clearCurrent — у очереди нет текущей задачи.
func clearCurrent(q *agent.Queue) { q.Current, q.ID, q.Name, q.Since = "", "", "", time.Time{} }

// WantSessions — нужен ли список сессий аккаунта очереди (её текущей задачи); не два
// запроса разом. Опрос (force=false) — только у ведущего идущей очереди и не чаще
// SessionsEvery; force — сейчас (после Resumed): даже если шаг сразу поставил её на
// паузу, окно покажет, ждёт ли сессия человека. Да — запросить и отдать их Sessions.
func (e *Engine) WantSessions(now time.Time, accs []agent.Account, force bool) (agent.Account, bool) {
	if !force && (!e.Driver() || e.q.State != agent.QueueRunning) {
		return agent.Account{}, false
	}
	d := e.listSessions(now, accs, force)
	return d.Account, d.Kind == ListSessions
}

// Step — шаг очереди: после каждого списка задач и списка сессий. Ничего не делает,
// если очереди нет, она на паузе или её ведёт другой bdv.
func (e *Engine) Step(v View) Decision {
	q := e.q
	if q == nil || q.State != agent.QueueRunning || !e.Driver() || e.r.launching || v.Forest == nil {
		return Decision{}
	}
	rows, ok := Rows(v.Forest, q.Kind, q.Target)
	if !ok {
		return e.pause(agent.PauseTargetGone, "")
	}
	if q.Current != "" {
		is, found := v.Forest.Issue(q.Current)
		s, seen, fresh := e.Session()
		if found && is.Status != "closed" {
			// Задача открыта: сессия работает или ждёт человека — ждём. Пропала из
			// claude agents (закончила) — ещё раз читаем bd: закрытие могло не дойти.
			if !fresh || seen || q.ID == "" || e.r.liveAt.Sub(q.Since) < LaunchGrace {
				e.r.endedAt = time.Time{}
				return Decision{}
			}
			if e.r.endedAt.IsZero() {
				e.r.endedAt = v.Now
				return Decision{Kind: ReloadTasks}
			}
			// Список запрошен после того, как сессия пропала, — а не шёл уже до этого.
			if !v.ListAt.Before(e.r.endedAt) {
				return e.pause(agent.PauseSessionEnded, q.Name)
			}
			return Decision{}
		}
		// Задача закрыта (или исчезла): дальше — когда сессия больше не работает, по
		// списку сессий, собранному после того, как закрытие замечено.
		if q.ID != "" {
			if e.r.closedAt.IsZero() {
				e.r.closedAt = v.Now
				return e.listSessions(v.Now, v.Accounts, true)
			}
			// Список сессий — свежий и без ошибок: не прочитался — не значит, что она не работает.
			if !e.r.liveAt.After(e.r.closedAt) || !fresh || (seen && s.Busy) {
				return Decision{}
			}
		}
		if found {
			q.Done = append(q.Done, q.Current)
		}
		clearCurrent(q)
		e.r.closedAt, e.r.endedAt = time.Time{}, time.Time{}
	}
	next := tree.NextReady(rows)
	if next == nil {
		for _, r := range rows {
			if r.Issue.Status != "closed" {
				return e.pause(agent.PauseNoReady, "")
			}
		}
		e.q, e.r = nil, run{}
		return Decision{Kind: Finished, Queue: q}
	}
	return e.launch(next, v)
}

// launch отмечает задачу is текущей и решает запустить её сессию.
func (e *Engine) launch(is *bd.Issue, v View) Decision {
	acc, ok := account(v.Accounts, e.q.Account)
	if !ok {
		return e.pause(agent.PauseLaunchFailed, agent.FolderName(e.q.Account))
	}
	e.q.Current, e.q.Since = is.ID, v.Now
	e.r.launching = true
	return Decision{Kind: Launch, Issue: is, Account: acc}
}

// listSessions решает запросить сессии аккаунта очереди: force — сейчас, иначе не
// чаще SessionsEvery. Wait — не нужно: запрос уже идёт, текущей задачи нет, аккаунта нет.
func (e *Engine) listSessions(now time.Time, accs []agent.Account, force bool) Decision {
	q := e.q
	if q == nil || e.r.livePending || q.Current == "" {
		return Decision{}
	}
	if !force && !e.r.liveAt.IsZero() && now.Sub(e.r.liveAt) < SessionsEvery {
		return Decision{}
	}
	acc, ok := account(accs, q.Account)
	if !ok || acc.Dir == "" {
		return Decision{}
	}
	e.r.livePending = true
	return Decision{Kind: ListSessions, Account: acc}
}

// Sessions — ответ на ListSessions: список сессий аккаунта очереди, собранный в at.
// Дальше — Step.
func (e *Engine) Sessions(l agent.Listing, at time.Time) {
	e.r.livePending = false
	e.r.live, e.r.liveAt = l, at
}

// Session — сессия текущей задачи в последнем списке её аккаунта: seen — она там
// есть; fresh — список есть и без ошибок.
func (e Engine) Session() (s agent.Session, seen, fresh bool) {
	if e.q == nil || e.r.liveAt.IsZero() || len(e.r.live.Errors) > 0 {
		return agent.Session{}, false, false
	}
	for _, x := range e.r.live.Sessions {
		if e.q.ID != "" && x.ID == e.q.ID && x.Account.Dir == e.q.Account {
			return x, true, true
		}
	}
	return agent.Session{}, false, true
}

// LaunchOK — запуск сессии задачи issue ответил l; false — ответ устарел (очередь
// остановили или текущая уже другая): не применён.
func (e *Engine) LaunchOK(issue string, l agent.Launched) bool {
	e.r.launching = false
	if e.q == nil || e.q.Current != issue {
		return false
	}
	e.q.ID, e.q.Name = l.ID, l.Name
	return true
}

// LaunchFailed — сессия задачи issue не запустилась (detail — ошибка одной строкой):
// пауза. false — ответ устарел.
func (e *Engine) LaunchFailed(issue, detail string) bool {
	e.r.launching = false
	if e.q == nil || e.q.Current != issue {
		return false
	}
	e.q.Current, e.q.Since = "", time.Time{}
	e.pause(agent.PauseLaunchFailed, detail)
	return true
}

// pause ставит очередь на паузу с причиной; из увиденного остаётся только список сессий.
func (e *Engine) pause(reason, detail string) Decision {
	e.q.State, e.q.Reason, e.q.Detail = agent.QueuePaused, reason, detail
	e.r = run{live: e.r.live, liveAt: e.r.liveAt}
	return Decision{Kind: Paused}
}

// account — аккаунт с папкой dir (последний из совпавших).
func account(accs []agent.Account, dir string) (acc agent.Account, ok bool) {
	for _, a := range accs {
		if a.Dir == dir {
			acc, ok = a, true
		}
	}
	return acc, ok
}

// Rows — задачи цели очереди по порядку выполнения: тикеты эпика (kind "epic") или
// своя группа ("group"); ok=false — цели нет.
func Rows(f *tree.Forest, kind, target string) ([]tree.TicketRow, bool) {
	if f == nil {
		return nil, false
	}
	if kind == "epic" {
		if _, ok := f.Issue(target); !ok {
			return nil, false
		}
		return f.TicketTree(target), true
	}
	if !slices.Contains(f.LabelGroups(), target) {
		return nil, false
	}
	return f.LabelGroupTree(target), true
}

// Progress — сделано и всего у цели очереди; цели нет — 0 и 0.
func Progress(f *tree.Forest, kind, target string) (done, total int) {
	rows, _ := Rows(f, kind, target)
	for _, r := range rows {
		total++
		if r.Issue.Status == "closed" {
			done++
		}
	}
	return done, total
}
