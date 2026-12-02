package app

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/nizom333/bdv/internal/card"
	"github.com/nizom333/bdv/internal/i18n"
	"github.com/nizom333/bdv/internal/prefs"
	"github.com/nizom333/bdv/internal/theme"
)

// --- Раздел «Интерфейс» страницы «bdv» (keyspage.go): язык, карточка, цвета, колесо ---

// prefChoice — вариант настройки интерфейса: значение и подпись в списке.
type prefChoice struct{ value, label string }

// prefItem — настройка интерфейса: значок и название строки, варианты по порядку
// списка, чтение и запись значения в prefs.Prefs, значение по умолчанию (u; в файл оно
// пишется пустым — setPref). rowLabel — подпись значения в строке, если не подпись
// варианта; note — пометка после неё.
type prefItem struct {
	icon     string
	name     func(t *i18n.Catalog) string
	choices  func(m Model) []prefChoice
	get      func(p prefs.Prefs) string
	set      func(p *prefs.Prefs, v string)
	def      string
	rowLabel func(t *i18n.Catalog, v string) string
	note     func(m Model) string
}

// prefItems — настройки интерфейса на странице, по порядку.
var prefItems = []prefItem{
	{
		icon: "◎", name: func(t *i18n.Catalog) string { return t.PrefLang },
		choices: func(m Model) []prefChoice {
			return []prefChoice{
				{"", m.t.LangAuto(langName(m.o.AutoLang))},
				{"en", langName(i18n.EN)},
				{"ru", langName(i18n.RU)},
			}
		},
		get: func(p prefs.Prefs) string { return p.Lang },
		set: func(p *prefs.Prefs, v string) { p.Lang = v },
		note: func(m Model) string {
			if m.o.LangLocked {
				// BDV_LANG главнее: выбор сохранится, но язык этого запуска — из окружения.
				return m.t.LangLocked
			}
			return ""
		},
	},
	{
		icon: "▣", name: func(t *i18n.Catalog) string { return t.PrefCard },
		choices: func(m Model) []prefChoice {
			return []prefChoice{{prefs.CardRight, m.t.CardRightLabel}, {prefs.CardBottom, m.t.CardBottomLabel}}
		},
		get: func(p prefs.Prefs) string {
			if p.Card == "" {
				return prefs.CardRight
			}
			return p.Card
		},
		set: func(p *prefs.Prefs, v string) { p.Card = v },
		def: prefs.CardRight,
	},
	{
		icon: "◑", name: func(t *i18n.Catalog) string { return t.PrefTheme },
		choices: func(Model) []prefChoice {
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
		},
		get:      func(p prefs.Prefs) string { return theme.Lookup(p.Theme).Name },
		set:      func(p *prefs.Prefs, v string) { p.Theme = v },
		def:      theme.Terminal,
		rowLabel: func(_ *i18n.Catalog, v string) string { return theme.Lookup(v).Title }, // образцы — только в списке
	},
	{
		icon: "↕", name: func(t *i18n.Catalog) string { return t.PrefWheel },
		choices: func(m Model) []prefChoice {
			return []prefChoice{{prefs.WheelSelect, m.t.WheelSelectLabel}, {prefs.WheelScroll, m.t.WheelScrollLabel}}
		},
		get: func(p prefs.Prefs) string {
			if p.Wheel == "" {
				return prefs.WheelSelect
			}
			return p.Wheel
		},
		set: func(p *prefs.Prefs, v string) { p.Wheel = v },
		def: prefs.WheelSelect,
	},
	{
		// Вид подписи приоритета: в списке рядом с названием — как выглядит P1 (строка
		// списка и поле карточки).
		icon: "▮", name: func(t *i18n.Catalog) string { return t.PrefPriority },
		choices: func(m Model) []prefChoice {
			// Название, образец строки списка и образец карточки — тремя колонками.
			w, sw := 0, 0
			for _, f := range prioFormats {
				w = max(w, ansi.StringWidth(prioFormatName(m.t, f)))
				sw = max(sw, ansi.StringWidth(card.PrioText(1, f, m.t, true)))
			}
			var out []prefChoice
			for _, f := range prioFormats {
				short := card.Prio(1, f, m.t, true)
				out = append(out, prefChoice{f, pad(prioFormatName(m.t, f), w+2) + pad(short, sw) +
					faintSt.Render("  ·  ") + card.Prio(1, f, m.t, false)})
			}
			return out
		},
		get:      func(p prefs.Prefs) string { return p.Priority },
		set:      func(p *prefs.Prefs, v string) { p.Priority = v },
		def:      card.PrioCodeWord,
		rowLabel: prioFormatName, // образцы — только в списке
	},
}

// prioText — подпись приоритета p в виде из настроек (card.PrioText): short — для строк
// списков, иначе — для заголовка группы и рамки карточки.
func (m Model) prioText(p int, short bool) string {
	return card.PrioText(p, m.o.Prefs.Priority, m.t, short)
}

// prio — prioText в цвете приоритета.
func (m Model) prio(p int, short bool) string { return card.Prio(p, m.o.Prefs.Priority, m.t, short) }

// prioFormats — виды подписи приоритета в списке настройки, по порядку.
var prioFormats = []string{card.PrioCodeWord, card.PrioWords, card.PrioBars, card.PrioCode}

// prioFormatName — название вида приоритета f; неизвестный — как по умолчанию.
func prioFormatName(t *i18n.Catalog, f string) string {
	switch f {
	case card.PrioWords:
		return t.PrioWordsLabel
	case card.PrioBars:
		return t.PrioBarsLabel
	case card.PrioCode:
		return t.PrioCodeLabel
	}
	return t.PrioCodeWordLabel
}

// label — подпись текущего значения в строке настройки, с пометкой (note) бледно.
func (it prefItem) label(m Model) string {
	v := it.get(m.o.Prefs)
	l := v
	if it.rowLabel != nil {
		l = it.rowLabel(m.t, v)
	} else {
		for _, c := range it.choices(m) {
			if c.value == v {
				l = c.label
			}
		}
	}
	l = accentSt.Render(l)
	if it.note != nil {
		if n := it.note(m); n != "" {
			l += "  " + faintSt.Render(n)
		}
	}
	return l
}

// langName — название языка на нём самом: так его найдёт и тот, кто не читает текущий.
func langName(l i18n.Lang) string {
	if l == i18n.RU {
		return "Русский"
	}
	return "English"
}

// swatch — образцы цветов темы th: статусы в работе, закрыта, ждёт, P0 и акцент.
func swatch(th theme.Theme) string {
	dot := func(c lipgloss.AdaptiveColor, s string) string {
		return lipgloss.NewStyle().Foreground(c).Render(s)
	}
	return dot(th.Status["in_progress"], "◐") + " " + dot(th.Status["closed"], "✓") + " " +
		dot(th.Status["blocked"], "⊘") + " " + dot(th.P0, "P0") + " " + dot(th.Accent, "◆")
}

// setPref ставит настройку it в значение v и сохраняет настройки интерфейса.
func (m *Model) setPref(it prefItem, v string) tea.Cmd {
	p := m.o.Prefs
	if v == it.def {
		v = "" // значение по умолчанию в файле не нужно
	}
	it.set(&p, v)
	cmd := m.applyPrefs(p)
	if m.o.SavePrefs != nil {
		if err := m.o.SavePrefs(p); err != nil {
			m.set.keys.note = m.t.PrefsSaveFailed(m.configErr(err))
		}
	}
	return cmd
}

// applyPrefs ставит настройки интерфейса p сразу: цвета, язык (весь каталог с текущими
// клавишами, кеш карточек, записи Памяти и Шаблонов перечитываются с новыми подписями;
// BDV_LANG главнее — тогда язык не меняется) и место карточки.
func (m *Model) applyPrefs(p prefs.Prefs) tea.Cmd {
	if theme.Lookup(p.Theme).Name != theme.Lookup(m.o.Prefs.Theme).Name {
		setTheme(theme.Lookup(p.Theme))
		clear(m.renders) // карточки отрисованы прежними цветами
	}
	if p.Priority != m.o.Prefs.Priority {
		clear(m.renders) // карточки с прежней подписью приоритета
	}
	m.o.Prefs = p
	var cmd tea.Cmd
	if lang := m.prefLang(p); lang != m.o.Lang {
		m.o.Lang = lang
		m.t = i18n.For(lang).With(m.keys.Render)
		clear(m.renders)
		for _, t := range []tab{tabMemory, tabTemplates} {
			if m.lazyOf(t).loaded {
				cmd = tea.Batch(cmd, m.loadTab(t))
			}
		}
	}
	m.layout()
	return cmd
}

// prefLang — язык интерфейса для настроек p: BDV_LANG (LangLocked) — язык запуска,
// иначе ui.lang, иначе язык системы.
func (m Model) prefLang(p prefs.Prefs) i18n.Lang {
	if m.o.LangLocked {
		return m.o.Lang
	}
	switch p.Lang {
	case "ru":
		return i18n.RU
	case "en":
		return i18n.EN
	}
	return m.o.AutoLang
}
