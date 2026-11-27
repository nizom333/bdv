package app

import (
	"slices"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/nizom333/bdv/internal/bd"
	"github.com/nizom333/bdv/internal/card"
	"github.com/nizom333/bdv/internal/tree"
)

// --- Окно статусов (f) ---
//
// Галочки по статусам: снятая скрывает задачи статуса во вкладках из леса сразу, дерево
// под окном меняется. Скрытые лежат в opts.Hidden, а строка closed — это переключатель
// c (opts.ShowClosed): по умолчанию закрытые скрыты, и так остаётся. Хранится набор
// скрытых, а не показанных: новый статус проекта виден, пока его не сняли.

// builtinStatuses — встроенные статусы bd в порядке окна.
var builtinStatuses = []string{"open", "in_progress", "blocked", "deferred", "closed"}

// statusPicker — окно статусов: открыто ли, строка курсора и статусы строк.
type statusPicker struct {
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

// openStatuses — клавиша f во вкладках из леса.
func (m *Model) openStatuses() tea.Cmd {
	m.statuses = statusPicker{open: true, items: m.statusItems()}
	return nil
}

// statusesKey — клавиши окна статусов: j/k движение, Space/Enter переключить, a показать
// все, Esc и f закрыть. Прочие клавиши ничего не делают.
func (m *Model) statusesKey(msg tea.KeyMsg) tea.Cmd {
	switch layoutKey(msg.String()) {
	case "j", "down":
		m.statuses.cursor = min(m.statuses.cursor+1, len(m.statuses.items)-1)
	case "k", "up":
		m.statuses.cursor = max(m.statuses.cursor-1, 0)
	case " ", "space", "enter":
		st := m.statuses.items[m.statuses.cursor]
		m.setStatusShown(st, !m.statusShown(st))
		return m.rebuild()
	case "a":
		for _, st := range m.statuses.items {
			m.setStatusShown(st, true)
		}
		return m.rebuild()
	case "esc", "f":
		m.statuses.open = false
	}
	return nil
}

// hidingSome — скрытые статусы прячут в активной вкладке хотя бы одну строку, которую
// без них показали бы прочие фильтры (c, e): задачу, для которой keep истинно (nil —
// любую), а в «Спеках» и свою группу. Только тогда пустая панель подсказывает f.
func (m Model) hidingSome(keep func(*bd.Issue) bool) bool {
	if len(m.opts.Hidden) == 0 || m.forest == nil {
		return false
	}
	open := m.opts
	open.Hidden = nil
	hidden := func(is *bd.Issue) bool { return m.opts.Hidden[is.Status] && tree.Passes(is, open) }
	if m.forest.Count(func(is *bd.Issue) bool { return (keep == nil || keep(is)) && hidden(is) }) > 0 {
		return true
	}
	if m.tab == tabSpecs {
		for _, r := range tree.LabelGroupRows(m.forest, open) {
			if hidden(r.Issue) {
				return true
			}
		}
	}
	return false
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

// hiddenStatuses — скрытые статусы по порядку окна (встроенные, затем свои по
// алфавиту), для статус-строки. Лес не обходит: строка статуса рисуется на каждый кадр.
func (m Model) hiddenStatuses() []string {
	var out, extra []string
	for st, on := range m.opts.Hidden {
		if on && !slices.Contains(builtinStatuses, st) {
			extra = append(extra, st)
		}
	}
	sort.Strings(extra)
	for _, st := range append(slices.Clone(builtinStatuses), extra...) {
		if st != "closed" && m.opts.Hidden[st] { // closed скрывает c, не окно
			out = append(out, card.CleanLine(st))
		}
	}
	return out
}

// statusesLines — рамка окна статусов.
func (m Model) statusesLines() []string {
	w := min(m.width, 50) // строка клавиш по-русски влезает целиком
	tw := w - 4
	indent := "  "
	body := []string{""}
	for i, st := range m.statuses.items {
		box := "[ ]"
		if m.statusShown(st) {
			box = "[x]"
		}
		line := box + " " + card.StatusStyle(st).Render(card.StatusIcon(st)) + " " + card.CleanLine(st)
		if i == m.statuses.cursor {
			line = selOn.Render(fit(line, tw))
		}
		body = append(body, indent+fit(line, tw))
	}
	body = append(body, "", indent+keyLine(m.t.StatusKeys, tw))
	return frame(m.t.StatusTitle, body, w, true)
}

// statusesView — окно статусов поверх главного экрана.
func (m Model) statusesView() string {
	box := m.statusesLines()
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
