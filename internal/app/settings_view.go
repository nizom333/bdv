package app

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/nizom333/bdv/internal/card"
	"github.com/nizom333/bdv/internal/settings"
)

// --- Экран настроек bd: отрисовка (состояние и клавиши — settings.go) ---

// settingsBox — ширина текста и высота тела внутри рамки экрана настроек (без строки
// вкладок).
func (m Model) settingsBox() (tw, bodyH int) {
	return max(1, m.width-4), max(1, m.height-2-m.settingsTabRows())
}

// settingsTabsMinHeight — с какой высоты окна вверху экрана настроек строка вкладок:
// в низком окне место нужнее списку, страницы и так переключает Tab из подсказки.
const settingsTabsMinHeight = 10

// settingsTabRows — сколько строк тела занимают вкладки с линией под ними.
func (m Model) settingsTabRows() int {
	if m.height < settingsTabsMinHeight {
		return 0
	}
	return 2
}

// settingsTabs — строка вкладок шириной tw: «bd · проект X» и «bdv · все проекты»,
// открытая — как активная вкладка главного экрана; справа — «Tab ⇄». Без базы вкладки
// bd нет, и переключать нечего.
func (m Model) settingsTabs(tw int) string {
	tab := func(name string, on bool) string {
		if on {
			return selOn.Bold(true).Render(" " + name + " ")
		}
		return " " + name + " "
	}
	p := m.set.keys
	var parts []string
	if !p.noDB {
		parts = append(parts, tab(m.t.SettingsTabOf(card.CleanLine(m.o.Project)), !p.shown))
	}
	parts = append(parts, tab(m.t.SettingsTabBdv, p.shown || p.noDB))
	line := strings.Join(parts, " ")
	if !p.noDB {
		if gap := tw - ansi.StringWidth(line) - ansi.StringWidth(m.t.SettingsTabSwitch); gap >= 2 {
			line += strings.Repeat(" ", gap) + faintSt.Render(m.t.SettingsTabSwitch)
		}
	}
	return ansi.Truncate(line, tw, "…")
}

// settingsFrame — экран настроек: рамка на всё окно, вверху вкладки, под ними body
// (строки уже с полями).
func (m Model) settingsFrame(body []string) string {
	if m.settingsTabRows() > 0 {
		tw, _ := m.settingsBox()
		body = append([]string{" " + fit(m.settingsTabs(tw), tw) + " ", sep("")}, body...)
	}
	return strings.Join(frame(m.t.SettingsTitle, body, m.width, true), "\n")
}

// settingsConfirmParts — куски подтверждения: строка изменения, предупреждения, клавиши.
func (m Model) settingsConfirmParts() []part {
	p := m.set.pend
	parts := []part{{lines: []string{m.t.SettingConfirm(p.key, p.old, p.new)}, must: true, wrap: true, st: boldSt}}
	for i, w := range p.warns {
		parts = append(parts, part{lines: []string{"⚠ " + w}, must: true, wrap: true, glue: i > 0, st: warnSt})
	}
	return append(parts, part{lines: []string{m.t.SettingConfirmKeys}, must: true, wrap: true, keys: true, st: faintSt})
}

// settingsConfirmFits — подтверждение помещается в рамку целиком, с переносами: человек
// видит, что меняет, и все предупреждения. Размер окна неизвестен или меньше минимального —
// не помещается.
func (m Model) settingsConfirmFits() bool {
	// Меньше minWidth×minHeight View рисует только TooSmall: диалога не видно.
	if m.width < minWidth || m.height < minHeight {
		return false
	}
	tw, bodyH := m.settingsBox()
	n, seps := 0, 0
	for i, p := range m.settingsConfirmParts() {
		n += len(p.rows(tw, true))
		if i > 0 && !p.glue {
			seps++
		}
	}
	return n+seps <= bodyH
}

// settingsView — экран настроек в рамке на всё окно; последняя строка тела — подсказка.
func (m Model) settingsView() string {
	if m.set.keys.shown {
		return m.keysPageView()
	}
	tw, bodyH := m.settingsBox()
	var body []string
	hint := m.t.SettingsKeys
	switch {
	case m.set.loading:
		body = m.centeredIn(m.t.SettingsLoading, tw, bodyH-1)
		hint = ""
	case !m.set.loaded:
		body = strings.Split(ansi.Wrap(errorSt.Render("⚠ "+m.t.SettingsLoadFailed(m.set.loadErr)), tw, ""), "\n")
		hint = m.t.SettingsLoadHint
	case m.set.mode == setConfirm:
		if m.settingsConfirmFits() {
			body = strings.Split(pageIn(m.settingsConfirmParts(), tw, bodyH), "\n")
		} else {
			body = m.centeredIn(m.t.TooSmall, tw, bodyH)
		}
		hint = ""
	case m.set.mode == setListEdit:
		body = m.listEditLines(tw, bodyH-1)
		hint = m.t.ListKeys
		if m.set.adding {
			hint = m.t.ListAddKeys
		}
	default:
		lines, a, b := m.settingsLines(tw)
		h := m.listHeight()
		off := scrollSpan(m.set.off, a, b, h, len(lines))
		body = lines[off:min(len(lines), off+h)]
		if m.descArea() > 0 {
			for len(body) < h {
				body = append(body, "")
			}
			body = append(body, "")
			body = append(body, m.settingDesc(tw)...)
		}
		switch m.set.mode {
		case setNumber:
			hint = m.t.NumberKeys
		case setPick:
			hint = m.t.PickHint
		}
	}
	if m.set.saving {
		hint = m.t.SettingsSaving
	}
	full := m.set.loaded && !m.set.loading && m.set.mode == setConfirm
	if !full {
		// Последняя строка тела — подсказка клавиш (или «saving…»).
		body = body[:min(len(body), bodyH-1)]
		for len(body) < bodyH-1 {
			body = append(body, "")
		}
		if m.envNoteShown() {
			// Над подсказкой — напоминание об окружении; место под него отнято у списка.
			body[len(body)-1] = faintSt.Render(ansi.Truncate(m.t.SettingsEnvNote, tw, "…"))
		}
		body = append(body, faintSt.Render(ansi.Truncate(hint, tw, "…")))
	}
	padded := make([]string, 0, bodyH)
	for _, l := range body[:min(len(body), bodyH)] {
		padded = append(padded, " "+fit(l, tw)+" ")
	}
	for len(padded) < bodyH {
		padded = append(padded, "")
	}
	return m.settingsFrame(padded)
}

// centeredIn — строка s по центру области w×h.
func (m Model) centeredIn(s string, w, h int) []string {
	return strings.Split(lipgloss.Place(w, max(1, h), lipgloss.Center, lipgloss.Center, ansi.Truncate(s, w, "…")), "\n")
}

// scrollSpan — сдвиг прокрутки, при котором строки [a, b) видны в окне высотой h
// (если не помещаются — видно начало), в пределах n строк.
func scrollSpan(off, a, b, h, n int) int {
	if h <= 0 {
		return 0
	}
	if b-a > h {
		b = a + h
	}
	if a < off {
		off = a
	}
	if b > off+h {
		off = b - h
	}
	return max(0, min(off, n-h))
}

// settingsScroll запоминает прокрутку списка настроек так, чтобы выбранная строка (или
// выбранный вариант раскрытого списка) была видна.
func (m *Model) settingsScroll() {
	if !m.set.open || !m.set.loaded || m.width <= 0 || m.height <= 0 {
		return
	}
	tw, _ := m.settingsBox()
	lines, a, b := m.settingsLines(tw)
	m.set.off = scrollSpan(m.set.off, a, b, m.listHeight(), len(lines))
}

// envNoteMinBody — с какой высоты тела над подсказкой есть строка про окружение.
const envNoteMinBody = 10

// envNoteShown — строка про BD_* и глобальный конфиг видна: список настроек и окно не низкое.
func (m Model) envNoteShown() bool {
	_, bodyH := m.settingsBox()
	return m.set.loaded && !m.set.loading && m.set.mode != setConfirm && m.set.mode != setListEdit && bodyH >= envNoteMinBody
}

// listHeight — сколько строк тела занимает список настроек: без подсказки и строки про окружение.
func (m Model) listHeight() int {
	_, bodyH := m.settingsBox()
	// Под списком — пустая строка и описание выбранной настройки (descArea), над
	// подсказкой клавиш: описание стоит на месте, список не сдвигается.
	h := bodyH - 1 - m.descArea()
	if m.envNoteShown() {
		h--
	}
	return h
}

// settingsLines — строки списка настроек шириной tw: заголовки секций со значками, строки
// «название  значение», под выбранной — поле ввода числа с ошибкой или список вариантов
// (описание — внизу экрана, settingDesc: список при движении не сдвигается),
// под строкой с ошибкой записи — ошибка. a, b — строки выбранной настройки (для прокрутки);
// заголовок секции первой строки секции входит в них.
func (m Model) settingsLines(tw int) (lines []string, a, b int) {
	// Ширина колонки названий — по всей таблице: она не прыгает, когда скрываются длины хеша.
	lw := 0
	for _, e := range settings.Table {
		lw = max(lw, ansi.StringWidth(m.t.SettingLabels[e.Key]))
	}
	lw = min(lw, max(6, tw*55/100))
	sect := settings.Section(-1)
	plain := lipgloss.NewStyle()
	pickLine := -1 // строка выбранного варианта раскрытого списка
	if n := m.set.snap.Failed; n > 0 {
		// Упавшие config get не пропадают молча: число и r — повторить.
		lines = append(lines, faintSt.Render(ansi.Truncate("⚠ "+m.t.ReadFailed(n), tw, "…")), "")
	}
	for i, e := range m.set.rows {
		start := len(lines)
		if e.Section != sect {
			if sect >= 0 {
				lines = append(lines, "")
			}
			sect = e.Section
			lines = append(lines, sectionHead(sectionIcons[e.Section]+" "+m.t.SettingsSections[e.Section], tw))
		}
		sel := i == m.set.cur
		val, def := m.displayValue(e)
		vst := plain
		if def {
			vst = faintSt
		}
		base := plain
		if sel && m.set.mode != setPick {
			// Пока раскрыт список, выделен вариант, а не строка: одно выделение на экране.
			base = selOn
		}
		label := pad(ansi.Truncate(m.t.SettingLabels[e.Key], lw, "…"), lw)
		lines = append(lines, row(base, tw, seg{" " + label + "  ", plain}, seg{val, vst}))
		if sel {
			a = start
			switch m.set.mode {
			case setNumber:
				lines = append(lines, ansi.Truncate("   "+m.t.NumberPrompt+m.set.input.View(), tw, "…"))
				if m.set.inputErr != "" {
					lines = append(lines, wrapIndent(errorSt, "⚠ "+m.set.inputErr, tw)...)
				}
			case setPick:
				cur, labels := 0, []string{}
				for j, v := range pickValues(e) {
					if v == m.set.snap.Effective(e) {
						cur = j
					}
					labels = append(labels, card.CleanLine(v))
				}
				// Прокрутка — к выбранному варианту: список может быть длиннее окна.
				a = len(lines) + m.set.pickCur
				lines = append(lines, choiceLines(labels, cur, m.set.pickCur, tw)...)
				pickLine = a
			}
		}
		if sel && m.set.notice != "" {
			lines = append(lines, wrapIndent(errorSt, "⚠ "+m.set.notice, tw)...)
		}
		if msg := m.set.rowErr[e.Key]; msg != "" {
			lines = append(lines, wrapIndent(errorSt, "⚠ "+msg, tw)...)
		}
		if sel {
			b = len(lines)
			if pickLine >= 0 {
				b = pickLine + 1
			}
		}
	}
	return lines, a, b
}

// descRows — строки описания выбранной настройки внизу экрана.
const descRows = 2

// minListRows — меньше строк списка не бывает ради описания: в маленьком окне
// описание уступает место списку.
const minListRows = 3

// descArea — строки под описание (пустая и descRows); 0, если иначе списку осталось бы
// меньше minListRows.
func (m Model) descArea() int {
	_, bodyH := m.settingsBox()
	h := bodyH - 1
	if m.envNoteShown() {
		h--
	}
	if h-1-descRows < minListRows {
		return 0
	}
	return 1 + descRows
}

// sectionIcons — значки разделов экрана настроек bd.
var sectionIcons = map[settings.Section]string{
	settings.IDs: "#", settings.StatusesTypes: "◐", settings.Creating: "✎", settings.Storage: "▤",
}

// settingDesc — описание выбранной настройки с ключом bd, не длиннее descRows строк.
func (m Model) settingDesc(tw int) []string {
	e, ok := m.set.current()
	if !ok {
		return nil
	}
	// Перенос только по пробелам: ключ bd (create.require-description) не рвётся на дефисе.
	lines := strings.Split(ansi.Wordwrap(m.t.SettingDescs[e.Key]+" · "+e.Key, tw, ""), "\n")
	if len(lines) > descRows {
		lines = lines[:descRows]
		lines[descRows-1] = ansi.Truncate(lines[descRows-1]+" …", tw, "…")
	}
	for i, l := range lines {
		lines[i] = faintSt.Render(l)
	}
	return lines
}

// wrapIndent — текст s с отступом в три колонки, перенесённый по ширине tw, в стиле st.
func wrapIndent(st lipgloss.Style, s string, tw int) []string {
	const indent = "   "
	w := max(1, tw-len(indent))
	var out []string
	for _, l := range strings.Split(ansi.Wrap(s, w, ""), "\n") {
		out = append(out, indent+st.Render(l))
	}
	return out
}

// listEditLines — редактор списка в h строк шириной tw: название и ключ, встроенные
// элементы (только для чтения), свои элементы с курсором, поле добавления и ошибка.
// Прокрутка — от выбранного элемента или поля добавления.
func (m Model) listEditLines(tw, h int) []string {
	e, _ := m.set.current()
	head := []string{boldSt.Render(ansi.Truncate(m.t.SettingLabels[e.Key]+" · "+e.Key, tw, "…")), ""}
	builtin := m.t.ListBuiltin + " " + strings.Join(e.BuiltinItems(m.set.snap), ", ")
	for _, l := range strings.Split(ansi.Wrap(builtin, tw, ""), "\n") {
		head = append(head, faintSt.Render(l))
	}
	head = append(head, m.t.ListCustom)
	var items []string
	focus := 0
	for i, it := range m.set.items {
		st := lipgloss.NewStyle()
		if i == m.set.itemCur && !m.set.adding {
			st = selOn
			focus = len(items)
		}
		items = append(items, row(st, tw, seg{"  " + card.CleanLine(it), lipgloss.NewStyle()}))
	}
	if len(m.set.items) == 0 {
		items = append(items, faintSt.Render("  "+m.t.ListNone))
	}
	if m.set.adding {
		focus = len(items)
		items = append(items, ansi.Truncate("  "+m.t.ListAddPrompt+m.set.input.View(), tw, "…"))
	}
	if m.set.inputErr != "" {
		items = append(items, wrapIndent(errorSt, "⚠ "+m.set.inputErr, tw)...)
		if m.set.adding {
			focus = len(items) - 1
		}
	}
	// Шапка уступает место элементам, если окно низкое: элементы важнее.
	all := append(head, items...)
	focus += len(head)
	off := scrollSpan(0, focus, focus+1, h, len(all))
	return all[off:min(len(all), off+h)]
}
