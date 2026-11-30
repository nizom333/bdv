package app

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/nizom333/bdv/internal/agent"
	"github.com/nizom333/bdv/internal/bd"
	"github.com/nizom333/bdv/internal/card"
	"github.com/nizom333/bdv/internal/i18n"
)

// --- Окно «Сначала — обязательные задачи» (a и A на задаче, которая ждёт других) ---
//
// Задачу, у которой есть незакрытые блокеры (tree.Forest.Waiting), bdv агенту не
// отдаёт. Окно показывает, с чего начать (tree.Forest.StartFirst): блокеры по цепочке
// до задач, которые уже ничего не ждут, по приоритету. Enter на готовой (▶) запускает
// её так же, как просили эту: a — окно агента, A — сразу новая сессия. На задаче в
// работе Enter и o открывают её сессию, если bdv её туда отправлял и сессия жива (пока
// список сессий в пути — «ищу сессии»); иначе Enter ведёт к задаче в списке, как и на
// прочих (другой статус). Задача в ждущем эпике ждёт вместе с ним (Forest.Waiting). В
// обход окно не запускает: лишнюю связь снимают в bd (bd dep remove).

// launchMode — как отдать задачу агенту: окном сессий (a) или сразу новой сессией (A).
type launchMode int

const (
	launchWindow launchMode = iota // a: окно агента
	launchQuick                    // A: сразу новая сессия в последнем аккаунте
)

// blockedWin — окно «Сначала».
type blockedWin struct {
	open   bool
	issue  string     // задача, которую хотели отдать агенту
	mode   launchMode // как запустить готовую задачу из окна — как просили первую
	items  []string   // с чего начать (StartFirst)
	cursor int
	note   string // отказ o, «ищу сессии»
}

// taskKind — что можно сделать с задачей окна: запустить (готова), открыть сессию (в
// работе), перейти к ней (прочее) или ничего (её нет в списке).
type taskKind int

const (
	kindMissing taskKind = iota
	kindReady
	kindInWork
	kindOther
)

// keys — строка клавиш окна, когда курсор на задаче этого вида.
func (k taskKind) keys(t *i18n.Catalog) string {
	switch k {
	case kindReady:
		return t.BlockedKeysStart
	case kindInWork:
		return t.BlockedKeysOpen
	}
	return t.BlockedKeysGo
}

// blockedKind — вид задачи id для окна и сама задача (nil — её нет в списке).
func (m Model) blockedKind(id string) (taskKind, *bd.Issue) {
	is, ok := m.forest.Issue(id)
	switch {
	case !ok:
		return kindMissing, nil
	case m.forest.Ready(id):
		return kindReady, is
	case is.Status == "in_progress":
		return kindInWork, is
	}
	return kindOther, is
}

// openBlocked открывает окно для ждущей задачи iss; курсор — на первой готовой. Для
// задач в работе запрашиваются списки сессий: по ним o откроет сессию.
func (m *Model) openBlocked(iss *bd.Issue, mode launchMode) tea.Cmd {
	items := m.forest.StartFirst(iss.ID)
	m.blocked = blockedWin{open: true, issue: iss.ID, mode: mode, items: items}
	var cmds []tea.Cmd
	cur := -1
	for i, id := range items {
		switch k, _ := m.blockedKind(id); k {
		case kindReady:
			if cur < 0 {
				cur = i
			}
		case kindInWork:
			cmds = append(cmds, m.ensureSessionLive(id))
		}
	}
	m.blocked.cursor = max(cur, 0)
	return tea.Batch(cmds...)
}

// blockedKey — клавиши окна: ↑↓ (j k) выбор, Enter, o, Esc. Прочие ничего не делают.
func (m *Model) blockedKey(msg tea.KeyMsg) tea.Cmd {
	win := &m.blocked
	win.note = ""
	switch layoutKey(msg.String()) {
	case "j", "down":
		win.cursor = min(win.cursor+1, max(0, len(win.items)-1))
	case "k", "up":
		win.cursor = max(win.cursor-1, 0)
	case "enter":
		return m.blockedEnter()
	case "o":
		id, ok := m.blockedCur()
		if !ok {
			return nil
		}
		if k, _ := m.blockedKind(id); k != kindInWork {
			win.note = m.t.BlockedNoSession // сессия бывает только у задачи в работе
			return nil
		}
		cmd, _ := m.blockedOpenSession(id)
		return cmd
	case "esc":
		m.blocked = blockedWin{}
	}
	return nil
}

// blockedCur — задача под курсором; ok=false — список пуст.
func (m Model) blockedCur() (string, bool) {
	if m.blocked.cursor >= len(m.blocked.items) {
		return "", false
	}
	return m.blocked.items[m.blocked.cursor], true
}

// blockedEnter — Enter: готовую задачу запустить, у задачи в работе открыть сессию,
// иначе перейти к задаче в списке. Задачи нет в списке — переходить некуда.
func (m *Model) blockedEnter() tea.Cmd {
	id, ok := m.blockedCur()
	if !ok {
		return nil
	}
	kind, _ := m.blockedKind(id)
	switch kind {
	case kindMissing:
		m.blocked.note = m.t.NotFound(card.CleanLine(id))
		return nil
	case kindInWork:
		// Сессия открылась — всё; список ещё в пути — подождать его («ищу сессии»);
		// сессии нет или её не открыть — к задаче.
		cmd, st := m.blockedOpenSession(id)
		if cmd != nil || st == sessPending {
			return cmd
		}
		m.blocked.note = ""
	}
	mode := m.blocked.mode
	m.blocked = blockedWin{}
	cmd := m.goToTask(id)
	if kind != kindReady || m.selected != id {
		return cmd
	}
	if mode == launchQuick {
		return tea.Batch(cmd, m.quickLaunch())
	}
	return tea.Batch(cmd, m.openAgent())
}

// blockedOpenSession открывает сессию задачи id, куда её отправлял bdv, и закрывает окно
// «Сначала». cmd == nil — открыть нечего, и в окне сказано почему: список сессий ещё
// не пришёл (sessPending) или живой сессии нет (её и не открыть).
func (m *Model) blockedOpenSession(id string) (tea.Cmd, sessState) {
	s, state := m.liveSession(id)
	switch state {
	case sessLive:
		if cmd := m.agentOpen(s, false); cmd != nil {
			m.blocked = blockedWin{}
			return cmd, state
		}
	case sessPending:
		m.blocked.note = m.t.AgentLoading
		return nil, state
	}
	m.blocked.note = m.t.BlockedNoSession
	return nil, state
}

// sessState — что известно о сессии задачи (liveSession).
type sessState int

const (
	sessNone    sessState = iota // bdv задачу не отправлял или сессии в списке нет
	sessPending                  // список сессий аккаунта ещё в пути
	sessLive                     // сессия жива
)

// liveSession — сессия, куда bdv последней отправил задачу id, по последнему списку
// сессий её аккаунта (ensureSessionLive).
func (m Model) liveSession(id string) (agent.Session, sessState) {
	d, ok := m.project().TaskDispatch(id)
	if !ok {
		return agent.Session{}, sessNone
	}
	ll := m.live[d.Account]
	if ll.pending {
		return agent.Session{}, sessPending
	}
	for _, s := range ll.l.Sessions {
		if d.Matches(s) {
			return s, sessLive
		}
	}
	return agent.Session{}, sessNone
}

// blockedLines — рамка окна: какая задача ждёт, с чего начать, сообщение, клавиши.
func (m Model) blockedLines() []string {
	width := min(m.width, 72)
	tw := max(1, width-4)
	indent := "  "
	short := func(id string) string { return card.CleanLine(strings.TrimPrefix(id, m.prefix)) }
	title := ""
	if is, ok := m.forest.Issue(m.blocked.issue); ok {
		title = card.CleanLine(is.Title)
	}
	body := []string{""}
	for _, l := range strings.Split(ansi.Wrap(m.t.BlockedWaits(short(m.blocked.issue), title), tw, ""), "\n") {
		body = append(body, indent+l)
	}
	body = append(body, "")
	keys := m.t.BlockedKeysClose
	if len(m.blocked.items) == 0 {
		for _, l := range strings.Split(ansi.Wrap(m.t.BlockedCycle, tw, ""), "\n") {
			body = append(body, indent+warnSt.Render(l))
		}
	} else {
		body = append(body, indent+faintSt.Render(m.t.BlockedStart))
		for i, id := range m.blocked.items {
			line := m.blockedLine(id, short(id))
			if i == m.blocked.cursor {
				line = selOn.Render(fit(ansi.Strip(line), tw))
			}
			body = append(body, indent+fit(line, tw))
		}
		id, _ := m.blockedCur()
		k, _ := m.blockedKind(id)
		keys = k.keys(m.t)
	}
	body = append(body, "")
	if m.blocked.note != "" {
		body = append(body, indent+warnSt.Render(fit(m.blocked.note, tw)))
	}
	body = append(body, indent+keyLine(keys, tw))
	return frame(m.t.BlockedTitle, body, width, true)
}

// blockedLine — строка задачи id: ▶ у готовой, иначе значок статуса; приоритет, id,
// заголовок; у задачи в работе — пометка. Задачи нет в списке — id и пометка.
func (m Model) blockedLine(id, short string) string {
	kind, is := m.blockedKind(id)
	if kind == kindMissing {
		return faintSt.Render("? "+short) + "  " + faintSt.Render(m.t.BlockedMissing)
	}
	mark := card.StatusStyle(is.Status).Render(card.StatusIcon(is.Status))
	if kind == kindReady {
		mark = accentSt.Render("▶")
	}
	s := mark + " " + card.PrioStyle(is.Priority).Render(fmt.Sprintf("P%d", is.Priority)) + " " +
		faintSt.Render(short) + "  " + card.CleanLine(is.Title)
	if kind == kindInWork {
		s += " · " + card.StatusStyle(is.Status).Render(m.t.BlockedInWork)
	}
	return s
}

// blockedView — окно поверх главного экрана.
func (m Model) blockedView() string {
	box := m.blockedLines()
	x0, y0 := m.boxOrigin(box)
	return m.overMain(x0, y0, box)
}
