package app

import (
	"slices"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/nizom333/bdv/internal/bd"
	"github.com/nizom333/bdv/internal/card"
)

// --- Окно статусов (f) ---
//
// Галочки по статусам: снятая скрывает задачи статуса во вкладках из леса сразу, дерево
// под окном меняется. Скрытые лежат в opts.Hidden, а строка closed — это переключатель
// c (opts.ShowClosed): по умолчанию закрытые скрыты, и так остаётся. Хранится набор
// скрытых, а не показанных: новый статус проекта виден, пока его не сняли.

// builtinStatuses — встроенные статусы bd в порядке окна.
var builtinStatuses = []string{"open", "in_progress", "blocked", "deferred", "closed"}

// statusWin — окно статусов: открыто ли, строка курсора и статусы строк.
type statusWin struct {
	open   bool
	cursor int
	items  []string
}

// statusItems — строки окна: встроенные статусы, затем свои статусы проекта (есть
// у задач или уже скрыты) по алфавиту.
func (m Model) statusItems() []string {
	custom := map[string]bool{}
	m.forest.Count(func(is *bd.Issue) bool {
		custom[is.Status] = true
		return false
	})
	for st, on := range m.opts.Hidden {
		custom[st] = custom[st] || on
	}
	var extra []string
	for st := range custom {
		if st != "" && !slices.Contains(builtinStatuses, st) {
			extra = append(extra, st)
		}
	}
	sort.Strings(extra)
	return append(slices.Clone(builtinStatuses), extra...)
}

// statusShown — статус st виден: closed — по c, остальные — пока не скрыты.
func (m Model) statusShown(st string) bool {
	if st == "closed" {
		return m.opts.ShowClosed
	}
	return !m.opts.Hidden[st]
}

// openStatusWin — клавиша f во вкладках из леса.
func (m *Model) openStatusWin() tea.Cmd {
	m.sw = statusWin{open: true, items: m.statusItems()}
	return nil
}

// statusKey — клавиши окна статусов: j/k движение, Space/Enter переключить, a показать
// все, Esc и f закрыть. Прочие клавиши ничего не делают.
func (m *Model) statusKey(msg tea.KeyMsg) tea.Cmd {
	switch layoutKey(msg.String()) {
	case "j", "down":
		m.sw.cursor = min(m.sw.cursor+1, len(m.sw.items)-1)
	case "k", "up":
		m.sw.cursor = max(m.sw.cursor-1, 0)
	case " ", "space", "enter":
		st := m.sw.items[m.sw.cursor]
		m.setStatusShown(st, !m.statusShown(st))
		return m.rebuild()
	case "a":
		for _, st := range m.sw.items {
			m.setStatusShown(st, true)
		}
		return m.rebuild()
	case "esc", "f":
		m.sw.open = false
	}
	return nil
}

// setStatusShown показывает или скрывает статус st.
func (m *Model) setStatusShown(st string, on bool) {
	if st == "closed" {
		m.opts.ShowClosed = on
		return
	}
	if on {
		delete(m.opts.Hidden, st)
		return
	}
	if m.opts.Hidden == nil {
		m.opts.Hidden = map[string]bool{}
	}
	m.opts.Hidden[st] = true
}

// hiddenStatuses — скрытые статусы по порядку окна, для статус-строки.
func (m Model) hiddenStatuses() []string {
	var out []string
	for _, st := range m.statusItems() {
		if st != "closed" && m.opts.Hidden[st] {
			out = append(out, card.CleanLine(st))
		}
	}
	return out
}

// statusLines — рамка окна статусов.
func (m Model) statusLines() []string {
	w := min(m.width, 50) // строка клавиш по-русски влезает целиком
	tw := w - 4
	indent := "  "
	body := []string{""}
	for i, st := range m.sw.items {
		box := "[ ]"
		if m.statusShown(st) {
			box = "[x]"
		}
		line := box + " " + card.StatusStyle(st).Render(card.StatusIcon(st)) + " " + card.CleanLine(st)
		if i == m.sw.cursor {
			line = selOn.Render(fit(line, tw))
		}
		body = append(body, indent+fit(line, tw))
	}
	body = append(body, "", indent+keyLine(m.t.StatusKeys, tw))
	return frame(m.t.StatusTitle, body, w, true)
}

// statusView — окно статусов поверх главного экрана.
func (m Model) statusView() string {
	box := m.statusLines()
	x0, y0 := m.boxOrigin(box)
	return m.overMain(x0, y0, box)
}

// hidingText — «hiding blocked, deferred» для статус-строки; "" — ничего не скрыто.
func (m Model) hidingText() string {
	h := m.hiddenStatuses()
	if len(h) == 0 {
		return ""
	}
	return m.t.Hiding(strings.Join(h, ", "))
}
