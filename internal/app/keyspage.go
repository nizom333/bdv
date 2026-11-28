package app

import (
	"errors"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/nizom333/bdv/internal/card"
	"github.com/nizom333/bdv/internal/i18n"
	"github.com/nizom333/bdv/internal/keymap"
)

// --- Страница «bdv» экрана настроек (Tab) ---
//
// Два раздела: «Интерфейс» — язык, где карточка задачи и цвета (internal/prefs,
// internal/theme), и «Клавиши» —
// свои клавиши действий главного экрана (internal/keymap). Всё сохраняется сразу
// в ~/.config/bdv/config.json (Options.SavePrefs, Options.SaveKeys): это локально
// и обратимо, подтверждение y не нужно; u возвращает умолчание. Страница не зависит
// от чтения настроек bd: работает и без базы, и когда bd config не прочитался.
//
// Настройка интерфейса выбирается из списка: Enter раскрывает варианты под строкой,
// j/k выбирают, Enter ставит, Esc — отмена. Клавиша: Enter — ждать новую клавишу.

// keysPage — состояние страницы «bdv». cur — строка курсора: сначала настройки
// интерфейса (prefItems), затем действия keymap.Defs; off — первая видимая строка.
type keysPage struct {
	shown   bool   // на экране настроек открыта эта страница, а не настройки bd
	noDB    bool   // без базы: страницы настроек bd нет, Tab никуда не ведёт
	cur     int    // строка курсора: prefItems, затем keymap.Defs
	capture bool   // ждём новую клавишу для действия строки cur
	pick    bool   // раскрыт список вариантов настройки строки cur
	pickCur int    // выбранный вариант в списке
	off     int    // первая видимая строка списка
	note    string // сообщение под списком: отказ, ошибка записи
}

// pageLen — сколько строк-пунктов на странице: настройки и действия.
func pageLen() int { return len(prefItems) + len(keymap.Defs) }

// keysPageKey — клавиши страницы. Пока ждём клавишу, любое нажатие, кроме Esc, — новая
// клавиша действия; пока раскрыт список — клавиши списка.
func (m *Model) keysPageKey(msg tea.KeyMsg) tea.Cmd {
	p := &m.set.keys
	if p.capture {
		m.captureKey(msg)
		return nil
	}
	if p.pick {
		return m.pickKey(layoutKey(msg.String()))
	}
	p.note = ""
	switch layoutKey(msg.String()) {
	case "j", "down":
		p.cur = min(p.cur+1, pageLen()-1)
	case "k", "up":
		p.cur = max(p.cur-1, 0)
	case "g", "home":
		p.cur = 0
	case "G", "end":
		p.cur = pageLen() - 1
	case "enter", " ", "space":
		if p.cur < len(prefItems) {
			it := prefItems[p.cur]
			p.pick, p.pickCur = true, 0
			for i, c := range it.choices(*m) {
				if c.value == it.get(m.o.Prefs) {
					p.pickCur = i
				}
			}
			return nil
		}
		p.capture = true
	case "u":
		if p.cur < len(prefItems) {
			it := prefItems[p.cur]
			return m.setPref(it, it.def)
		}
		m.applyKeys(m.keys.Reset(keymap.Defs[p.cur-len(prefItems)].Action))
	case "tab":
		p.shown = p.noDB
	case "esc":
		m.closeSettings()
	}
	return nil
}

// pickKey — клавиши раскрытого списка вариантов.
func (m *Model) pickKey(k string) tea.Cmd {
	p := &m.set.keys
	it := prefItems[p.cur]
	choices := it.choices(*m)
	switch k {
	case "j", "down":
		p.pickCur = min(p.pickCur+1, len(choices)-1)
	case "k", "up":
		p.pickCur = max(p.pickCur-1, 0)
	case "enter", " ", "space":
		p.pick = false
		return m.setPref(it, choices[p.pickCur].value)
	case "esc":
		p.pick = false
	}
	return nil
}

// captureKey — новая клавиша действия строки cur.
func (m *Model) captureKey(msg tea.KeyMsg) {
	p := &m.set.keys
	p.capture = false
	k := msg.String()
	if k == "esc" {
		p.note = ""
		return
	}
	a := keymap.Defs[p.cur-len(prefItems)].Action
	// Клавиша — в латинской раскладке: так её проверяет Set, так её и называет отказ.
	k = layoutKey(k)
	next, err := m.keys.Set(a, k)
	var taken keymap.TakenError
	var pin keymap.PinnedError
	switch {
	case errors.As(err, &pin):
		p.note = m.t.KeyPinned(card.CleanLine(pin.Key), m.keyLabel(pin.For))
	case errors.As(err, &taken):
		p.note = m.t.KeyTaken(card.CleanLine(taken.Key), m.keyLabel(taken.By))
	case err != nil:
		p.note = m.t.KeyReserved(card.CleanLine(k))
	default:
		m.applyKeys(next)
	}
}

// applyKeys ставит клавиши km: экран и тексты (каталог с метками {k:…}) — сразу, файл —
// через Options.SaveKeys; ошибка записи — под списком, клавиши в этом запуске всё равно новые.
func (m *Model) applyKeys(km keymap.Map) {
	m.keys = km
	m.t = i18n.For(m.o.Lang).With(km.Render)
	if m.o.SaveKeys == nil {
		return
	}
	if err := m.o.SaveKeys(km.Overrides()); err != nil {
		m.set.keys.note = m.t.KeysSaveFailed(m.configErr(err))
	}
}

// keyLabel — название действия на странице и в отказах.
func (m Model) keyLabel(a keymap.Action) string {
	if l, ok := m.t.KeyLabels[string(a)]; ok {
		return l
	}
	return string(a)
}

// pageLines — строки списка страницы шириной tw и номер строки курсора (для прокрутки):
// заголовки разделов, настройки интерфейса со значком (раскрытая — с вариантами под
// ней), клавиши действий.
func (m Model) pageLines(tw int) (lines []string, curLine int) {
	p := m.set.keys
	lw := 0
	for _, it := range prefItems {
		lw = max(lw, ansi.StringWidth(it.name(m.t))+2)
	}
	for _, d := range keymap.Defs {
		lw = max(lw, ansi.StringWidth(m.keyLabel(d.Action)))
	}
	head := func(s string) string {
		return accentSt.Bold(true).Render(s) + " " + faintSt.Render(strings.Repeat("─", max(0, tw-ansi.StringWidth(s)-1)))
	}
	mark := func(line string, sel bool) string {
		if sel {
			return selOn.Render(fit(ansi.Strip(line), tw))
		}
		return line
	}
	lines = append(lines, head(m.t.SecInterface))
	for i, it := range prefItems {
		if i == p.cur {
			curLine = len(lines)
		}
		name := it.icon + " " + it.name(m.t)
		lines = append(lines, mark("  "+pad(name, lw+2)+it.label(m), i == p.cur && !p.pick))
		if p.pick && i == p.cur {
			for j, c := range it.choices(m) {
				dot := "○ "
				if c.value == it.get(m.o.Prefs) {
					dot = "● "
				}
				lines = append(lines, mark("      "+dot+c.label, j == p.pickCur))
				if j == p.pickCur {
					curLine = len(lines) - 1
				}
			}
		}
	}
	lines = append(lines, "", head(m.t.SecKeys))
	for i, d := range keymap.Defs {
		row := i + len(prefItems)
		key := m.keys.Key(d.Action)
		if row == p.cur && p.capture {
			key = "…"
		}
		line := "  " + pad(m.keyLabel(d.Action), lw+2) + accentSt.Render(card.CleanLine(key))
		if !m.keys.IsDefault(d.Action) {
			line += faintSt.Render("  " + m.t.KeyDefault(d.Key))
		}
		if row == p.cur {
			curLine = len(lines)
		}
		lines = append(lines, mark(line, row == p.cur))
	}
	return lines, curLine
}

// keysPageView — страница в рамке на всё окно: разделы, сообщение и подсказка внизу.
func (m Model) keysPageView() string {
	tw, bodyH := m.settingsBox()
	p := m.set.keys
	rows, cur := m.pageLines(tw)
	// Внизу: пустая строка, сообщение (или где хранится), подсказка.
	listH := max(1, bodyH-3)
	off := scrollSpan(p.off, cur, cur+1, listH, len(rows))
	body := rows[off:min(len(rows), off+listH)]
	for len(body) < listH {
		body = append(body, "")
	}
	note := faintSt.Render(m.t.KeysWhere)
	switch {
	case m.o.KeysErr != nil:
		note = warnSt.Render(m.t.KeysNoSaveBroken)
	case m.o.SaveKeys == nil && m.o.SavePrefs == nil:
		note = warnSt.Render(m.t.KeysNoSaveNoHome)
	}
	if p.note != "" {
		note = warnSt.Render(p.note)
	}
	hint := m.t.KeysHint
	switch {
	case p.capture:
		hint = m.t.KeysCapture
	case p.pick:
		hint = m.t.PickHint
	case p.noDB:
		hint = m.t.KeysHintNoDB
	}
	body = append(body, "", ansi.Truncate(note, tw, "…"), faintSt.Render(ansi.Truncate(hint, tw, "…")))
	padded := make([]string, 0, bodyH)
	for _, l := range body[:min(len(body), bodyH)] {
		padded = append(padded, " "+fit(l, tw)+" ")
	}
	return strings.Join(frame(m.t.KeysTitle, padded, m.width, true), "\n")
}

// keysScroll запоминает прокрутку страницы так, чтобы строка курсора была видна.
func (m *Model) keysScroll() {
	if !m.set.keys.shown || m.height <= 0 {
		return
	}
	tw, bodyH := m.settingsBox()
	rows, cur := m.pageLines(tw)
	p := &m.set.keys
	p.off = scrollSpan(p.off, cur, cur+1, max(1, bodyH-3), len(rows))
}
