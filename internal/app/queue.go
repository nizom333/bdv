package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/nizom333/bdv/internal/agent"
	"github.com/nizom333/bdv/internal/bd"
	"github.com/nizom333/bdv/internal/card"
	"github.com/nizom333/bdv/internal/queue"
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

// Движок очереди (queue.Engine) решает, что делать; здесь его решения становятся
// командами: запуск сессии, запрос списка сессий, перечитать задачи, запись файла
// очереди и тосты.

// loadQueue — очередь проекта при первой загрузке: шла в bdv, которого больше нет, —
// на паузе «bdv был закрыт» (сама по себе она не продолжится).
func (m *Model) loadQueue() {
	if m.o.Agents != nil {
		m.queueSync()
	}
}

// queueSync сверяет очередь с файлом проекта: её могли запустить, остановить или
// перехватить в другом bdv того же проекта.
func (m *Model) queueSync() {
	fq, err := m.o.Agents.Queue(m.projectDir())
	if err != nil {
		return
	}
	if m.qe.Sync(fq) {
		_ = m.o.Agents.SaveQueue(fq)
	}
}

// queueSaved записывает очередь; ошибка — в тост (очередь продолжает в памяти).
func (m *Model) queueSaved() tea.Cmd {
	if err := m.o.Agents.SaveQueue(m.qe.Queue()); err != nil {
		return m.showToast(warn(m.t.AgentConfigFailed(oneLine(err))), agentToastFor)
	}
	return nil
}

// queueStep — шаг очереди: после каждого списка задач и списка сессий.
func (m *Model) queueStep() tea.Cmd {
	if m.qe.Queue() == nil {
		return nil
	}
	d := m.qe.Step(queue.View{Forest: m.forest, ListAt: m.listAt, Accounts: m.o.Agents.AllAccounts(), Now: m.o.Now()})
	switch d.Kind {
	case queue.Launch:
		return m.queueLaunch(d.Issue, d.Account)
	case queue.Paused:
		return m.queuePaused()
	case queue.Finished:
		_ = m.o.Agents.ClearQueue(m.projectDir())
		return m.showToast("✓ "+m.t.QueueDone(card.CleanLine(d.Queue.Target), len(d.Queue.Done)), agentToastFor)
	case queue.ReloadTasks:
		return m.reloadFresh()
	case queue.ListSessions:
		return m.queueList(d.Account)
	}
	return nil
}

// queuePaused — очередь встала на паузу: записать и сказать почему.
func (m *Model) queuePaused() tea.Cmd {
	return tea.Batch(m.queueSaved(), m.showToast(warn(m.queueReason()), agentToastFor))
}

// queueLaunch запускает фоновую сессию для задачи is в аккаунте acc (движок уже
// отметил её текущей).
func (m *Model) queueLaunch(is *bd.Issue, acc agent.Account) tea.Cmd {
	id := card.CleanLine(is.ID)
	text := agent.Config{Command: m.qe.Queue().Command}.Expand(id, card.CleanLine(strings.TrimPrefix(is.ID, m.prefix)), card.CleanLine(is.Title))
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
	if msg.err != nil {
		if m.qe.LaunchFailed(msg.issue, oneLine(msg.err)) {
			return m.queuePaused()
		}
		return nil
	}
	if !m.qe.LaunchOK(msg.issue, msg.l) {
		return nil
	}
	rec := m.record(agent.Dispatch{Project: m.projectDir(), Issue: msg.issue, Account: msg.acc.Dir,
		ID: msg.l.ID, Name: msg.l.Name, Cwd: m.projectDir(), At: m.o.Now()})
	return tea.Batch(m.queueSaved(), rec,
		m.showToast(m.t.QueueLaunched(card.CleanLine(msg.issue), card.CleanLine(msg.l.Name)), agentToastFor))
}

// queueLive — запрос списка сессий аккаунта очереди, если он нужен (опрос; force — сейчас).
func (m *Model) queueLive(force bool) tea.Cmd {
	acc, ok := m.qe.WantSessions(m.o.Now(), m.o.Agents.AllAccounts(), force)
	if !ok {
		return nil
	}
	return m.queueList(acc)
}

// queueList спрашивает сессии аккаунта acc для движка очереди.
func (m *Model) queueList(acc agent.Account) tea.Cmd {
	ag, root, now := m.o.Agents, m.ctx, m.o.Now
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(root, agentListTimeout)
		defer cancel()
		l := ag.List(ctx, []agent.Account{acc})
		return queueLiveMsg{l: l, at: now()}
	}
}

func (m *Model) onQueueLive(msg queueLiveMsg) tea.Cmd {
	m.qe.Sessions(msg.l, msg.at)
	return m.queueStep()
}

// queuePoll — опрос: сверить с файлом; ведущий спрашивает сессии своей задачи.
func (m *Model) queuePoll() tea.Cmd {
	if m.o.Agents == nil || m.forest == nil {
		return nil
	}
	m.queueSync()
	return m.queueLive(false)
}

// queueReason — почему очередь на паузе, словами.
func (m Model) queueReason() string {
	q := m.qe.Queue()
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

// queueBar — пункт верхней строки: «▶ очередь # rel 2/7», «⏸ очередь # rel».
func (m Model) queueBar() string {
	q := m.qe.Queue()
	if q == nil {
		return ""
	}
	done, total := queue.Progress(m.forest, q.Kind, q.Target)
	name := m.queueName(q.Kind, q.Target)
	if q.State != agent.QueueRunning {
		return card.StatusStyle("deferred").Render("⏸ " + m.t.QueueWord + " " + name)
	}
	s := accentSt.Render("▶ "+m.t.QueueWord+" "+name) + fmt.Sprintf(" %d/%d", done, total)
	if sess, seen, _ := m.qe.Session(); seen && sess.Blocked {
		s += " " + card.StatusStyle("blocked").Render("· "+m.t.QueueWaitsYou)
	}
	if !m.qe.Driver() {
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
	if q := m.qe.Queue(); q != nil && q.Kind == kind && q.Target == target {
		m.qw.tpl, m.qw.newDir = q.Command, q.Account
	}
	return nil
}

// queueMine — у окна своя очередь (а не другой цели).
func (m Model) queueMine() bool {
	q := m.qe.Queue()
	return q != nil && q.Kind == m.qw.kind && q.Target == m.qw.target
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
			target := m.qe.Queue().Target
			_ = m.o.Agents.ClearQueue(m.projectDir())
			m.qe.Stop()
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
		case m.qe.Taken():
			m.qw.note = m.t.QueueElsewhere
		default:
			m.qw.confirm, m.qw.note = true, m.t.QueueStopConfirm
		}
	case "o":
		if q := m.qe.Queue(); m.queueMine() && q.ID != "" {
			acc, ok := m.qwAccount()
			if !ok {
				return nil
			}
			c := m.o.Agents.OpenCmd(agent.BackgroundSession(acc, q.ID, q.Name))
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
	switch err := m.qe.CanStart(m.forest, m.qw.kind, m.qw.target); {
	case errors.Is(err, queue.ErrLaunching):
		m.qw.note = faintSt.Render(m.t.AgentLaunching)
		return nil
	case errors.Is(err, queue.ErrBusy):
		q := m.qe.Queue()
		m.qw.note = warn(m.t.QueueOther(m.queueName(q.Kind, q.Target)))
		return nil
	case err != nil:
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
	m.qe.Start(agent.Queue{Project: m.projectDir(), Kind: m.qw.kind, Target: m.qw.target, Command: m.qw.tpl,
		Account: acc.Dir, Started: m.o.Now()})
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
	switch m.qe.Toggle() {
	case queue.Elsewhere:
		m.qw.note = m.t.QueueElsewhere
		return nil
	case queue.PausedByUser:
		return m.queueSaved()
	}
	return tea.Batch(m.queueSaved(), m.queueStep(), m.queueLive(true))
}

// queueWidth — ширина окна очереди.
func (m Model) queueWidth() int { return max(52, min(90, m.width-6)) }

// queueLines — окно очереди в рамке.
func (m Model) queueLines() []string {
	w := m.queueWidth()
	iw := w - 2
	tw := iw - len(indent) - padR
	rows, ok := queue.Rows(m.forest, m.qw.kind, m.qw.target)
	done, total := queue.Progress(m.forest, m.qw.kind, m.qw.target)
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
		cur = m.qe.Queue().Current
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
		q := m.qe.Queue()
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
			if s, seen, _ := m.qe.Session(); seen && s.Blocked {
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
	case m.queueMine() && m.qe.Queue().State == agent.QueueRunning:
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
