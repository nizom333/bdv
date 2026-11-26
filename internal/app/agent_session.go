package app

import (
	"context"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/nizom333/bdv/internal/agent"
	"github.com/nizom333/bdv/internal/card"
)

// --- Сессия задачи в карточке ---
//
// bdv помнит, куда отправил задачу (agent.Dispatch), и карточка показывает строку
// «Session имя · аккаунт · свободна → Herdr». Состояние сессии — из claude agents
// аккаунта записи, не чаще раза в liveFor: список собирается дольше секунды.

// liveFor — сколько годится список сессий аккаунта для карточки.
const liveFor = 10 * time.Second

// liveList — список сессий аккаунта для карточки.
type liveList struct {
	at      time.Time
	l       agent.Listing
	pending bool
	gen     int // поколение запроса: ответ старого (до отправки) отбрасывается
}

// agentLiveMsg — список сессий аккаунта dir для карточки.
type agentLiveMsg struct {
	dir string
	gen int
	l   agent.Listing
}

// record запоминает отправку и спрашивает заново список сессий её аккаунта: он устарел.
func (m *Model) record(d agent.Dispatch) tea.Cmd {
	if m.o.Agents == nil || d.Issue == "" {
		return nil
	}
	// Не записалось — карточка просто не покажет сессию; отправка уже сделана.
	_ = m.o.Agents.Record(d)
	if ll, ok := m.live[d.Account]; ok {
		// Список и запрос в пути — до отправки: устарели. Поколение отбросит ответ.
		m.live[d.Account] = liveList{gen: ll.gen + 1}
	}
	m.refreshCard()
	return m.ensureSessionLive(d.Issue)
}

// dispatched — запись отправки задачи id этого проекта.
func (m Model) dispatched(id string) (agent.Dispatch, bool) {
	if m.o.Agents == nil || id == "" {
		return agent.Dispatch{}, false
	}
	return agent.FindDispatch(m.o.Agents.Dispatches(m.projectDir()), id)
}

// dispatchAccount — аккаунт записи (со скрытыми); ok=false — его больше нет.
func (m Model) dispatchAccount(d agent.Dispatch) (agent.Account, bool) {
	for _, a := range m.o.Agents.AllAccounts() {
		if a.Dir == d.Account {
			return a, true
		}
	}
	return agent.Account{}, false
}

// ensureSessionLive запрашивает список сессий аккаунта записи задачи id, если его нет
// или он старше liveFor.
func (m *Model) ensureSessionLive(id string) tea.Cmd {
	d, ok := m.dispatched(id)
	if !ok {
		return nil
	}
	acc, ok := m.dispatchAccount(d)
	if !ok {
		return nil
	}
	if m.live == nil {
		m.live = map[string]liveList{}
	}
	ll := m.live[acc.Dir]
	if ll.pending || (!ll.at.IsZero() && m.o.Now().Sub(ll.at) < liveFor) {
		return nil
	}
	ll.pending = true
	m.live[acc.Dir] = ll
	ag, root, gen := m.o.Agents, m.ctx, ll.gen
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(root, agentListTimeout)
		defer cancel()
		return agentLiveMsg{dir: acc.Dir, gen: gen, l: ag.List(ctx, []agent.Account{acc})}
	}
}

func (m *Model) onAgentLive(msg agentLiveMsg) tea.Cmd {
	if ll, ok := m.live[msg.dir]; !ok || ll.gen != msg.gen {
		return nil
	}
	m.live[msg.dir] = liveList{at: m.o.Now(), l: msg.l, gen: msg.gen}
	m.refreshCard()
	return nil
}

// sessStatus — состояние сессии на экране: значок, слово и цвет как у задач
// (свободна — зелёная, как closed; занята — жёлтая, как in_progress; фоновая серая).
type sessStatus struct {
	mark, word string
	style      lipgloss.Style
}

func (m Model) sessStatus(s agent.Session) sessStatus {
	switch {
	case s.Route.Kind == agent.Background:
		return sessStatus{"○ ", m.t.AgentBackground, faintSt}
	case s.Busy:
		return sessStatus{"◐ ", m.t.AgentBusy, card.StatusStyle("in_progress")}
	}
	return sessStatus{"● ", m.t.AgentIdle, card.StatusStyle("closed")}
}

// sessionLine — строка «Session …» карточки задачи id; "" — bdv её никуда не отправлял.
// Пока список не пришёл (или аккаунт не ответил), состояние не пишется: без него
// «закрыта» была бы неправдой.
func (m Model) sessionLine(id string) string {
	d, ok := m.dispatched(id)
	if !ok {
		return ""
	}
	acc, known := m.dispatchAccount(d)
	name := agent.FolderName(d.Account)
	if known {
		name = m.accName(acc)
	}
	s := boldSt.Render(m.t.AgentSession) + " " + card.CleanLine(d.Name) + " · " + name
	ll, ok := m.live[d.Account]
	if !known || !ok || ll.at.IsZero() || len(ll.l.Errors) > 0 || (d.ID == "" && d.SessionID == "") {
		return s
	}
	for _, x := range ll.l.Sessions {
		if !d.Matches(x) {
			continue
		}
		st := m.sessStatus(x)
		s += " · " + st.style.Render(st.word)
		switch k := x.Route.Kind; {
		case k.Typeable():
			s += " → " + k.Label()
		case k != agent.Background:
			s += " " + faintSt.Render(m.t.AgentViaClipboard)
		}
		return s
	}
	return s + " · " + faintSt.Render(m.t.AgentClosed)
}
