package app

import (
	"errors"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/nizom333/bdv/internal/card"
	"github.com/nizom333/bdv/internal/i18n"
	"github.com/nizom333/bdv/internal/keymap"
	"github.com/nizom333/bdv/internal/prefs"
	"github.com/nizom333/bdv/internal/theme"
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

// prefItems — настройки интерфейса на странице, по порядку.
var prefItems = []string{"lang", "card", "theme"}

// prefChoice — вариант настройки интерфейса: значение в prefs и подпись.
type prefChoice struct{ value, label string }

// prefChoices — варианты настройки item по порядку списка.
func (m Model) prefChoices(item string) []prefChoice {
	if item == "theme" {
		// Образцы — одной колонкой: после самого длинного названия.
		tw := 0
		for _, th := range theme.All {
			tw = max(tw, ansi.StringWidth(th.Title))
		}
		var out []prefChoice
		for _, th := range theme.All {
			out = append(out, prefChoice{th.Name, pad(th.Title, tw+2) + swatch(th)})
		}
		return out
	}
	if item == "lang" {
		return []prefChoice{
			{"", m.t.LangAuto(langName(m.o.AutoLang))},
			{"en", langName(i18n.EN)},
			{"ru", langName(i18n.RU)},
		}
	}
	return []prefChoice{{prefs.CardRight, m.t.CardRightLabel}, {prefs.CardBottom, m.t.CardBottomLabel}}
}

// langName — название языка на нём самом: так его найдёт и тот, кто не читает текущий.
func langName(l i18n.Lang) string {
	if l == i18n.RU {
		return "Русский"
	}
	return "English"
}

// prefValue — текущее значение настройки item; пустое Card — справа.
func (m Model) prefValue(item string) string {
	switch item {
	case "lang":
		return m.o.Prefs.Lang
	case "theme":
		return theme.Lookup(m.o.Prefs.Theme).Name
	}
	if m.o.Prefs.Card == "" {
		return prefs.CardRight
	}
	return m.o.Prefs.Card
}

// prefLabel — подпись текущего значения настройки item.
func (m Model) prefLabel(item string) string {
	v := m.prefValue(item)
	if item == "theme" {
		return theme.Lookup(v).Title // образцы — только в списке вариантов
	}
	for _, c := range m.prefChoices(item) {
		if c.value == v {
			return c.label
		}
	}
	return v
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
		m.pickKey(layoutKey(msg.String()))
		return nil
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
			item := prefItems[p.cur]
			p.pick, p.pickCur = true, 0
			for i, c := range m.prefChoices(item) {
				if c.value == m.prefValue(item) {
					p.pickCur = i
				}
			}
			return nil
		}
		p.capture = true
	case "u":
		if p.cur < len(prefItems) {
			m.setPref(prefItems[p.cur], "")
			return nil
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
func (m *Model) pickKey(k string) {
	p := &m.set.keys
	item := prefItems[p.cur]
	choices := m.prefChoices(item)
	switch k {
	case "j", "down":
		p.pickCur = min(p.pickCur+1, len(choices)-1)
	case "k", "up":
		p.pickCur = max(p.pickCur-1, 0)
	case "enter", " ", "space":
		p.pick = false
		m.setPref(item, choices[p.pickCur].value)
	case "esc":
		p.pick = false
	}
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

// setPref ставит настройку интерфейса item ("" — по умолчанию) и сохраняет её.
func (m *Model) setPref(item, value string) {
	p := m.o.Prefs
	switch item {
	case "lang":
		p.Lang = value
	case "theme":
		p.Theme = value
		if value == theme.Terminal {
			p.Theme = "" // тема терминала — по умолчанию: в файле не нужна
		}
	default:
		p.Card = value
		if value == prefs.CardRight {
			p.Card = "" // справа — по умолчанию: в файле не нужно
		}
	}
	m.applyPrefs(p)
	if m.o.SavePrefs == nil {
		return
	}
	if err := m.o.SavePrefs(p); err != nil {
		m.set.keys.note = m.t.PrefsSaveFailed(m.configErr(err))
	}
}

// applyPrefs ставит настройки интерфейса p сразу: язык — весь каталог текстов (с
// текущими клавишами) и кеш карточек; место карточки — раскладку.
func (m *Model) applyPrefs(p prefs.Prefs) {
	if theme.Lookup(p.Theme).Name != theme.Lookup(m.o.Prefs.Theme).Name {
		setTheme(theme.Lookup(p.Theme))
		clear(m.renders) // карточки отрисованы прежними цветами
	}
	m.o.Prefs = p
	lang := m.o.AutoLang
	switch p.Lang {
	case "ru":
		lang = i18n.RU
	case "en":
		lang = i18n.EN
	}
	if lang != m.o.Lang {
		m.o.Lang = lang
		m.t = i18n.For(lang).With(m.keys.Render)
		clear(m.renders)
	}
	m.layout()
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
		lw = max(lw, ansi.StringWidth(m.prefName(it))+2)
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
		name := prefIcons[it] + " " + m.prefName(it)
		lines = append(lines, mark("  "+pad(name, lw+2)+accentSt.Render(card.CleanLine(m.prefLabel(it))), i == p.cur && !p.pick))
		if p.pick && i == p.cur {
			for j, c := range m.prefChoices(it) {
				dot := "○ "
				if c.value == m.prefValue(it) {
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

// prefIcons — значки настроек интерфейса.
var prefIcons = map[string]string{"lang": "◎", "card": "▣", "theme": "◑"}

// swatch — образцы цветов темы th: статусы в работе, закрыта, ждёт, P0 и акцент.
func swatch(th theme.Theme) string {
	dot := func(c lipgloss.AdaptiveColor, s string) string {
		return lipgloss.NewStyle().Foreground(c).Render(s)
	}
	return dot(th.Status["in_progress"], "◐") + " " + dot(th.Status["closed"], "✓") + " " +
		dot(th.Status["blocked"], "⊘") + " " + dot(th.P0, "P0") + " " + dot(th.Accent, "◆")
}

// prefName — название настройки интерфейса.
func (m Model) prefName(item string) string {
	switch item {
	case "lang":
		return m.t.PrefLang
	case "theme":
		return m.t.PrefTheme
	}
	return m.t.PrefCard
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
