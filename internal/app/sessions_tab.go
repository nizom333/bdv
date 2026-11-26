package app

import (
	"cmp"
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/nizom333/bdv/internal/agent"
	"github.com/nizom333/bdv/internal/bd"
	"github.com/nizom333/bdv/internal/card"
)

// --- Вкладка «Сессии» ---
//
// Сессии Claude Code этого проекта: живые (claude agents, с деревом дочерних Desktop) и
// закрытые — только те, куда bdv отправлял задачи (записи отправок, сессии уже нет).
// Строка: значок состояния, имя, последняя задача bdv в ней, где работает. Карточка:
// состояние, аккаунт, папка, id, время запуска, задачи bdv в ней и команда, чтобы
// открыть сессию в отдельном окне. o — открыть здесь (или скопировать команду), c —
// скопировать команду, x — остановить (закрытую — забыть) после y.

// sessionKey — префикс ключей строк вкладки: не ID задачи.
const sessionKey = "session:"

// sessItem — строка вкладки «Сессии».
type sessItem struct {
	s      agent.Session
	closed bool           // сессии уже нет: запись bdv
	d      agent.Dispatch // у закрытой — её последняя запись
	depth  int
	last   bool
}

type (
	sessionsMsg struct {
		l agent.Listing
	}
	sessStoppedMsg struct {
		name string
		err  error
	}
)

// loadSessions — чтение вкладки: claude agents видимых аккаунтов.
func (m *Model) loadSessions() tea.Cmd {
	if m.o.Agents == nil {
		return func() tea.Msg { return sessionsMsg{} }
	}
	m.o.Agents.Reload()
	ag, accs, root := m.o.Agents, m.o.Agents.Accounts(), m.ctx
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(root, agentListTimeout)
		defer cancel()
		return sessionsMsg{l: ag.List(ctx, accs)}
	}
}

// onSessions раскладывает список: живые сессии проекта деревом, затем закрытые из
// записей bdv (новые выше).
func (m *Model) onSessions(msg sessionsMsg) tea.Cmd {
	if m.o.Agents == nil {
		return m.applyLazy(tabSessions, nil, errors.New(m.t.AgentUnavailable))
	}
	root, real := m.projectDir(), ""
	if r, err := filepath.EvalSymlinks(root); err == nil {
		real = r
	}
	var mine []agent.Session
	for _, s := range msg.l.Sessions {
		if inProject(s.Cwd, root) || (real != "" && inProject(s.Cwd, real)) {
			mine = append(mine, s)
		}
	}
	m.sess = map[string]sessItem{}
	var items []entry
	add := func(it sessItem, key string) {
		m.sess[key] = it
		items = append(items, entry{key: key, name: card.CleanLine(it.s.Name)})
	}
	for _, r := range sessionTree(mine) {
		add(sessItem{s: r.s, depth: r.depth, last: r.last}, sessionKey+r.key())
	}
	for _, it := range m.closedSessions(msg.l) {
		add(it, sessionKey+"closed:"+it.d.Account+":"+it.d.SessionID+":"+it.d.ID)
	}
	var err error
	if len(msg.l.Errors) > 0 && len(items) == 0 {
		err = msg.l.Errors[0].Err
	}
	return m.applyLazy(tabSessions, items, err)
}

// closedSessions — сессии из записей bdv, которых нет среди живых: последняя запись
// на каждую, новые выше. Аккаунт, который не ответил или скрыт, не опрашивался: его
// сессии могут быть живы — закрытыми они не считаются.
func (m Model) closedSessions(l agent.Listing) []sessItem {
	asked := map[string]bool{}
	for _, a := range m.o.Agents.Accounts() {
		asked[a.Dir] = true
	}
	for _, e := range l.Errors {
		asked[e.Account.Dir] = false
	}
	latest := map[string]agent.Dispatch{}
	var order []string
	for _, d := range m.o.Agents.Dispatches(m.projectDir()) {
		if !asked[d.Account] || slices.ContainsFunc(l.Sessions, d.Matches) {
			continue
		}
		k := d.Account + "|" + d.SessionID + "|" + d.ID
		prev, seen := latest[k]
		if !seen {
			order = append(order, k)
		}
		if !seen || !d.At.Before(prev.At) {
			latest[k] = d
		}
	}
	slices.SortStableFunc(order, func(a, b string) int { return latest[b].At.Compare(latest[a].At) })
	var out []sessItem
	for _, k := range order {
		d := latest[k]
		acc, ok := m.dispatchAccount(d)
		if !ok {
			acc = agent.Account{Dir: d.Account, Name: agent.FolderName(d.Account)}
		}
		s := agent.Session{Account: acc, SessionID: d.SessionID, ID: d.ID, Name: d.Name, Cwd: cmp.Or(d.Cwd, m.projectDir())}
		if d.SessionID == "" && d.ID != "" {
			// Фоновая без sessionId: поднять её можно только по id.
			s.Route = agent.Route{Kind: agent.Background, Target: d.ID}
		}
		out = append(out, sessItem{s: s, closed: true, d: d})
	}
	return out
}

// sessOf — строка вкладки по ключу.
func (m Model) sessOf(key string) (sessItem, bool) {
	it, ok := m.sess[key]
	return it, ok
}

// sessTasks — задачи, которые bdv отправлял в сессию s, новые выше.
func (m Model) sessTasks(s agent.Session) []*bd.Issue {
	ds := slices.Clone(m.o.Agents.Dispatches(m.projectDir()))
	slices.SortStableFunc(ds, func(a, b agent.Dispatch) int { return b.At.Compare(a.At) })
	var out []*bd.Issue
	seen := map[string]bool{}
	for _, d := range ds {
		if !d.Matches(s) || seen[d.Issue] {
			continue
		}
		seen[d.Issue] = true
		if is, ok := m.forest.Issue(d.Issue); ok {
			out = append(out, is)
		}
	}
	return out
}

// sessTabLine — строка вкладки шириной w: линия дерева, значок состояния, имя; справа
// последняя задача bdv в сессии и где она работает.
func (m Model) sessTabLine(key string, selected, focused bool, w int) string {
	it, ok := m.sessOf(key)
	if !ok {
		return ""
	}
	base := rowBase(selected, focused)
	plain := lipgloss.NewStyle()
	tree := ""
	if it.depth > 0 {
		tree = strings.Repeat("  ", it.depth-1) + "├ "
		if it.last {
			tree = strings.Repeat("  ", it.depth-1) + "└ "
		}
	}
	mark, markSt, where := "✕ ", faintSt, m.t.AgentClosed
	if !it.closed {
		st := m.sessStatus(it.s)
		mark, markSt, where = st.mark, st.style, m.viaText(it.s.Route, false)
	} else if !selected {
		base = base.Faint(true)
	}
	right := faintSt.Render(where)
	if t, ok := m.sessionTask(it.s); ok {
		right = faintSt.Render(t) + "  " + right
	} else if it.closed && it.d.Issue != "" {
		right = faintSt.Render(card.CleanLine(strings.TrimPrefix(it.d.Issue, m.prefix))) + "  " + right
	}
	segs := []seg{{" " + tree, faintSt}, {mark, markSt}, {card.CleanLine(it.s.Name), plain}}
	return withRight(base, w, segs, right)
}

// sessCard — карточка выбранной сессии.
func (m *Model) sessCard() {
	it, ok := m.sessOf(m.selected)
	if !ok {
		m.vp.SetContent("")
		return
	}
	w := m.cardText()
	s := it.s
	acc := m.accName(s.Account)
	lines := []string{boldSt.Render(card.CleanLine(s.Name))}
	if it.closed {
		lines = append(lines, faintSt.Render(m.t.AgentClosed)+faintSt.Render(" · ")+acc)
	} else {
		st := m.sessStatus(s)
		lines = append(lines, st.style.Render(st.mark+st.word)+faintSt.Render(" · ")+acc+faintSt.Render(" · ")+m.viaText(s.Route, false))
	}
	lines = append(lines, faintSt.Render(m.tildePath(cmp.Or(s.Cwd, m.projectDir()))))
	id := cmp.Or(s.SessionID, s.ID)
	meta := "id " + id
	if !s.StartedAt.IsZero() {
		meta += " · " + m.t.SessStarted(s.StartedAt.Local().Format("02.01 15:04"))
	} else if it.closed && !it.d.At.IsZero() {
		meta += " · " + m.t.SessSent(it.d.At.Local().Format("02.01 15:04"))
	}
	lines = append(lines, faintSt.Render(meta))
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, w, "…")
	}
	m.links = nil
	if tasks := m.sessTasks(s); len(tasks) > 0 {
		list, links := card.TaskList("Tasks", tasks, m.forest.Waiting, w)
		m.links = links
		lines = append(lines, "", list)
	}
	lines = append(lines, "", card.Section("Resume", w))
	cmd := agent.ResumeCommand(s)
	if it.closed && s.SessionID == "" && s.ID == "" {
		cmd = ""
	}
	if cmd != "" {
		lines = append(lines, ansi.Wrap(cmd, w, ""))
	}
	var keys []string
	if !it.closed && (s.Route.Kind == agent.Background || s.Route.Kind == agent.Herdr) {
		// Их открывает OpenCmd: claude attach и hc attach.
		keys = append(keys, m.t.SessKeyOpen)
	}
	keys = append(keys, m.t.SessKeyCopy)
	switch {
	case it.closed:
		keys = append(keys, m.t.SessKeyForget)
	case s.Route.App == "Desktop":
		keys = append(keys, m.t.SessDesktopStop)
	default:
		keys = append(keys, m.t.SessKeyStop)
	}
	lines = append(lines, "", faintSt.Render(ansi.Wrap(strings.Join(keys, " · "), w, "")))
	m.vp.SetContent(strings.Join(lines, "\n"))
	m.vp.SetYOffset(m.vp.YOffset)
}

// sessKey — клавиши вкладки «Сессии»; ok=false — клавиша не её (дальше общие).
func (m *Model) sessKey(k string) (tea.Cmd, bool) {
	if m.sessConfirm != "" {
		key := m.sessConfirm
		m.sessConfirm, m.status = "", ""
		if k == "y" {
			return m.sessStop(key), true
		}
		return nil, true // любая другая клавиша — отказ
	}
	it, ok := m.sessOf(m.selected)
	switch k {
	case "o", "enter":
		if k == "enter" && m.narrow() && m.focus == focusTree {
			return nil, false // в узком режиме Enter открывает карточку
		}
		if !ok {
			return nil, true
		}
		if !it.closed {
			if c := m.o.Agents.OpenCmd(it.s); c != nil {
				return m.o.Exec(c, func(err error) tea.Msg { return agentOpenedMsg{err: err} }), true
			}
		}
		return m.sessCopy(it), true
	case "c":
		if ok {
			return m.sessCopy(it), true
		}
		return nil, true
	case "x":
		if !ok {
			return nil, true
		}
		if !it.closed && it.s.Route.App == "Desktop" {
			return m.showToast(warn(m.t.SessDesktopStop), toastFor), true
		}
		m.sessConfirm = m.selected
		name := card.CleanLine(it.s.Name)
		if it.closed {
			m.status = warn(m.t.SessConfirmForget(name))
		} else {
			m.status = warn(m.t.SessConfirmStop(name))
		}
		return nil, true
	}
	return nil, false
}

// sessCopy копирует команду, которая откроет сессию в отдельном окне.
func (m *Model) sessCopy(it sessItem) tea.Cmd {
	if it.s.SessionID == "" && it.s.ID == "" {
		return nil // поднять нечем: id нет
	}
	cmd := agent.ResumeCommand(it.s)
	if err := m.o.Copy(cmd); err != nil {
		return m.showToast(warn(m.t.CopyFailed(oneLine(err))), toastFor)
	}
	return m.showToast(m.t.SessCopied(cmd), agentToastFor)
}

// sessStop — y после x: остановить живую сессию или забыть закрытую.
func (m *Model) sessStop(key string) tea.Cmd {
	it, ok := m.sessOf(key)
	if !ok {
		return nil
	}
	name := card.CleanLine(it.s.Name)
	if it.closed {
		if err := m.o.Agents.Forget(m.projectDir(), it.d); err != nil {
			return m.showToast(warn(m.t.SessStopFailed(oneLine(err))), agentToastFor)
		}
		return tea.Batch(m.showToast(m.t.SessForgotten(name), agentToastFor), m.loadTab(tabSessions))
	}
	ag, root, s := m.o.Agents, m.ctx, it.s
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(root, 30*time.Second)
		defer cancel()
		return sessStoppedMsg{name: name, err: ag.Stop(ctx, s)}
	}
}

func (m *Model) onSessStopped(msg sessStoppedMsg) tea.Cmd {
	switch {
	case errors.Is(msg.err, agent.ErrDesktop):
		return m.showToast(warn(m.t.SessDesktopStop), agentToastFor)
	case errors.Is(msg.err, agent.ErrUnknownTerminal):
		return m.showToast(warn(m.t.SessUnknownStop), agentToastFor)
	case errors.Is(msg.err, agent.ErrGone):
		return tea.Batch(m.showToast(warn(m.t.SessGone(msg.name)), agentToastFor), m.loadTab(tabSessions))
	case msg.err != nil:
		return m.showToast(warn(m.t.SessStopFailed(oneLine(msg.err))), agentToastFor)
	}
	return tea.Batch(m.showToast(m.t.SessStopped(msg.name), agentToastFor), m.loadTab(tabSessions))
}
