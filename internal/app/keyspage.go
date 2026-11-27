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

// --- Страница «Клавиши bdv» экрана настроек (Tab) ---
//
// Свои клавиши действий главного экрана (internal/keymap). Enter — ждать новую клавишу,
// следующее нажатие сохраняется сразу в ~/.config/bdv/config.json (Options.SaveKeys):
// это локально и обратимо, подтверждение y не нужно. u — вернуть умолчание. Страница
// не зависит от чтения настроек bd: работает и без базы, и когда bd config не прочитался.

// keysPage — состояние страницы «Клавиши bdv». cur и off — как у страницы настроек bd
// (settingsState): строка курсора и первая видимая строка.
type keysPage struct {
	shown   bool   // на экране настроек открыта эта страница, а не настройки bd
	noDB    bool   // без базы: страницы настроек bd нет, Tab никуда не ведёт
	cur     int    // строка курсора: индекс в keymap.Defs
	capture bool   // ждём новую клавишу для действия строки cur
	off     int    // первая видимая строка списка
	note    string // сообщение под списком: отказ, ошибка записи
}

// keysPageKey — клавиши страницы. Пока ждём клавишу, любое нажатие, кроме Esc, — новая
// клавиша действия.
func (m *Model) keysPageKey(msg tea.KeyMsg) tea.Cmd {
	p := &m.set.keys
	a := keymap.Defs[p.cur].Action
	if p.capture {
		p.capture = false
		k := msg.String()
		if k == "esc" {
			p.note = ""
			return nil
		}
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
		return nil
	}
	p.note = ""
	switch layoutKey(msg.String()) {
	case "j", "down":
		p.cur = min(p.cur+1, len(keymap.Defs)-1)
	case "k", "up":
		p.cur = max(p.cur-1, 0)
	case "g", "home":
		p.cur = 0
	case "G", "end":
		p.cur = len(keymap.Defs) - 1
	case "enter", " ", "space":
		p.capture = true
	case "u":
		m.applyKeys(m.keys.Reset(a))
	case "tab":
		p.shown = p.noDB
	case "esc":
		m.closeSettings()
	}
	return nil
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
		m.set.keys.note = m.t.KeysSaveFailed(card.CleanLine(firstLine(err)))
	}
}

// keyLabel — название действия на странице и в отказах.
func (m Model) keyLabel(a keymap.Action) string {
	if l, ok := m.t.KeyLabels[string(a)]; ok {
		return l
	}
	return string(a)
}

// keysPageView — страница в рамке на всё окно: действия с клавишами, сообщение и
// подсказка клавиш внизу.
func (m Model) keysPageView() string {
	tw, bodyH := m.settingsBox()
	p := m.set.keys
	lw := 0
	for _, d := range keymap.Defs {
		lw = max(lw, ansi.StringWidth(m.keyLabel(d.Action)))
	}
	var rows []string
	for i, d := range keymap.Defs {
		key := m.keys.Key(d.Action)
		if i == p.cur && p.capture {
			key = "…"
		}
		line := "  " + pad(m.keyLabel(d.Action), lw+2) + accentSt.Render(card.CleanLine(key))
		if !m.keys.IsDefault(d.Action) {
			line += faintSt.Render("  " + m.t.KeyDefault(d.Key))
		}
		if i == p.cur {
			line = selOn.Render(fit(ansi.Strip(line), tw))
		}
		rows = append(rows, line)
	}
	// Внизу: пустая строка, сообщение (или где хранится), подсказка.
	listH := max(1, bodyH-3)
	off := scrollSpan(p.off, p.cur, p.cur+1, listH, len(rows))
	body := rows[off:min(len(rows), off+listH)]
	for len(body) < listH {
		body = append(body, "")
	}
	note := faintSt.Render(m.t.KeysWhere)
	switch {
	case m.o.KeysErr != nil:
		note = warnSt.Render(m.t.KeysNoSaveBroken)
	case m.o.SaveKeys == nil:
		note = warnSt.Render(m.t.KeysNoSaveNoHome)
	}
	if p.note != "" {
		note = warnSt.Render(p.note)
	}
	hint := m.t.KeysHint
	if p.noDB {
		hint = m.t.KeysHintNoDB
	}
	if p.capture {
		hint = m.t.KeysCapture
	}
	body = append(body, "", ansi.Truncate(note, tw, "…"), faintSt.Render(ansi.Truncate(hint, tw, "…")))
	padded := make([]string, 0, bodyH)
	for _, l := range body[:min(len(body), bodyH)] {
		padded = append(padded, " "+fit(l, tw)+" ")
	}
	return strings.Join(frame(m.t.KeysTitle, padded, m.width, true), "\n")
}

// keysScroll запоминает прокрутку страницы так, чтобы выбранная строка была видна.
func (m *Model) keysScroll() {
	if !m.set.keys.shown || m.height <= 0 {
		return
	}
	_, bodyH := m.settingsBox()
	p := &m.set.keys
	p.off = scrollSpan(p.off, p.cur, p.cur+1, max(1, bodyH-3), len(keymap.Defs))
}
