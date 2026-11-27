// Package theme — цветовые темы bdv. По умолчанию — Terminal: цвета 256-цветной палитры
// терминала, светлые или тёмные по его фону (lipgloss.AdaptiveColor). Готовые темы
// задают цвета точно (#rrggbb, тоже для светлого и тёмного фона); терминал без true color
// показывает ближайшие. Тема выбирается на странице «Настройки bdv» (prefs.Theme).
package theme

import "github.com/charmbracelet/lipgloss"

// Terminal — имя темы по умолчанию.
const Terminal = "terminal"

// c — цвет для светлого и тёмного фона.
func c(light, dark string) lipgloss.AdaptiveColor {
	return lipgloss.AdaptiveColor{Light: light, Dark: dark}
}

// Theme — все цвета интерфейса.
type Theme struct {
	Name, Title string
	// Accent — заголовки, активная рамка, клавиши; Muted — неактивная рамка и линии.
	Accent, Muted lipgloss.AdaptiveColor
	Error, Warn   lipgloss.AdaptiveColor
	// SelBg/SelFg — выбранная строка в активной панели, SelOff — в неактивной.
	SelBg, SelFg, SelOff lipgloss.AdaptiveColor
	// Status — цвета статусов (open — обычный цвет текста).
	Status map[string]lipgloss.AdaptiveColor
	// P0, P1 — цвета приоритетов P0 и P1 (P2 — обычный, P3–P4 — бледные).
	P0, P1 lipgloss.AdaptiveColor
	// Labels — цвета меток; цвет метки выбирается по хешу её текста.
	Labels []lipgloss.AdaptiveColor
}

// All — темы в порядке списка на странице настроек; первая — по умолчанию.
var All = []Theme{
	{
		Name: Terminal, Title: "Terminal",
		Accent: c("62", "105"), Muted: c("250", "240"),
		Error: c("160", "196"), Warn: c("136", "214"),
		SelBg: c("195", "17"), SelFg: c("235", "255"), SelOff: c("254", "236"),
		Status: map[string]lipgloss.AdaptiveColor{
			"in_progress": c("136", "220"), "blocked": c("160", "196"),
			"deferred": c("30", "44"), "closed": c("28", "77"),
		},
		P0: c("160", "196"), P1: c("166", "208"),
		Labels: []lipgloss.AdaptiveColor{c("25", "75"), c("90", "176"), c("29", "79"), c("130", "215"), c("31", "117"), c("125", "211")},
	},
	{
		Name: "nord", Title: "Nord",
		Accent: c("#5E81AC", "#88C0D0"), Muted: c("#D8DEE9", "#4C566A"),
		Error: c("#BF616A", "#BF616A"), Warn: c("#B5862B", "#EBCB8B"),
		SelBg: c("#E5E9F0", "#3B4252"), SelFg: c("#2E3440", "#ECEFF4"), SelOff: c("#ECEFF4", "#2E3440"),
		Status: map[string]lipgloss.AdaptiveColor{
			"in_progress": c("#B5862B", "#EBCB8B"), "blocked": c("#BF616A", "#BF616A"),
			"deferred": c("#5E81AC", "#81A1C1"), "closed": c("#6A8F4E", "#A3BE8C"),
		},
		P0: c("#BF616A", "#BF616A"), P1: c("#C76B3A", "#D08770"),
		Labels: []lipgloss.AdaptiveColor{c("#5E81AC", "#81A1C1"), c("#8F5E87", "#B48EAD"), c("#4C8C8C", "#8FBCBB"), c("#C76B3A", "#D08770"), c("#3E7FA0", "#88C0D0"), c("#6A8F4E", "#A3BE8C")},
	},
	{
		Name: "gruvbox", Title: "Gruvbox",
		Accent: c("#076678", "#83A598"), Muted: c("#D5C4A1", "#504945"),
		Error: c("#9D0006", "#FB4934"), Warn: c("#B57614", "#FABD2F"),
		SelBg: c("#EBDBB2", "#3C3836"), SelFg: c("#282828", "#FBF1C7"), SelOff: c("#F2E5BC", "#32302F"),
		Status: map[string]lipgloss.AdaptiveColor{
			"in_progress": c("#B57614", "#FABD2F"), "blocked": c("#9D0006", "#FB4934"),
			"deferred": c("#427B58", "#8EC07C"), "closed": c("#79740E", "#B8BB26"),
		},
		P0: c("#9D0006", "#FB4934"), P1: c("#AF3A03", "#FE8019"),
		Labels: []lipgloss.AdaptiveColor{c("#076678", "#83A598"), c("#8F3F71", "#D3869B"), c("#427B58", "#8EC07C"), c("#AF3A03", "#FE8019"), c("#79740E", "#B8BB26"), c("#B57614", "#FABD2F")},
	},
	{
		Name: "solarized", Title: "Solarized",
		Accent: c("#268BD2", "#268BD2"), Muted: c("#EEE8D5", "#586E75"),
		Error: c("#DC322F", "#DC322F"), Warn: c("#B58900", "#B58900"),
		SelBg: c("#EEE8D5", "#073642"), SelFg: c("#073642", "#EEE8D5"), SelOff: c("#FDF6E3", "#002B36"),
		Status: map[string]lipgloss.AdaptiveColor{
			"in_progress": c("#B58900", "#B58900"), "blocked": c("#DC322F", "#DC322F"),
			"deferred": c("#2AA198", "#2AA198"), "closed": c("#859900", "#859900"),
		},
		P0: c("#DC322F", "#DC322F"), P1: c("#CB4B16", "#CB4B16"),
		Labels: []lipgloss.AdaptiveColor{c("#268BD2", "#268BD2"), c("#6C71C4", "#6C71C4"), c("#2AA198", "#2AA198"), c("#CB4B16", "#CB4B16"), c("#D33682", "#D33682"), c("#859900", "#859900")},
	},
	{
		Name: "dracula", Title: "Dracula",
		Accent: c("#7C5CC4", "#BD93F9"), Muted: c("#D6D6E0", "#6272A4"),
		Error: c("#D93A3A", "#FF5555"), Warn: c("#A88A0A", "#F1FA8C"),
		SelBg: c("#ECE6FA", "#44475A"), SelFg: c("#282A36", "#F8F8F2"), SelOff: c("#F4F4F8", "#343746"),
		Status: map[string]lipgloss.AdaptiveColor{
			"in_progress": c("#A88A0A", "#F1FA8C"), "blocked": c("#D93A3A", "#FF5555"),
			"deferred": c("#2A8FA8", "#8BE9FD"), "closed": c("#2E9E4F", "#50FA7B"),
		},
		P0: c("#D93A3A", "#FF5555"), P1: c("#C2711A", "#FFB86C"),
		Labels: []lipgloss.AdaptiveColor{c("#7C5CC4", "#BD93F9"), c("#C2407F", "#FF79C6"), c("#2A8FA8", "#8BE9FD"), c("#C2711A", "#FFB86C"), c("#2E9E4F", "#50FA7B"), c("#A88A0A", "#F1FA8C")},
	},
}

// Lookup — тема по имени; пустое или неизвестное — Terminal.
func Lookup(name string) Theme {
	for _, t := range All {
		if t.Name == name {
			return t
		}
	}
	return All[0]
}
