package app

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/nizom333/bdv/internal/card"
	"github.com/nizom333/bdv/internal/tree"
)

// --- Свои группы и отметка нескольких задач ---
//
// Группа — метка bd group:<имя> (tree.GroupLabel). v отмечает задачу (Shift+↑↓ —
// отмечает, двигаясь), t добавляет отмеченные (или выбранную) в группу, T убирает.
// Esc снимает отметки. Группы видны во вкладке «Спеки» перед эпиками.

// markGlyph — знак отмеченной задачи в первой колонке строки.
const markGlyph = "▌"

// groupPrompt — строка ввода имени группы в статус-строке.
type groupPrompt struct {
	open   bool
	remove bool     // T: убрать из группы; иначе t — добавить
	ids    []string // задачи, которые добавляются или убираются
	in     textinput.Model
	busy   bool   // идёт bd label: ввод заблокирован
	err    string // очищенная первая строка ошибки
	// Tab дополняет имя: base — что набрано до первого Tab, n — какой вариант по счёту.
	base  string
	n     int
	cands []string // варианты дополнения: группы (у T — только группы этих задач)
}

// groupDoneMsg — ответ bd label add/remove.
type groupDoneMsg struct {
	name   string
	n      int
	remove bool
	err    error
}

// marks — отмеченные задачи, которые ещё есть в лесу, по алфавиту.
func (m Model) marks() []string {
	var out []string
	for id := range m.marked {
		if _, ok := m.forest.Issue(id); ok {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

// toggleMark отмечает или снимает отметку с выбранной задачи; on: nil — переключить.
func (m *Model) toggleMark(on *bool) bool {
	is := m.selectedIssue()
	if is == nil {
		return false
	}
	v := !m.marked[is.ID]
	if on != nil {
		v = *on
	}
	if v {
		m.marked[is.ID] = true
	} else {
		delete(m.marked, is.ID)
	}
	return true
}

// markKey — v, Shift+↓ и Shift+↑. v переключает отметку и идёт вниз; Shift+стрелка
// отмечает выбранную и соседнюю, как выделение в PhpStorm.
func (m *Model) markKey(k string) (tea.Cmd, bool) {
	if !m.tab.issues() {
		return nil, false
	}
	switch k {
	case "v":
		if !m.toggleMark(nil) {
			return nil, true
		}
		return m.stepIssue(1), true
	case "shift+down", "shift+up":
		on := true
		m.toggleMark(&on)
		d := 1
		if k == "shift+up" {
			d = -1
		}
		cmd := m.stepIssue(d)
		m.toggleMark(&on)
		return cmd, true
	}
	return nil, false
}

// stepIssue — курсор на следующую строку-задачу в сторону d (±1), минуя заголовки групп
// по приоритету и строки своих групп; дальше задач нет — курсор на месте.
func (m *Model) stepIssue(d int) tea.Cmd {
	for i := m.cursor + d; i >= 0 && i < len(m.rows); i += d {
		r := m.rows[i]
		if r.IsGroup || r.Issue == nil {
			continue
		}
		if _, ok := tree.ParseLabelGroupKey(r.Issue.ID); ok {
			continue
		}
		return m.selectIndex(i, false)
	}
	return nil
}

// pruneMarks убирает отметки задач, которых больше нет в лесу.
func (m *Model) pruneMarks() {
	for id := range m.marked {
		if _, ok := m.forest.Issue(id); !ok {
			delete(m.marked, id)
		}
	}
}

// openGroupPrompt — t (remove=false) или T: задачи — отмеченные, без отметок — выбранная.
func (m *Model) openGroupPrompt(remove bool) tea.Cmd {
	ids := m.marks()
	if len(ids) == 0 {
		if is := m.selectedIssue(); is != nil {
			ids = []string{is.ID}
		}
	}
	if len(ids) == 0 {
		m.status = m.t.GroupPickTask
		return nil
	}
	var cands []string
	if remove {
		for _, id := range ids {
			is, _ := m.forest.Issue(id)
			for _, g := range tree.LabelGroupsOf(is) {
				if !slices.Contains(cands, g) {
					cands = append(cands, g)
				}
			}
		}
		slices.Sort(cands)
		if len(cands) == 0 {
			m.status = m.t.GroupNoGroups
			return nil
		}
	} else {
		cands = m.forest.LabelGroups()
	}
	in := textinput.New()
	in.Prompt = ""
	in.CharLimit = 80
	in.Cursor.SetMode(cursor.CursorStatic)
	if remove && len(cands) == 1 {
		in.SetValue(cands[0])
		in.CursorEnd()
	}
	m.gp = groupPrompt{open: true, remove: remove, ids: ids, in: in, cands: cands, n: -1}
	m.status = ""
	return m.gp.in.Focus()
}

// groupPromptKey — клавиши строки группы: Enter — записать, Tab — дополнить, Esc — закрыть.
func (m *Model) groupPromptKey(msg tea.KeyMsg) tea.Cmd {
	if m.gp.busy {
		return nil // идёт bd label: ждём ответа
	}
	switch msg.String() {
	case "esc":
		m.gp = groupPrompt{}
		return nil
	case "tab":
		m.completeGroup()
		return nil
	case "enter":
		return m.saveGroup()
	}
	m.gp.n, m.gp.err = -1, ""
	var cmd tea.Cmd
	m.gp.in, cmd = m.gp.in.Update(msg)
	return cmd
}

// completeGroup — Tab: следующая группа, начинающаяся с набранного.
func (m *Model) completeGroup() {
	if m.gp.n < 0 {
		m.gp.base = m.gp.in.Value()
	}
	var hits []string
	for _, c := range m.gp.cands {
		if strings.HasPrefix(strings.ToLower(c), strings.ToLower(m.gp.base)) {
			hits = append(hits, c)
		}
	}
	if len(hits) == 0 {
		return
	}
	m.gp.n = (m.gp.n + 1) % len(hits)
	m.gp.in.SetValue(hits[m.gp.n])
	m.gp.in.CursorEnd()
}

// saveGroup — Enter: bd label add|remove group:<имя> для всех задач одним вызовом.
func (m *Model) saveGroup() tea.Cmd {
	name := strings.TrimSpace(m.gp.in.Value())
	if err := tree.CheckGroupName(name); err != nil {
		m.gp.err = m.t.GroupBadName
		return nil
	}
	m.gp.busy, m.gp.err = true, ""
	src, root, d, t := m.o.Source, m.ctx, m.o.DetailTimeout, m.t
	ids, remove, label := slices.Clone(m.gp.ids), m.gp.remove, tree.GroupLabel(name)
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(root, d)
		defer cancel()
		var err error
		if remove {
			err = src.RemoveLabel(ctx, ids, label)
		} else {
			err = src.AddLabel(ctx, ids, label)
		}
		return groupDoneMsg{name: name, n: len(ids), remove: remove, err: timeoutErr(ctx, err, d, t)}
	}
}

// onGroupDone — ответ bd label. Ошибка — под строкой ввода, ввод снова доступен. Успех —
// строка закрывается, отметки снимаются, тост, список перечитывается.
func (m *Model) onGroupDone(msg groupDoneMsg) tea.Cmd {
	if !m.gp.open || !m.gp.busy {
		return nil
	}
	m.gp.busy = false
	if msg.err != nil {
		m.gp.err = card.CleanLine(firstLine(msg.err))
		return tea.Batch(m.gp.in.Focus(), m.reloadFresh())
	}
	m.gp = groupPrompt{}
	clear(m.marked)
	if msg.remove {
		m.toast = m.t.GroupRemoved(msg.n, msg.name)
	} else {
		m.toast = m.t.GroupAdded(msg.n, msg.name)
	}
	m.toast = "✓ " + m.toast
	m.toastSeq++
	return tea.Batch(m.o.After(toastFor, toastClearMsg{seq: m.toastSeq}), m.reloadFresh())
}

// groupPromptView — строка ввода группы в статус-строке: «В группу ▸ имя_  rel · ui».
func (m Model) groupPromptView() string {
	label := m.t.GroupAddPrompt
	if m.gp.remove {
		label = m.t.GroupRemovePrompt
	}
	s := accentSt.Render(fmt.Sprintf(label, len(m.gp.ids))) + " " + m.gp.in.View()
	switch {
	case m.gp.busy:
		s += " " + faintSt.Render("…")
	case m.gp.err != "":
		s += " " + errorSt.Render("⚠ "+m.gp.err)
	case len(m.gp.cands) > 0:
		s += "  " + faintSt.Render(strings.Join(m.gp.cands, " · "))
	}
	return s
}

// markedLead — первая колонка строки дерева: знак отметки или пробел.
func (m Model) markedLead(id string) seg {
	if m.marked[id] {
		return seg{markGlyph, accentSt}
	}
	return seg{" ", lipgloss.NewStyle()}
}

// labelGroupLine — строка группы во вкладке «Спеки»: «# имя», прогресс справа.
func (m Model) labelGroupLine(r tree.Row, name string, selected, focused bool, w int) string {
	base := rowBase(selected, focused)
	plain := lipgloss.NewStyle()
	segs := []seg{{" ", plain}, {card.StatusIcon(r.Issue.Status), card.StatusStyle(r.Issue.Status)}, {" ", plain},
		{"#", accentSt}, {" " + card.CleanLine(name), plain.Bold(true)}}
	return withRight(base, w, segs, card.ProgressBar(m.forest.LabelGroupProgress(name)))
}

// labelGroupCard — карточка группы: имя, прогресс, сводка, задачи деревом по порядку
// выполнения (как тикеты спеки) и подсказка клавиш.
func (m *Model) labelGroupCard(name string) (string, []string) {
	w := m.cardText()
	tickets := m.forest.LabelGroupTickets(name)
	counts := map[string]int{}
	for _, is := range tickets {
		counts[is.Status]++
	}
	chips := faintSt.Render("["+m.t.GroupKind+"]") + "  " + card.ProgressBar(m.forest.LabelGroupProgress(name))
	lines := []string{boldSt.Render(card.CleanLine(name)), chips, m.summary(counts, false)}
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, w, "…")
	}
	var tl []card.TicketLine
	for _, r := range m.forest.LabelGroupTree(name) {
		waits := make([]string, len(r.Waits))
		for i, x := range r.Waits {
			waits[i] = card.CleanLine(strings.TrimPrefix(x, m.prefix))
		}
		tl = append(tl, card.TicketLine{Issue: r.Issue, Prefix: r.Prefix, Waits: waits, Ready: r.Ready})
	}
	list, links := card.TicketList("Tickets", tl, m.t, w)
	lines = append(lines, "", list, "", faintSt.Render(ansi.Truncate(m.t.GroupCardHint, w, "…")))
	return strings.Join(lines, "\n"), links
}
