package app

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/nizom333/bdv/internal/agent"
	"github.com/nizom333/bdv/internal/bd"
	"github.com/nizom333/bdv/internal/card"
	"github.com/nizom333/bdv/internal/tree"
)

// --- Очередь: задачи группы или эпика по одной, каждая в новой сессии ---
//
// a на своей группе (вкладка «Спеки») или строка «Очередь по тикетам» в окне агента
// эпика открывают окно очереди. Enter запускает: bdv берёт первую готовую задачу
// (tree.NextReady по порядку выполнения) и запускает для неё фоновую сессию
// (claude --bg) с командой очереди. Следующая — когда bd закрыл задачу и её сессия
// больше не работает (две сессии не правят репозиторий разом). Сессия закончила, а
// задача открыта; все открытые ждут блокеров; сессия не запустилась — пауза, верхняя
// строка говорит почему. Очередь в файле проекта (agent.Queue): закрытый bdv при
// следующем старте показывает её на паузе, Space продолжает.

// launchGrace — сколько после запуска сессии её отсутствие в claude agents не значит,
// что она закончила: список мог собраться до запуска.
const launchGrace = 20 * time.Second

// queueWin — окно очереди.
type queueWin struct {
	open    bool
	kind    string // "group" | "epic"
	target  string // имя группы или ID эпика
	tpl     string // шаблон команды на этот запуск
	newDir  string // аккаунт новых сессий (←→)
	accs    []agent.Account
	editing bool
	input   textinput.Model
	note    string
	confirm bool // x: ждём y
}

// queueRun — то, что очередь видела, но не пишет в файл: когда заметила закрытие
// задачи и пропажу сессии, последний список сессий её аккаунта.
type queueRun struct {
	closedAt, endedAt time.Time
	live              agent.Listing
	liveAt            time.Time
	livePending       bool
	launching         bool
}

type (
	queueLaunchedMsg struct {
		issue string
		acc   agent.Account
		l     agent.Launched
		err   error
	}
	queueLiveMsg struct {
		l  agent.Listing
		at time.Time
	}
)

// queueDriver — этот bdv ведёт очередь (другой bdv того же проекта только показывает).
func (m Model) queueDriver() bool { return m.q != nil && m.q.PID == os.Getpid() }

// loadQueue — очередь проекта при первой загрузке. Шла в bdv, которого больше нет, —
// пауза «bdv был закрыт»: сам по себе она не продолжится.
func (m *Model) loadQueue() {
	if m.o.Agents == nil {
		return
	}
	q, err := m.o.Agents.Queue(m.projectDir())
	if err != nil || q == nil {
		return
	}
	m.q = q
	if q.State == agent.QueueRunning && q.PID != os.Getpid() && !agent.Alive(q.PID) {
		q.State, q.Reason, q.Detail = agent.QueuePaused, agent.PauseBdvClosed, ""
		_ = m.o.Agents.SaveQueue(q)
	}
}

// queueRows — задачи цели очереди по порядку выполнения; ok=false — цели нет.
func (m Model) queueRows(kind, target string) ([]tree.TicketRow, bool) {
	if m.forest == nil {
		return nil, false
	}
	if kind == "epic" {
		if _, ok := m.forest.Issue(target); !ok {
			return nil, false
		}
		return m.forest.TicketTree(target), true
	}
	if !slices.Contains(m.forest.LabelGroups(), target) {
		return nil, false
	}
	return m.forest.LabelGroupTree(target), true
}

// queueSaved записывает очередь; ошибка — в тост (очередь продолжает в памяти).
func (m *Model) queueSaved() tea.Cmd {
	if err := m.o.Agents.SaveQueue(m.q); err != nil {
		return m.showToast(warn(m.t.AgentConfigFailed(oneLine(err))), agentToastFor)
	}
	return nil
}

// queuePause ставит очередь на паузу с причиной и говорит об этом.
func (m *Model) queuePause(reason, detail string) tea.Cmd {
	m.q.State, m.q.Reason, m.q.Detail = agent.QueuePaused, reason, detail
	m.qr = queueRun{live: m.qr.live, liveAt: m.qr.liveAt}
	return tea.Batch(m.queueSaved(), m.showToast(warn(m.queueReason()), agentToastFor))
}

// queueStep — шаг очереди: после каждого списка задач и списка сессий. Ничего не делает,
// если очереди нет, она на паузе или её ведёт другой bdv.
func (m *Model) queueStep() tea.Cmd {
	q := m.q
	if q == nil || q.State != agent.QueueRunning || !m.queueDriver() || m.qr.launching || m.forest == nil {
		return nil
	}
	rows, ok := m.queueRows(q.Kind, q.Target)
	if !ok {
		return m.queuePause(agent.PauseTargetGone, "")
	}
	now := m.o.Now()
	if q.Current != "" {
		is, found := m.forest.Issue(q.Current)
		s, seen, fresh := m.queueSession()
		if found && is.Status != "closed" {
			// Задача открыта: сессия работает или ждёт человека — ждём. Пропала из
			// claude agents (закончила) — ещё раз читаем bd: закрытие могло не дойти.
			if !fresh || seen || q.ID == "" || m.qr.liveAt.Sub(q.Since) < launchGrace {
				m.qr.endedAt = time.Time{}
				return nil
			}
			if m.qr.endedAt.IsZero() {
				m.qr.endedAt = now
				return m.reloadFresh()
			}
			// Список запрошен после того, как сессия пропала, — а не шёл уже до этого.
			if !m.listAt.Before(m.qr.endedAt) {
				return m.queuePause(agent.PauseSessionEnded, q.Name)
			}
			return nil
		}
		// Задача закрыта (или исчезла): дальше — когда сессия больше не работает, по
		// списку сессий, собранному после того, как закрытие замечено.
		if q.ID != "" {
			if m.qr.closedAt.IsZero() {
				m.qr.closedAt = now
				return m.queueLive(true)
			}
			// Список сессий — свежий и без ошибок: не прочитался — не значит, что она не работает.
			if !m.qr.liveAt.After(m.qr.closedAt) || !fresh || (seen && s.Busy) {
				return nil
			}
		}
		if found {
			q.Done = append(q.Done, q.Current)
		}
		q.Current, q.ID, q.Name, q.Since = "", "", "", time.Time{}
		m.qr.closedAt, m.qr.endedAt = time.Time{}, time.Time{}
	}
	next := tree.NextReady(rows)
	if next == nil {
		for _, r := range rows {
			if r.Issue.Status != "closed" {
				return m.queuePause(agent.PauseNoReady, "")
			}
		}
		return m.queueFinish()
	}
	return m.queueLaunch(next)
}

// queueLaunch запускает фоновую сессию для задачи is.
func (m *Model) queueLaunch(is *bd.Issue) tea.Cmd {
	q := m.q
	var acc agent.Account
	found := false
	for _, a := range m.o.Agents.AllAccounts() {
		if a.Dir == q.Account {
			acc, found = a, true
		}
	}
	if !found {
		return m.queuePause(agent.PauseLaunchFailed, agent.FolderName(q.Account))
	}
	id := card.CleanLine(is.ID)
	text := agent.Config{Command: q.Command}.Expand(id, card.CleanLine(strings.TrimPrefix(is.ID, m.prefix)), card.CleanLine(is.Title))
	q.Current, q.Since = is.ID, m.o.Now()
	m.qr.launching = true
	save := m.queueSaved()
	dir, root, ag := m.projectDir(), m.ctx, m.o.Agents
	return tea.Batch(save, func() tea.Msg {
		ctx, cancel := context.WithTimeout(root, agentLaunchTimeout)
		defer cancel()
		l, err := ag.Launch(ctx, acc, dir, id, text)
		return queueLaunchedMsg{issue: id, acc: acc, l: l, err: err}
	})
}

func (m *Model) onQueueLaunched(msg queueLaunchedMsg) tea.Cmd {
	m.qr.launching = false
	if m.q == nil || m.q.Current != msg.issue {
		return nil
	}
	if msg.err != nil {
		m.q.Current, m.q.Since = "", time.Time{}
		return m.queuePause(agent.PauseLaunchFailed, oneLine(msg.err))
	}
	m.q.ID, m.q.Name = msg.l.ID, msg.l.Name
	rec := m.record(agent.Dispatch{Project: m.projectDir(), Issue: msg.issue, Account: msg.acc.Dir,
		ID: msg.l.ID, Name: msg.l.Name, Cwd: m.projectDir(), At: m.o.Now()})
	return tea.Batch(m.queueSaved(), rec,
		m.showToast(m.t.QueueLaunched(card.CleanLine(msg.issue), card.CleanLine(msg.l.Name)), agentToastFor))
}

// queueFinish — всё сделано: очередь удаляется.
func (m *Model) queueFinish() tea.Cmd {
	target, n := m.q.Target, len(m.q.Done)
	_ = m.o.Agents.ClearQueue(m.projectDir())
	m.q, m.qr = nil, queueRun{}
	return m.showToast("✓ "+m.t.QueueDone(card.CleanLine(target), n), agentToastFor)
}

// queueSession — сессия текущей задачи в последнем списке её аккаунта: seen — она
// там есть; fresh — список есть и без ошибок.
func (m Model) queueSession() (s agent.Session, seen, fresh bool) {
	if m.q == nil || m.qr.liveAt.IsZero() || len(m.qr.live.Errors) > 0 {
		return agent.Session{}, false, false
	}
	for _, x := range m.qr.live.Sessions {
		if m.q.ID != "" && x.ID == m.q.ID && x.Account.Dir == m.q.Account {
			return x, true, true
		}
	}
	return agent.Session{}, false, true
}

// queueLive запрашивает список сессий аккаунта очереди (опрос и после закрытия задачи).
func (m *Model) queueLive(force bool) tea.Cmd {
	q := m.q
	if q == nil || m.qr.livePending || q.Current == "" {
		return nil
	}
	if !force && !m.qr.liveAt.IsZero() && m.o.Now().Sub(m.qr.liveAt) < liveFor/2 {
		return nil
	}
	var acc agent.Account
	for _, a := range m.o.Agents.AllAccounts() {
		if a.Dir == q.Account {
			acc = a
		}
	}
	if acc.Dir == "" {
		return nil
	}
	m.qr.livePending = true
	ag, root, now := m.o.Agents, m.ctx, m.o.Now
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(root, agentListTimeout)
		defer cancel()
		l := ag.List(ctx, []agent.Account{acc})
		return queueLiveMsg{l: l, at: now()}
	}
}

func (m *Model) onQueueLive(msg queueLiveMsg) tea.Cmd {
	m.qr.livePending = false
	m.qr.live, m.qr.liveAt = msg.l, msg.at
	return m.queueStep()
}

// queueSync сверяет очередь с файлом: её могли запустить, остановить или перехватить
// в другом bdv того же проекта. Ведущий остаётся ведущим, пока файл за ним; чужая
// идущая очередь, чей bdv вышел, встаёт на паузу «bdv был закрыт».
func (m *Model) queueSync() {
	fq, err := m.o.Agents.Queue(m.projectDir())
	if err != nil {
		return
	}
	if m.queueDriver() {
		switch {
		case fq == nil:
			m.q, m.qr = nil, queueRun{launching: m.qr.launching} // остановили в другом bdv
		case fq.PID != os.Getpid():
			m.q = fq // продолжил другой bdv: он и ведёт
		}
		return
	}
	m.q = fq
	if fq != nil && fq.State == agent.QueueRunning && fq.PID != os.Getpid() && !agent.Alive(fq.PID) {
		fq.State, fq.Reason, fq.Detail = agent.QueuePaused, agent.PauseBdvClosed, ""
		_ = m.o.Agents.SaveQueue(fq)
	}
}

// queuePoll — опрос: сверить с файлом; ведущий спрашивает сессии своей задачи.
func (m *Model) queuePoll() tea.Cmd {
	if m.o.Agents == nil || m.forest == nil {
		return nil
	}
	m.queueSync()
	if m.queueDriver() && m.q.State == agent.QueueRunning {
		return m.queueLive(false)
	}
	return nil
}

// queueTaken — очередь идёт в другом живом bdv: этот её не трогает.
func (m Model) queueTaken() bool {
	return m.q != nil && m.q.State == agent.QueueRunning && !m.queueDriver() && agent.Alive(m.q.PID)
}

// queueReason — почему очередь на паузе, словами.
func (m Model) queueReason() string {
	q := m.q
	switch q.Reason {
	case agent.PauseBdvClosed:
		return m.t.QueuePauseBdvClosed
	case agent.PauseSessionEnded:
		return m.t.QueuePauseSessionEnded(card.CleanLine(q.Detail), card.CleanLine(strings.TrimPrefix(q.Current, m.prefix)))
	case agent.PauseNoReady:
		return m.t.QueuePauseNoReady
	case agent.PauseLaunchFailed:
		return m.t.QueuePauseLaunchFailed(card.CleanLine(q.Detail))
	case agent.PauseTargetGone:
		return m.t.QueuePauseTargetGone
	}
	return m.t.QueuePauseUser
}

// queueName — цель очереди на экране: «# группа» или короткий ID эпика.
func (m Model) queueName(kind, target string) string {
	if kind == "group" {
		return "# " + card.CleanLine(target)
	}
	return card.CleanLine(strings.TrimPrefix(target, m.prefix))
}

// queueProgress — сделано и всего у цели очереди.
func (m Model) queueProgress(kind, target string) (done, total int) {
	rows, _ := m.queueRows(kind, target)
	for _, r := range rows {
		total++
		if r.Issue.Status == "closed" {
			done++
		}
	}
	return done, total
}

// queueBar — пункт верхней строки: «▶ очередь # rel 2/7», «⏸ очередь # rel».
func (m Model) queueBar() string {
	q := m.q
	if q == nil {
		return ""
	}
	done, total := m.queueProgress(q.Kind, q.Target)
	name := m.queueName(q.Kind, q.Target)
	if q.State != agent.QueueRunning {
		return card.StatusStyle("deferred").Render("⏸ " + m.t.QueueWord + " " + name)
	}
	s := accentSt.Render("▶ "+m.t.QueueWord+" "+name) + fmt.Sprintf(" %d/%d", done, total)
	if sess, seen, _ := m.queueSession(); seen && sess.Blocked {
		s += " " + card.StatusStyle("blocked").Render("· "+m.t.QueueWaitsYou)
	}
	if !m.queueDriver() {
		s += faintSt.Render(" · " + m.t.QueueElsewhere)
	}
	return s
}

// --- Окно очереди ---

// openQueue открывает окно очереди цели kind/target.
func (m *Model) openQueue(kind, target string) tea.Cmd {
	if m.o.Agents == nil {
		return m.showToast(warn(m.t.AgentUnavailable), toastFor)
	}
	m.o.Agents.Reload()
	cfg := m.o.Agents.Config()
	in := textinput.New()
	in.Prompt = ""
	in.CharLimit = 300
	in.Cursor.SetMode(cursor.CursorStatic)
	m.qw = queueWin{open: true, kind: kind, target: target, tpl: cfg.QueueTemplate(), newDir: cfg.LastAccount,
		accs: m.o.Agents.Accounts(), input: in}
	if m.q != nil && m.q.Kind == kind && m.q.Target == target {
		m.qw.tpl, m.qw.newDir = m.q.Command, m.q.Account
	}
	return nil
}

// queueMine — у окна своя очередь (а не другой цели).
func (m Model) queueMine() bool {
	return m.q != nil && m.q.Kind == m.qw.kind && m.q.Target == m.qw.target
}

// qwAccount — аккаунт новых сессий окна.
func (m Model) qwAccount() (agent.Account, bool) {
	if len(m.qw.accs) == 0 {
		return agent.Account{}, false
	}
	for _, a := range m.qw.accs {
		if a.Dir == m.qw.newDir {
			return a, true
		}
	}
	return m.qw.accs[0], true
}

// queueKey — клавиши окна очереди.
func (m *Model) queueKey(msg tea.KeyMsg) tea.Cmd {
	if m.qw.editing {
		return m.queueEditKey(msg)
	}
	k := layoutKey(msg.String())
	if m.qw.confirm {
		m.qw.confirm = false
		if k == "y" && m.queueMine() {
			target := m.q.Target
			_ = m.o.Agents.ClearQueue(m.projectDir())
			// Идущий запуск не забывается: пока он не ответил, новая очередь не стартует.
			m.q, m.qr = nil, queueRun{launching: m.qr.launching}
			m.qw = queueWin{}
			return m.showToast(m.t.QueueStopped(card.CleanLine(target)), agentToastFor)
		}
		m.qw.note = ""
		return nil
	}
	switch k {
	case "esc", "q":
		m.qw = queueWin{}
	case "?":
		m.openHelp("queue")
	case "left", "h", "right", "l":
		if m.queueMine() || len(m.qw.accs) < 2 {
			return nil
		}
		d := 1
		if k == "left" || k == "h" {
			d = -1
		}
		i := 0
		for j, a := range m.qw.accs {
			if a.Dir == m.qw.newDir {
				i = j
			}
		}
		n := len(m.qw.accs)
		m.qw.newDir = m.qw.accs[(i+d+n)%n].Dir
	case "e":
		if m.queueMine() {
			m.qw.note = m.t.QueueEditRunning
			return nil
		}
		m.qw.editing, m.qw.note = true, ""
		m.qw.input.SetValue(m.qw.tpl)
		m.qw.input.CursorEnd()
		return m.qw.input.Focus()
	case "enter", " ", "space":
		if m.queueMine() {
			return m.queueToggle()
		}
		if k != "enter" {
			return nil
		}
		return m.queueStart()
	case "x":
		m.queueSync()
		switch {
		case !m.queueMine():
		case m.queueTaken():
			m.qw.note = m.t.QueueElsewhere
		default:
			m.qw.confirm, m.qw.note = true, m.t.QueueStopConfirm
		}
	case "o":
		if m.queueMine() && m.q.ID != "" {
			acc, ok := m.qwAccount()
			if !ok {
				return nil
			}
			c := m.o.Agents.OpenCmd(agent.BackgroundSession(acc, m.q.ID, m.q.Name))
			if c == nil {
				m.qw.note = m.t.AgentNotOpenable
				return nil
			}
			return m.o.Exec(c, func(err error) tea.Msg { return agentOpenedMsg{err: err} })
		}
	}
	return nil
}

// queueEditKey — правка команды очереди: Enter — на этот запуск, Ctrl+S — по умолчанию.
func (m *Model) queueEditKey(msg tea.KeyMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		m.qw.editing = false
		return nil
	case "enter", "ctrl+s":
		v := strings.TrimSpace(m.qw.input.Value())
		if v == "" {
			v = agent.DefaultQueueCommand
		}
		if agent.CheckText(v) != nil {
			m.qw.note = warn(m.t.AgentUnsafe)
			return nil
		}
		m.qw.tpl, m.qw.editing = v, false
		if msg.String() == "ctrl+s" {
			cfg := m.o.Agents.Config()
			cfg.QueueCommand = v
			if err := m.o.Agents.SaveConfig(cfg); err != nil {
				m.qw.note = m.configFailed(err)
				return nil
			}
			m.qw.note = m.t.AgentSaved
		}
		return nil
	}
	var cmd tea.Cmd
	m.qw.input, cmd = m.qw.input.Update(msg)
	return cmd
}

// queueStart — Enter: новая очередь цели окна. Одна на проект: другая идёт — нельзя.
func (m *Model) queueStart() tea.Cmd {
	m.queueSync() // очередь могли запустить в другом bdv
	if m.qr.launching {
		m.qw.note = faintSt.Render(m.t.AgentLaunching)
		return nil
	}
	if m.q != nil {
		m.qw.note = warn(m.t.QueueOther(m.queueName(m.q.Kind, m.q.Target)))
		return nil
	}
	rows, ok := m.queueRows(m.qw.kind, m.qw.target)
	if !ok || tree.NextReady(rows) == nil {
		m.qw.note = warn(m.t.QueueNothing)
		return nil
	}
	if agent.CheckText(m.qw.tpl) != nil {
		m.qw.note = warn(m.t.AgentUnsafe)
		return nil
	}
	acc, ok := m.qwAccount()
	if !ok {
		m.qw.note = warn(m.t.AgentUnavailable)
		return nil
	}
	m.q = &agent.Queue{Project: m.projectDir(), Kind: m.qw.kind, Target: m.qw.target, Command: m.qw.tpl,
		Account: acc.Dir, State: agent.QueueRunning, Started: m.o.Now(), PID: os.Getpid()}
	m.qr = queueRun{}
	if cfg := m.o.Agents.Config(); cfg.LastAccount != acc.Dir {
		cfg.LastAccount = acc.Dir
		_ = m.o.Agents.SaveConfig(cfg)
	}
	m.qw = queueWin{}
	return m.queueStep()
}

// queueToggle — Space: пауза или продолжение. Продолжает этот bdv (он и ведёт дальше).
func (m *Model) queueToggle() tea.Cmd {
	m.queueSync()
	if !m.queueMine() {
		// Остановили в другом bdv.
		m.qw.note = ""
		return nil
	}
	q := m.q
	if q.State == agent.QueueRunning {
		if !m.queueDriver() {
			m.qw.note = m.t.QueueElsewhere
			return nil
		}
		q.State, q.Reason, q.Detail = agent.QueuePaused, agent.PauseUser, ""
		return m.queueSaved()
	}
	if q.Current != "" && (q.ID == "" || q.Reason == agent.PauseSessionEnded || q.Reason == agent.PauseLaunchFailed) {
		// Сессии задачи нет (закончила, не запустилась, ответ запуска потерян): задача
		// снова в очереди — открытая и готовая получит новую сессию.
		q.Current, q.ID, q.Name, q.Since = "", "", "", time.Time{}
	}
	q.State, q.Reason, q.Detail, q.PID = agent.QueueRunning, "", "", os.Getpid()
	m.qr = queueRun{launching: m.qr.launching}
	return tea.Batch(m.queueSaved(), m.queueStep(), m.queueLive(true))
}

// queueWidth — ширина окна очереди.
func (m Model) queueWidth() int { return max(52, min(90, m.width-6)) }

// queueLines — окно очереди в рамке.
func (m Model) queueLines() []string {
	w := m.queueWidth()
	iw := w - 2
	tw := iw - len(indent) - padR
	rows, ok := m.queueRows(m.qw.kind, m.qw.target)
	done, total := m.queueProgress(m.qw.kind, m.qw.target)
	head := m.queueName(m.qw.kind, m.qw.target)
	if m.qw.kind == "epic" {
		if is, ok := m.forest.Issue(m.qw.target); ok {
			head += "  " + card.CleanLine(is.Title)
		}
	}
	body := []string{indent + fit(boldSt.Render(head), tw), indent + fit(card.ProgressBar(done, total), tw), sep(m.t.QueueOrderSection)}
	// Порядок выполнения: сколько влезает, остальное — «… ещё N».
	room := max(3, m.height-20)
	cur := ""
	if m.queueMine() {
		cur = m.q.Current
	}
	if !ok || len(rows) == 0 {
		body = append(body, indent+faintSt.Render(m.t.QueueNothing))
	}
	for i, r := range rows {
		if i == room && len(rows) > room+1 {
			body = append(body, indent+faintSt.Render(m.t.QueueMore(len(rows)-room)))
			break
		}
		body = append(body, indent+fit(m.queueTicket(r, r.Issue.ID == cur), tw))
	}
	body = append(body, sep(m.t.QueueRunSection))
	label := func(s string) string { return faintSt.Render(pad(s, 9)) + " " }
	cmdV := card.CleanLine(m.qw.tpl)
	if m.qw.editing {
		in := m.qw.input
		in.Width = max(1, tw-10)
		cmdV = in.View()
	}
	hint := ""
	if !m.qw.editing && !m.queueMine() {
		hint = m.t.AgentEditHint
	}
	body = append(body, indent+withHint(label(m.t.QueueCommandLabel)+cmdV, hint, tw))
	if m.queueMine() {
		q := m.q
		state := accentSt.Render("▶ " + m.t.QueueRunningWord)
		if q.State != agent.QueueRunning {
			state = card.StatusStyle("deferred").Render("⏸ " + m.queueReason())
		}
		body = append(body, indent+fit(label(m.t.QueueStateLabel)+state, tw))
		if q.Current != "" {
			now := card.CleanLine(strings.TrimPrefix(q.Current, m.prefix))
			if q.Name != "" {
				now = m.t.QueueNow(now, card.CleanLine(q.Name))
			}
			if s, seen, _ := m.queueSession(); seen && s.Blocked {
				now += " · " + card.StatusStyle("blocked").Render(m.t.QueueWaitsYou)
			}
			body = append(body, indent+fit(label(m.t.QueueCurrentLabel)+now, tw))
		}
	} else if acc, ok := m.qwAccount(); ok {
		v := boldSt.Render(m.accName(acc))
		if len(m.qw.accs) > 1 {
			v = accentSt.Render("← ") + v + accentSt.Render(" →")
		}
		body = append(body, indent+fit(label(m.t.QueueAccountLabel)+v, tw))
	}
	// Пояснение — в две строки, если не влезает в одну; сообщение — одной.
	var notes []string
	for _, l := range strings.Split(ansi.Wordwrap(m.t.QueueExplain, tw, ""), "\n") {
		notes = append(notes, indent+fit(faintSt.Render(l), tw))
	}
	if m.qw.note != "" {
		notes = []string{indent + fit(m.qw.note, tw)}
	}
	keys := m.t.QueueKeysStart
	switch {
	case m.qw.editing:
		keys = m.t.AgentEditKeys
	case m.queueMine() && m.q.State == agent.QueueRunning:
		keys = m.t.QueueKeysRunning
	case m.queueMine():
		keys = m.t.QueueKeysPaused
	}
	body = append(append(body, sep("")), notes...)
	body = append(body, "", indent+keyLine(keys, tw))
	return frame(m.t.QueueTitle, body, w, true)
}

// withHint — строка s и приглушённая подсказка hint у правого края ширины w.
func withHint(s, hint string, w int) string {
	if hint == "" || ansi.StringWidth(s)+2+ansi.StringWidth(hint) > w {
		return fit(s, w)
	}
	return s + strings.Repeat(" ", w-ansi.StringWidth(s)-ansi.StringWidth(hint)) + faintSt.Render(hint)
}

// queueTicket — строка задачи в окне очереди: линии дерева, значок, P, короткий ID,
// заголовок; готовая — «▶», текущая — «◀ сейчас».
func (m Model) queueTicket(r tree.TicketRow, current bool) string {
	is := r.Issue
	s := faintSt.Render(r.Prefix) + card.StatusStyle(is.Status).Render(card.StatusIcon(is.Status)) + " " +
		card.PrioStyle(is.Priority).Render(fmt.Sprintf("P%d", is.Priority)) + " " +
		faintSt.Render(card.CleanLine(strings.TrimPrefix(is.ID, m.prefix))) + "  " + card.CleanLine(is.Title)
	switch {
	case current:
		s += "  " + accentSt.Bold(true).Render("◀ "+m.t.QueueNowWord)
	case len(r.Waits) > 0:
		s += "  " + card.StatusStyle("blocked").Render(blockedMark)
	case r.Ready:
		s += "  " + accentSt.Render("▶")
	}
	return s
}

// queueView — окно очереди поверх главного экрана.
func (m Model) queueView() string {
	lines := strings.Split(m.mainView(), "\n")
	box := m.queueLines()
	bw := ansi.StringWidth(box[0])
	x0, y0 := max(0, (m.width-bw)/2), max(0, (m.height-len(box))/2)
	for i, bl := range box {
		y := y0 + i
		if y >= len(lines) {
			break
		}
		l := lines[y]
		lines[y] = pad(ansi.Cut(l, 0, x0), x0) + bl + ansi.Cut(l, x0+bw, m.width)
	}
	return strings.Join(lines, "\n")
}
