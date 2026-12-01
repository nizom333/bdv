package app

import (
	"strconv"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/nizom333/bdv/internal/agent"
	"github.com/nizom333/bdv/internal/card"
	"github.com/nizom333/bdv/internal/i18n"
)

// --- Настройки агента: s в окне отправки ---
//
// Пункты: раздел «Команды» (cmdTable: шаблоны по умолчанию и для эпиков, правило
// прогресса новых сессий), дальше — аккаунты (со скрытыми) под заголовком. Всё
// сохраняется сразу в настройки bdv; Esc возвращает к списку сессий, он собирается
// заново: имена и скрытие уже новые.

// editKind — что правится в поле ввода окна.
type editKind int

const (
	editSend    editKind = iota // шаблон на эту отправку (e)
	editDefault                 // шаблон по умолчанию (настройки)
	editSpec                    // шаблон для эпиков (настройки)
	editName                    // имя аккаунта (настройки)
)

// agentSettings — экран настроек в окне агента.
type agentSettings struct {
	open    bool
	cur     int             // < cmdItems — пункт cmdTable, дальше — аккаунты
	off     int             // прокрутка строк
	accs    []agent.Account // все аккаунты, со скрытыми
	editAcc agent.Account   // аккаунт, имя которого правится
}

// stateW — ширина колонки «показан/скрыт» в настройках.
const stateW = 8

// cmdItem — пункт раздела «Команды» над аккаунтами: подпись, значение, подсказка и что
// делают Enter и Space. Новый пункт — новая строка cmdTable, остальное окно берёт оттуда.
type cmdItem struct {
	label func(t *i18n.Catalog) string
	value func(m Model) string
	hint  func(t *i18n.Catalog) string
	enter func(m *Model) tea.Cmd
	space func(m *Model) // nil — Space ничего не делает
}

// cmdTable — пункты раздела «Команды» по порядку.
var cmdTable = [...]cmdItem{
	{
		label: func(t *i18n.Catalog) string { return t.AgentDefaultTemplate },
		value: func(m Model) string { return m.o.Agents.Config().Template() },
		hint:  func(t *i18n.Catalog) string { return t.AgentTemplateHint },
		enter: func(m *Model) tea.Cmd { return m.startEdit(editDefault, m.o.Agents.Config().Template()) },
	},
	{
		label: func(t *i18n.Catalog) string { return t.AgentSpecTemplate },
		value: func(m Model) string { return m.o.Agents.Config().SpecTemplate() },
		hint:  func(t *i18n.Catalog) string { return t.AgentTemplateHint },
		enter: func(m *Model) tea.Cmd { return m.startEdit(editSpec, m.o.Agents.Config().SpecTemplate()) },
	},
	{ // правило прогресса новых сессий (agent.Config.NoProgress)
		label: func(t *i18n.Catalog) string { return t.AgentProgress },
		value: func(m Model) string { return m.onOff(!m.o.Agents.Config().NoProgress) },
		hint:  func(t *i18n.Catalog) string { return t.AgentProgressHint },
		enter: func(m *Model) tea.Cmd { m.toggleProgress(); return nil },
		space: (*Model).toggleProgress,
	},
}

// cmdItems — число пунктов раздела «Команды».
const cmdItems = len(cmdTable)

// Строки списка настроек: разделитель «Команды», его пункты, разделитель «Аккаунты»,
// аккаунты.

// lines — число строк списка настроек.
func (s agentSettings) lines() int { return 2 + cmdItems + len(s.accs) }

// rowOfItem — строка списка пункта i.
func rowOfItem(i int) int {
	if i < cmdItems {
		return i + 1
	}
	return i + 2
}

// itemOfRow — пункт строки списка; -1 — разделитель или мимо.
func (s agentSettings) itemOfRow(r int) int {
	switch {
	case r >= 1 && r <= cmdItems:
		return r - 1
	case r >= cmdItems+2 && r-2 < cmdItems+len(s.accs):
		return r - 2
	}
	return -1
}

// acc — аккаунт пункта i (i ≥ cmdItems).
func (s agentSettings) acc(i int) agent.Account { return s.accs[i-cmdItems] }

// openAgentSettings — s в окне: экран настроек с курсором на шаблоне.
func (m *Model) openAgentSettings() {
	m.ag.conf = agentSettings{open: true, accs: m.o.Agents.AllAccounts()}
	m.ag.note = ""
}

// closeAgentSettings — назад к списку сессий. Старый список выбрасывается сразу: по
// строкам скрытого или переименованного аккаунта нельзя отправить, пока идёт новый.
func (m *Model) closeAgentSettings() tea.Cmd {
	m.ag.conf = agentSettings{}
	m.ag.note = ""
	m.ag.accs = m.o.Agents.Accounts()
	m.ag.list = agent.Listing{}
	m.ag.moved = false
	return m.reloadAgents()
}

// agentSettingsKey — клавиши экрана настроек (поле ввода обрабатывает agentEditKey).
func (m *Model) agentSettingsKey(k string) tea.Cmd {
	c := &m.ag.conf
	n := cmdItems + len(c.accs)
	switch k {
	case "esc", "q":
		return m.closeAgentSettings()
	case "?":
		m.openHelp("agent")
		return nil
	case "j", "down":
		c.cur = min(n-1, c.cur+1)
	case "k", "up":
		c.cur = max(0, c.cur-1)
	case "g", "home":
		c.cur = 0
	case "G", "end":
		c.cur = n - 1
	case "enter":
		if c.cur < cmdItems {
			return cmdTable[c.cur].enter(m)
		}
		c.editAcc = c.acc(c.cur)
		return m.startEdit(editName, m.accName(c.editAcc))
	case " ":
		switch {
		case c.cur >= cmdItems:
			m.toggleAccount(c.acc(c.cur))
		case cmdTable[c.cur].space != nil:
			cmdTable[c.cur].space(m)
		}
		return nil
	default:
		return nil
	}
	m.ag.note = ""
	m.agentSettingsScroll()
	return nil
}

// agentSettingsScroll держит строку курсора настроек в видимой части.
func (m *Model) agentSettingsScroll() {
	c := &m.ag.conf
	_, h := m.agentBox()
	r := rowOfItem(c.cur)
	if c.cur == 0 || c.cur == cmdItems {
		r-- // первый пункт секции — вместе с её разделителем
	}
	if r < c.off {
		c.off = r
	}
	if rr := rowOfItem(c.cur); rr >= c.off+h {
		c.off = rr - h + 1
	}
	c.off = max(0, min(c.off, c.lines()-h))
}

// startEdit открывает поле ввода окна со значением v.
func (m *Model) startEdit(k editKind, v string) tea.Cmd {
	m.ag.editing, m.ag.edit, m.ag.note = true, k, ""
	m.ag.input.SetValue(v)
	m.ag.input.CursorEnd()
	return m.ag.input.Focus()
}

// toggleProgress включает или выключает правило прогресса новых сессий задач.
func (m *Model) toggleProgress() {
	cfg := m.o.Agents.Config()
	cfg.NoProgress = !cfg.NoProgress
	if err := m.o.Agents.SaveConfig(cfg); err != nil {
		m.ag.note = m.configFailed(err)
		return
	}
	m.ag.note = m.t.AgentSaved
}

// toggleAccount скрывает или показывает аккаунт; последний видимый не скрывается:
// без аккаунтов окну нечего показать.
func (m *Model) toggleAccount(a agent.Account) {
	if !a.Hidden {
		visible := 0
		for _, x := range m.ag.conf.accs {
			if !x.Hidden {
				visible++
			}
		}
		if visible <= 1 {
			m.ag.note = warn(m.t.AgentLastAccount)
			return
		}
	}
	m.saveAccount(a, a.Name, !a.Hidden)
}

// shownName — имя, которое покажет окно, если сохранить name для a: пустое — имя по
// папке, у основного — его слово на языке интерфейса.
func (m Model) shownName(a agent.Account, name string) string {
	switch {
	case name != "":
		return card.CleanLine(name)
	case a.Main:
		return m.t.AgentMainAccount
	}
	return card.CleanLine(agent.FolderName(a.Dir))
}

// saveAccount записывает имя и скрытие аккаунта и перечитывает список настроек; ok —
// записано. Имя основного по умолчанию — "" (своё слово на языке интерфейса), а не
// перевод. Показанное имя не повторяет имя другого аккаунта (в том числе после сброса
// к имени папки): иначе в окне не различить, куда уходит команда.
func (m *Model) saveAccount(a agent.Account, name string, hidden bool) bool {
	if a.Main && name == m.t.AgentMainAccount {
		name = ""
	}
	shown := m.shownName(a, name)
	for _, x := range m.ag.conf.accs {
		if x.Dir != a.Dir && m.accName(x) == shown {
			m.ag.note = warn(m.t.AgentNameTaken(shown))
			return false
		}
	}
	if err := m.o.Agents.SetAccount(agent.AccountConf{Dir: a.Dir, Name: name, Hidden: hidden}); err != nil {
		m.ag.note = m.configFailed(err)
		return false
	}
	m.ag.conf.accs = m.o.Agents.AllAccounts()
	m.ag.note = m.t.AgentSaved
	return true
}

// saveDefaultTemplate проверяет и сохраняет шаблон по умолчанию (spec — для эпиков);
// ok — сохранён. Пустой — шаблон bdv. Шаблон с «-» или управляющими символами не
// сохраняется: он не ушёл бы ни в одну сессию. Окно открыто для задачи того же
// вида — её команда сразу по новому шаблону.
func (m *Model) saveDefaultTemplate(v string, spec bool) bool {
	if v == "" {
		v = agent.DefaultTemplate(spec)
	}
	if agent.CheckText(v) != nil {
		m.ag.note = warn(m.t.AgentUnsafe)
		return false
	}
	cfg := m.o.Agents.Config()
	if spec {
		cfg.SpecCommand = v
	} else {
		cfg.Command = v
	}
	if err := m.o.Agents.SaveConfig(cfg); err != nil {
		m.ag.note = m.configFailed(err)
		return false
	}
	if spec == m.ag.epic {
		m.ag.tpl = v
	}
	return true
}

// applyEdit — Enter в поле ввода настроек: сохранить шаблон или имя; ok — сохранено.
func (m *Model) applyEdit(v string) bool {
	switch m.ag.edit {
	case editDefault, editSpec:
		if !m.saveDefaultTemplate(v, m.ag.edit == editSpec) {
			return false
		}
		m.ag.note = m.t.AgentSaved
	case editName:
		return m.saveAccount(m.ag.conf.editAcc, v, m.ag.conf.editAcc.Hidden)
	}
	return true
}

// configFailed — предупреждение о файле настроек bdv.
func (m Model) configFailed(err error) string {
	return warn(m.t.AgentConfigFailed(m.configErr(err)))
}

// warn — предупреждение красным с ⚠.
func warn(s string) string { return errorSt.Render("⚠ " + s) }

// agentSettingsLines — тело окна настроек: файл настроек, видимые h строк списка
// (с разделителями секций), разделитель, подсказка (при правке — поле ввода) и клавиши.
// iw — ширина внутри рамки, tw — ширина текста с отступом.
func (m Model) agentSettingsLines(iw, tw, h int, air bool) []string {
	c := m.ag.conf
	nw := m.settingsNameW()
	plain := lipgloss.NewStyle()
	item := func(i int, segs ...seg) string {
		cur := "   "
		if i == c.cur {
			cur = " ▸ "
		}
		base := rowBase(i == c.cur, true)
		if i >= cmdItems && c.acc(i).Hidden && i != c.cur {
			base = base.Faint(true)
		}
		return row(base, iw, append([]seg{{cur, plain}}, segs...)...)
	}
	// Правка — прямо в строке: значение (или имя) заменяет поле ввода.
	val := func(i int, v string, st lipgloss.Style) seg {
		if m.ag.editing && i == c.cur {
			in := m.ag.input
			in.Width = max(1, tw-nw-4) // длинный шаблон прокручивается, курсор виден
			return seg{in.View(), plain}
		}
		return seg{v, st}
	}
	all := []string{sep(m.t.AgentCommandsSection)}
	for i, it := range cmdTable {
		all = append(all, item(i, seg{pad(it.label(m.t), nw) + "  ", faintSt}, val(i, card.CleanLine(it.value(m)), boldSt)))
	}
	all = append(all, sep(m.t.AgentAccounts))
	for i, a := range c.accs {
		it := cmdItems + i
		state := m.t.AgentShown
		if a.Hidden {
			state = m.t.AgentHiddenState
		}
		name := val(it, fit(m.accName(a), nw)+"  ", plain)
		if m.ag.editing && it == c.cur {
			name.text += "  "
		}
		all = append(all, item(it, name, seg{fit(state, stateW) + "  " + m.tildePath(a.Dir), faintSt}))
	}
	body := []string{indent + fit(faintSt.Render(m.t.AgentSettingsFile(m.tildePath(m.o.Agents.ConfigPath()))), tw)}
	for i := c.off; i < len(all) && i < c.off+h; i++ {
		body = append(body, all[i])
	}
	hint, keys := m.agentSettingsHint(), m.t.AgentSettingsKeys
	if m.ag.editing {
		keys = m.t.AgentSaveKeys
	}
	body = append(body, sep(""), indent+fit(hint, tw))
	if air {
		body = append(body, "") // подсказка и клавиши не слипаются
	}
	return append(body, indent+keyLine(keys, tw))
}

// settingsNameW — ширина колонки имени в настройках.
func (m Model) settingsNameW() int {
	w := 0
	for _, it := range cmdTable {
		w = max(w, ansi.StringWidth(it.label(m.t)))
	}
	for _, a := range m.ag.conf.accs {
		w = max(w, ansi.StringWidth(m.accName(a)))
	}
	return min(w, 24)
}

// settingsWidth — ширина текста окна настроек (без рамки) по содержимому.
func (m Model) settingsWidth() int {
	nw := m.settingsNameW()
	want := len(indent) + ansi.StringWidth(m.t.AgentSettingsFile(m.tildePath(m.o.Agents.ConfigPath()))) + padR
	for _, it := range cmdTable {
		want = max(want, len(indent)+nw+2+ansi.StringWidth(it.value(m))+padR)
	}
	for _, a := range m.ag.conf.accs {
		want = max(want, len(indent)+nw+2+stateW+2+ansi.StringWidth(m.tildePath(a.Dir))+padR)
	}
	return max(52, min(want, 90))
}

// agentSettingsHint — строка подсказки под настройками.
func (m Model) agentSettingsHint() string {
	switch {
	case m.ag.note != "":
		return m.ag.note
	case m.ag.conf.cur < cmdItems:
		return faintSt.Render(cmdTable[m.ag.conf.cur].hint(m.t))
	case m.ag.editing:
		return faintSt.Render(m.t.AgentNameHint)
	}
	return faintSt.Render(m.t.AgentAccountHint)
}

// settingsClick — клик по строке r списка настроек: выбрать, по выбранной — Enter.
func (m *Model) settingsClick(r int) tea.Cmd {
	c := &m.ag.conf
	i := c.itemOfRow(c.off + r)
	if i < 0 {
		return nil
	}
	if m.secondClick("set:" + strconv.Itoa(i)) {
		return m.agentSettingsKey("enter")
	}
	c.cur, m.ag.note = i, ""
	return nil
}

// onOff — «вкл» или «выкл» на языке интерфейса.
func (m Model) onOff(on bool) string {
	if on {
		return m.t.AgentOn
	}
	return m.t.AgentOff
}
