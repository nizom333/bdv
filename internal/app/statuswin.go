package app

import (
	"context"
	"slices"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/nizom333/bdv/internal/bd"
	"github.com/nizom333/bdv/internal/card"
	"github.com/nizom333/bdv/internal/keymap"
	"github.com/nizom333/bdv/internal/settings"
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

// statusWin — окно статусов: открыто ли, строка курсора и статусы строк.
type statusWin struct {
	open   bool
	cursor int
	items  []string
}

// customStatusesMsg — ответ bd config get status.custom: свои статусы проекта; seq —
// номер запроса (Model.customSeq).
type customStatusesMsg struct {
	seq   int
	items []string
	err   error
}

// loadCustomStatuses читает status.custom в фоне: свои статусы видны в окне f, даже
// если задач с ними нет. config get, а не config list: он видит и базу, и config.yaml.
// Элемент списка бывает с категорией (qa:wip): статус — имя до двоеточия.
func (m *Model) loadCustomStatuses() tea.Cmd {
	m.customSeq++
	seq, src, d, parent := m.customSeq, m.o.Source, m.o.DetailTimeout, m.ctx
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(parent, d)
		defer cancel()
		v, _, err := src.ConfigGet(ctx, "status.custom")
		var items []string
		for _, it := range settings.ParseList(v) {
			items = append(items, settings.ItemName(it))
		}
		return customStatusesMsg{seq: seq, items: items, err: err}
	}
}

// onCustomStatuses запоминает свои статусы; ошибка чтения оставляет прежние: окно
// всё равно покажет статусы задач. Ответ старого запроса (r, а за ним сохранение
// в настройках) не затирает ответ нового.
func (m *Model) onCustomStatuses(msg customStatusesMsg) tea.Cmd {
	if msg.err == nil && msg.seq == m.customSeq {
		m.customStatuses = msg.items
	}
	return nil
}

// statusItems — строки окна: встроенные статусы, затем свои статусы проекта
// (status.custom, есть у задач или уже скрыты) по алфавиту.
func (m Model) statusItems() []string {
	set := map[string]bool{}
	for _, st := range m.customStatuses {
		set[st] = true
	}
	m.forest.Count(func(is *bd.Issue) bool {
		set[is.Status] = true
		return false
	})
	for st, on := range m.opts.Hidden {
		set[st] = set[st] || on
	}
	return windowStatusOrder(set)
}

// windowStatusOrder — встроенные статусы, затем статусы set не из встроенных по алфавиту:
// порядок окна и пометки скрытых в статус-строке.
func windowStatusOrder(set map[string]bool) []string {
	var extra []string
	for st, on := range set {
		if on && st != "" && !slices.Contains(builtinStatuses, st) {
			extra = append(extra, st)
		}
	}
	sort.Strings(extra)
	return append(slices.Clone(builtinStatuses), extra...)
}

// openStatusWin — клавиша f во вкладках из леса.
func (m *Model) openStatusWin() tea.Cmd {
	m.statusWin = statusWin{open: true, items: m.statusItems()}
	return nil
}

// statusWinKey — клавиши окна статусов: j/k движение, Space/Enter переключить, a показать
// все, Esc и клавиша окна (f или своя, internal/keymap) закрыть. Прочие ничего не делают.
func (m *Model) statusWinKey(msg tea.KeyMsg) tea.Cmd {
	k := layoutKey(msg.String())
	switch k {
	case "j", "down":
		m.statusWin.cursor = min(m.statusWin.cursor+1, len(m.statusWin.items)-1)
	case "k", "up":
		m.statusWin.cursor = max(m.statusWin.cursor-1, 0)
	case " ", "space", "enter":
		st := m.statusWin.items[m.statusWin.cursor]
		m.opts.SetStatusShown(st, !m.opts.StatusShown(st))
		return m.rebuild()
	case "a":
		for _, st := range m.statusWin.items {
			m.opts.SetStatusShown(st, true)
		}
		return m.rebuild()
	case "esc":
		m.statusWin.open = false
	default:
		if k == m.keys.Key(keymap.Statuses) {
			m.statusWin.open = false
		}
	}
	return nil
}

// statusFilterHides — скрытые статусы прячут в активной вкладке хотя бы одну строку, которую
// без них показали бы прочие фильтры (c, e): задачу, для которой keep истинно (nil —
// любую), а в «Спеках» и свою группу. Только тогда пустая панель подсказывает f.
func (m Model) statusFilterHides(keep func(*bd.Issue) bool) bool {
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

// hiddenStatuses — скрытые статусы по порядку окна, для статус-строки. Лес не обходит:
// строка статуса рисуется на каждый кадр.
func (m Model) hiddenStatuses() []string {
	var out []string
	for _, st := range windowStatusOrder(m.opts.Hidden) {
		if m.opts.Hidden[st] {
			out = append(out, card.CleanLine(st))
		}
	}
	return out
}

// statusWinLines — рамка окна статусов.
func (m Model) statusWinLines() []string {
	w := min(m.width, 50) // строка клавиш по-русски влезает целиком
	tw := w - 4
	indent := "  "
	body := []string{""}
	for i, st := range m.statusWin.items {
		box := "[ ]"
		if m.opts.StatusShown(st) {
			box = "[x]"
		}
		line := box + " " + card.StatusStyle(st).Render(card.StatusIcon(st)) + " " + card.CleanLine(st)
		if i == m.statusWin.cursor {
			line = selOn.Render(fit(line, tw))
		}
		body = append(body, indent+fit(line, tw))
	}
	body = append(body, "", indent+keyLine(m.t.StatusKeys, tw))
	return frame(m.t.StatusTitle, body, w, true)
}

// statusWinView — окно статусов поверх главного экрана.
func (m Model) statusWinView() string {
	box := m.statusWinLines()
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
