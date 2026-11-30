package app

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/nizom333/bdv/internal/agent"
	"github.com/nizom333/bdv/internal/bd"
	"github.com/nizom333/bdv/internal/card"
)

// --- Окно «Сначала — обязательные задачи» (a и A на задаче, которая ждёт других) ---
//
// Задачу, у которой есть незакрытые блокеры (tree.Forest.Waiting), bdv агенту не
// отдаёт. Окно показывает, с чего начать (tree.Forest.StartFirst): блокеры по цепочке
// до задач, которые уже ничего не ждут, по приоритету. Enter на готовой (▶) запускает
// её так же, как просили эту: a — окно агента, A — сразу новая сессия. На задаче в
// работе Enter и o открывают её сессию, если bdv её туда отправлял и сессия жива; иначе
// Enter ведёт к задаче в списке, как и на прочих (другой статус). В обход окно не
// запускает: лишнюю связь снимают в bd (bd dep remove).

// blockedWin — окно «Сначала».
type blockedWin struct {
	open   bool
	issue  string   // задача, которую хотели отдать агенту
	quick  bool     // открыто клавишей A: готовую задачу — сразу в новую сессию
	items  []string // с чего начать (StartFirst)
	cursor int
	note   string // отказ o
}

// openBlocked открывает окно для ждущей задачи iss; курсор — на первой готовой. Для
// задач в работе запрашиваются списки сессий: по ним o откроет сессию.
func (m *Model) openBlocked(iss *bd.Issue, quick bool) tea.Cmd {
	items := m.forest.StartFirst(iss.ID)
	m.bw = blockedWin{open: true, issue: iss.ID, quick: quick, items: items}
	for i, id := range items {
		if m.forest.Ready(id) {
			m.bw.cursor = i
			break
		}
	}
	var cmds []tea.Cmd
	for _, id := range items {
		if is, ok := m.forest.Issue(id); ok && is.Status == "in_progress" {
			cmds = append(cmds, m.ensureSessionLive(id))
		}
	}
	return tea.Batch(cmds...)
}

// blockedKey — клавиши окна: ↑↓ (j k) выбор, Enter, o, Esc. Прочие ничего не делают.
func (m *Model) blockedKey(msg tea.KeyMsg) tea.Cmd {
	w := &m.bw
	w.note = ""
	switch layoutKey(msg.String()) {
	case "j", "down":
		w.cursor = min(w.cursor+1, max(0, len(w.items)-1))
	case "k", "up":
		w.cursor = max(w.cursor-1, 0)
	case "enter":
		return m.blockedEnter()
	case "o":
		return m.blockedOpen()
	case "esc":
		m.bw = blockedWin{}
	}
	return nil
}

// blockedCur — задача под курсором; ok=false — список пуст.
func (m Model) blockedCur() (string, bool) {
	if m.bw.cursor >= len(m.bw.items) {
		return "", false
	}
	return m.bw.items[m.bw.cursor], true
}

// blockedEnter — Enter: готовую задачу запустить, у задачи в работе открыть сессию,
// иначе перейти к задаче в списке. Задачи нет в списке — переходить некуда.
func (m *Model) blockedEnter() tea.Cmd {
	id, ok := m.blockedCur()
	if !ok {
		return nil
	}
	is, ok := m.forest.Issue(id)
	if !ok {
		m.bw.note = m.t.NotFound(card.CleanLine(id))
		return nil
	}
	quick := m.bw.quick
	if is.Status == "in_progress" {
		if s, ok := m.liveSession(id); ok {
			if cmd := m.agentOpen(s, false); cmd != nil {
				m.bw = blockedWin{}
				return cmd
			}
		}
	}
	m.bw = blockedWin{}
	cmd := m.goToTask(id)
	if !m.forest.Ready(id) || m.selected != id {
		return cmd
	}
	if quick {
		return tea.Batch(cmd, m.quickLaunch())
	}
	return tea.Batch(cmd, m.openAgent())
}

// blockedOpen — o: открыть сессию задачи в работе под курсором.
func (m *Model) blockedOpen() tea.Cmd {
	id, ok := m.blockedCur()
	if !ok {
		return nil
	}
	if s, ok := m.liveSession(id); ok {
		if cmd := m.agentOpen(s, false); cmd != nil {
			m.bw = blockedWin{}
			return cmd
		}
	}
	m.bw.note = m.t.BlockedNoSession
	return nil
}

// liveSession — живая сессия, куда bdv последней отправил задачу id, по последнему
// списку сессий её аккаунта (ensureSessionLive); ok=false — не отправлял, список ещё не
// пришёл или сессии в нём нет.
func (m Model) liveSession(id string) (agent.Session, bool) {
	d, ok := m.project().TaskDispatch(id)
	if !ok {
		return agent.Session{}, false
	}
	for _, s := range m.live[d.Account].l.Sessions {
		if d.Matches(s) {
			return s, true
		}
	}
	return agent.Session{}, false
}

// blockedLines — рамка окна: какая задача ждёт, с чего начать, сообщение, клавиши.
func (m Model) blockedLines() []string {
	w := min(m.width, 72)
	tw := max(1, w-4)
	indent := "  "
	short := func(id string) string { return card.CleanLine(strings.TrimPrefix(id, m.prefix)) }
	title := ""
	if is, ok := m.forest.Issue(m.bw.issue); ok {
		title = card.CleanLine(is.Title)
	}
	body := []string{""}
	for _, l := range strings.Split(ansi.Wrap(m.t.BlockedWaits(short(m.bw.issue), title), tw, ""), "\n") {
		body = append(body, indent+l)
	}
	body = append(body, "")
	keys := m.t.BlockedKeysClose
	if len(m.bw.items) == 0 {
		for _, l := range strings.Split(ansi.Wrap(m.t.BlockedCycle, tw, ""), "\n") {
			body = append(body, indent+warnSt.Render(l))
		}
	} else {
		body = append(body, indent+faintSt.Render(m.t.BlockedStart))
		for i, id := range m.bw.items {
			line := m.blockedLine(id, short(id))
			if i == m.bw.cursor {
				line = selOn.Render(fit(ansi.Strip(line), tw))
			}
			body = append(body, indent+fit(line, tw))
		}
		id, _ := m.blockedCur()
		is, ok := m.forest.Issue(id)
		switch {
		case ok && m.forest.Ready(id):
			keys = m.t.BlockedKeysStart
		case ok && is.Status == "in_progress":
			keys = m.t.BlockedKeysOpen
		default:
			keys = m.t.BlockedKeysGo
		}
	}
	body = append(body, "")
	if m.bw.note != "" {
		body = append(body, indent+warnSt.Render(fit(m.bw.note, tw)))
	}
	body = append(body, indent+keyLine(keys, tw))
	return frame(m.t.BlockedTitle, body, w, true)
}

// blockedLine — строка задачи id: ▶ у готовой, иначе значок статуса; приоритет, id,
// заголовок; у задачи в работе — пометка. Задачи нет в списке — id и пометка.
func (m Model) blockedLine(id, short string) string {
	is, ok := m.forest.Issue(id)
	if !ok {
		return faintSt.Render("? "+short) + "  " + faintSt.Render(m.t.BlockedMissing)
	}
	mark := card.StatusStyle(is.Status).Render(card.StatusIcon(is.Status))
	if m.forest.Ready(id) {
		mark = accentSt.Render("▶")
	}
	s := mark + " " + card.PrioStyle(is.Priority).Render(fmt.Sprintf("P%d", is.Priority)) + " " +
		faintSt.Render(short) + "  " + card.CleanLine(is.Title)
	if is.Status == "in_progress" {
		s += " · " + card.StatusStyle("in_progress").Render(m.t.BlockedInWork)
	}
	return s
}

// blockedView — окно поверх главного экрана.
func (m Model) blockedView() string {
	box := m.blockedLines()
	x0, y0 := m.boxOrigin(box)
	return m.overMain(x0, y0, box)
}
