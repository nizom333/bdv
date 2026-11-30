package app

import (
	"io"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/nizom333/bdv/internal/agent"
	"github.com/nizom333/bdv/internal/card"
	"github.com/nizom333/bdv/internal/keymap"
	"github.com/nizom333/bdv/internal/prefs"
	"github.com/nizom333/bdv/internal/tree"
)

// handleKey — обработка клавиш по состоянию экрана.
// Порядок: открытое поверх экрана (overlay), справка, режим ввода, глобальные клавиши,
// затем клавиши панели в фокусе.
func (m *Model) handleKey(msg tea.KeyMsg) tea.Cmd {
	m.wheeled = false // клавиша возвращает список к выбору (scrollTree)
	m.clicked = ""    // клик после клавиши — снова первый
	// Открытое поверх экрана (overlay.go) забирает все клавиши, кроме Ctrl+C; клавиши
	// дерева не действуют. Поверх окон очереди и агента бывает справка.
	if o := m.overlay(); o != noOverlay {
		if msg.String() == "ctrl+c" {
			return m.quit()
		}
		if m.help && (o == ovQueue || o == ovAgent) {
			m.helpKey(layoutKey(msg.String()))
			return nil
		}
		switch o {
		case ovComment:
			return m.commentKey(msg) // склеенные руны — тоже текст
		case ovGroup:
			return m.groupPromptKey(msg)
		case ovSettings:
			return m.settingsKey(msg)
		case ovQueue:
			return m.queueKey(msg)
		case ovAgent:
			return m.agentKey(msg)
		case ovStatusWin:
			return m.statusWinKey(msg)
		case ovBlocked:
			return m.blockedKey(msg)
		}
	}
	if msg.Type == tea.KeyRunes && len(msg.Runes) > 1 && !m.typing {
		if msg.Paste {
			// Вставленный текст вне ввода — не команды.
			return nil
		}
		return m.splitRunes(msg)
	}
	k := msg.String()
	if k == "ctrl+c" {
		return m.quit()
	}
	if !m.typing {
		// Строка поиска — текст; остальное — клавиши в любой раскладке (layout.go).
		k = layoutKey(k)
	}
	if m.forest == nil {
		// Экран загрузки, ошибки первой загрузки или bd init (init.go).
		return m.startKey(k)
	}
	if m.help {
		m.helpKey(k)
		return nil
	}
	if m.typing {
		return m.searchKey(msg)
	}
	sessions := m.tab == tabSessions && m.o.Agents != nil
	if sessions && (m.sessConfirm != "" || slices.Contains(keymap.SessionsTabKeys, k)) {
		// Ответ на «остановить?» (y как есть, что бы ни было отдано клавише y), c
		// (команда сессии) и x (остановить) — клавиши самой вкладки, они не меняются.
		if cmd, ok := m.sessKey(k); ok {
			return cmd
		}
	}
	// Свои клавиши (internal/keymap): нажатая клавиша действия — в клавишу по
	// умолчанию, её понимают проверки ниже; у прежней клавиши переназначенного действия
	// дела нет.
	if dk, ok := m.keys.Resolve(k); ok {
		k = dk
	} else {
		return nil
	}
	if sessions && (k == "o" || k == "enter") {
		// o — действие open_session (своя клавиша), Enter — как есть.
		if cmd, ok := m.sessKey(k); ok {
			return cmd
		}
	}
	if cmd, ok := m.markKey(k); ok {
		// v и Shift+↑↓ — отметка задач во вкладках из леса (groups.go).
		return cmd
	}
	if !m.tabKeyAllowed(k) {
		// R, p, e — только в Tasks; c и / — во вкладках из леса (tabs.go).
		return nil
	}
	switch k {
	case "[":
		return m.switchTab(-1)
	case "]":
		return m.switchTab(1)
	case "q":
		return m.quit()
	case "?":
		ctx := ""
		if m.tab == tabSessions {
			ctx = "sessions"
		}
		m.openHelp(ctx)
		return nil
	case "/":
		m.startSearch()
		return nil
	case "r":
		if m.tab.lazy() {
			// Ленивая вкладка перечитывает только свои данные: список задач обновит опрос.
			return m.loadTab(m.tab)
		}
		m.forgetDetailErrors()
		// Заодно Память и Шаблоны: появившиеся записи открывают их вкладки.
		return tea.Batch(m.reload(), m.ensureDetail(), m.ensureSessionLive(m.selected), m.loadExtras())
	case "y", "Y", "D", "M", "C":
		return m.copySelected(rune(k[0]))
	case "S":
		return m.toggleMouse()
	case "z":
		// Карточка скрыта — дерево на весь экран; Enter открывает её, Esc назад (narrow).
		// Уже 80 колонок она и так скрыта: переключать нечего.
		if m.width < 80 {
			return nil
		}
		m.hideCard = !m.hideCard
		m.focus = focusTree
		m.layout()
		return nil
	case "m":
		return m.openComment()
	case "t", "T":
		if !m.tab.issues() {
			return nil
		}
		return m.openGroupPrompt(k == "T")
	case "a":
		if name, ok := tree.ParseLabelGroupKey(m.selected); ok && m.tab == tabSpecs {
			// Группу некуда отправить одной командой: a — её очередь.
			return m.openQueue(tree.GroupSet, name)
		}
		return m.openAgent()
	case "A":
		return m.quickLaunch()
	case "o":
		if cmd, ok := m.openLaunched(); ok {
			return cmd
		}
	case "s":
		return m.openSettings()
	case "c":
		m.opts.ShowClosed = !m.opts.ShowClosed
		return m.rebuild()
	case "f":
		return m.openStatusWin()
	case "e":
		m.opts.ShowEvents = !m.opts.ShowEvents
		return m.rebuild()
	case "p":
		m.opts.GroupByPriority = !m.opts.GroupByPriority
		return m.rebuild()
	case "R":
		m.opts.ReadyOnly = !m.opts.ReadyOnly
		return m.rebuild()
	case "tab":
		if m.focus == focusTree {
			m.focus = focusDetail
		} else {
			m.focus = focusTree
		}
		return nil
	case "esc":
		return m.escape()
	case "1", "2", "3", "4", "5", "6", "7", "8", "9":
		return m.jump(int(k[0] - '0'))
	}
	if m.focus == focusDetail {
		m.detailKey(k)
		return nil
	}
	if k == "enter" && m.narrow() {
		// В узком режиме Enter открывает карточку; раскрытие — через l/h/space.
		if m.selected != "" {
			m.focus = focusDetail
		}
		return nil
	}
	return m.treeKey(k)
}

// splitRunes разбирает склеенные руны на отдельные нажатия по порядку.
// Bubble Tea v1 отдаёт руны одного чтения одним KeyMsg («jjj» при быстром наборе,
// автоповторе или tmux send-keys), и msg.String() не совпал бы ни с одной клавишей.
// Каждая руна идёт через handleKey: если посреди пачки включился поиск («/кон»),
// остаток уходит в строку ввода, как при наборе по одной.
func (m *Model) splitRunes(msg tea.KeyMsg) tea.Cmd {
	var cmds []tea.Cmd
	for _, r := range msg.Runes {
		if m.ctx.Err() != nil {
			// После q остальные руны не нужны: программа завершается.
			break
		}
		cmds = append(cmds, m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}, Alt: msg.Alt}))
	}
	return tea.Batch(cmds...)
}

// Что копируют клавиши y, Y, D, M и C.
const (
	copyID      = 'y'
	copyTitle   = 'Y'
	copyDesc    = 'D'
	copyCard    = 'M'
	copyCommand = 'C' // команда агенту, как её отправило бы окно агента (a)
)

// copySelected копирует из выбранной задачи то, что задаёт what (copyID…copyCard),
// и показывает тост на toastFor: что скопировано или ошибку. Текст bd идёт как есть,
// без управляющих символов (card.Clean; заголовок — одной строкой, card.CleanLine);
// описание — исходный markdown из списка.
// Заголовок группы, пустой выбор, пустой заголовок или описание — «нечего копировать».
func (m *Model) copySelected(what rune) tea.Cmd {
	iss := m.selectedIssue()
	text, done := "", ""
	if iss != nil {
		switch what {
		case copyID:
			text, done = card.Clean(iss.ID), m.t.Copied(card.CleanLine(iss.ID))
		case copyTitle:
			// Заголовок — одна строка, как в дереве и карточке.
			text, done = card.CleanLine(iss.Title), m.t.CopiedTitle
		case copyDesc:
			text, done = card.Clean(iss.Description), m.t.CopiedDesc
		case copyCard:
			text, done = card.Markdown(iss), m.t.CopiedCard
		case copyCommand:
			text = m.agentCommand(iss)
			if agent.CheckText(text) != nil {
				// Управляющие символы из шаблона в буфер не идут: их вставили бы в терминал.
				text = ""
			}
			done = m.t.CopiedCommand(card.CleanLine(text))
		}
	}
	switch {
	case strings.TrimSpace(text) == "":
		m.toast = m.t.NothingToCopy
	default:
		if err := m.o.Copy(text); err != nil {
			m.toast = m.t.CopyFailed(card.CleanLine(err.Error()))
		} else {
			m.toast = done
		}
	}
	m.toastSeq++
	return m.o.After(toastFor, toastClearMsg{seq: m.toastSeq})
}

// Последовательности alternate scroll (DECSET 1007): при нём терминал в alt screen
// превращает колесо в ↑/↓, если мышь не перехвачена. В Bubble Tea v1 команд для них нет.
const (
	AltScrollOn  = "\x1b[?1007h"
	altScrollOff = "\x1b[?1007l"
)

// toggleMouse — клавиша S: выключает перехват мыши терминалом, чтобы работало обычное
// выделение текста, и включает обратно. Bubble Tea v1 переключает режим командой.
// Вместе с перехватом выключается alternate scroll: иначе колесо пришло бы стрелками
// и двигало курсор дерева. Включается он обратно, только если его выключили здесь.
func (m *Model) toggleMouse() tea.Cmd {
	m.mouseOff = !m.mouseOff
	if m.mouseOff {
		m.altScrollOff = true
		return tea.Batch(tea.DisableMouse, m.termCmd(altScrollOff))
	}
	cmds := []tea.Cmd{tea.EnableMouseCellMotion}
	if m.altScrollOff {
		m.altScrollOff = false
		cmds = append(cmds, m.termCmd(AltScrollOn))
	}
	return tea.Batch(cmds...)
}

// termCmd пишет сырую последовательность seq в терминал (Options.Term). Кадр Bubble
// Tea пишется одним Write, короткая последовательность между кадрами его не рвёт.
func (m Model) termCmd(seq string) tea.Cmd {
	w := m.o.Term
	return func() tea.Msg {
		_, _ = io.WriteString(w, seq)
		return nil
	}
}

// helpKey — клавиши справки. Если она не влезает, j/k/PgUp/PgDn прокручивают её;
// любая другая клавиша закрывает справку и дальше не идёт.
func (m *Model) helpKey(k string) {
	_, page, maxOff := m.helpWindow()
	if maxOff == 0 {
		m.help = false
		return
	}
	switch k {
	case "j", "down":
		m.helpOff++
	case "k", "up":
		m.helpOff--
	case "pgdown":
		m.helpOff += page
	case "pgup":
		m.helpOff -= page
	default:
		m.help = false
	}
	m.helpOff = max(0, min(m.helpOff, maxOff))
}

// escape: из карточки узкого режима — к дереву, иначе сброс закреплённого фильтра.
func (m *Model) escape() tea.Cmd {
	if m.narrow() && m.focus == focusDetail {
		m.focus = focusTree
		return nil
	}
	if len(m.marked) > 0 {
		// Сначала снимаются отметки, следующий Esc — запрос.
		clear(m.marked)
		return nil
	}
	if m.opts.Query != "" {
		return m.clearQuery()
	}
	return nil
}

// treeKey — клавиши дерева.
func (m *Model) treeKey(k string) tea.Cmd {
	switch k {
	case "j", "down":
		return m.selectIndex(m.cursor+1, false)
	case "k", "up":
		return m.selectIndex(m.cursor-1, false)
	case "g":
		return m.selectIndex(0, false)
	case "G":
		return m.selectIndex(len(m.rows)-1, false)
	case "l", "right":
		if r, ok := m.current(); ok && r.HasChildren && !r.Expanded {
			return m.setExpanded(r.Key(), true)
		}
	case "h", "left":
		r, ok := m.current()
		if !ok {
			return nil
		}
		if r.HasChildren && r.Expanded {
			return m.setExpanded(r.Key(), false)
		}
		if r.IsGroup || m.tab != tabTasks {
			// В плоских вкладках родителей и групп нет.
			return nil
		}
		// К родителю, а у корня в режиме групп — к заголовку его группы.
		up := m.forest.ParentID(r.Issue.ID)
		if up == "" && m.opts.GroupByPriority {
			up = tree.GroupKey(r.Group)
		}
		if i := m.indexOf(up); i >= 0 {
			return m.selectIndex(i, false)
		}
	case "enter", " ", "space":
		if r, ok := m.current(); ok && r.HasChildren {
			return m.setExpanded(r.Key(), !r.Expanded)
		}
	}
	return nil
}

// detailKey — прокрутка карточки в её фокусе; h/l и прочие клавиши ничего не делают.
func (m *Model) detailKey(k string) {
	switch k {
	case "j", "down":
		m.vp.ScrollDown(1)
	case "k", "up":
		m.vp.ScrollUp(1)
	case "pgdown":
		m.vp.PageDown()
	case "pgup":
		m.vp.PageUp()
	}
}

// handleMouse — колесо и клик левой кнопкой. Колесо над деревом двигает выбор, а с
// настройкой «листает список» (prefs.WheelScroll) листает список, не трогая выбор и
// карточку (до первой клавиши — wheeled); над карточкой оно прокручивает её; карточка
// снизу — по строке Y. В узком режиме колесо действует на показанную панель. Клик — по
// строке списка (treeClick).
// Открытое окно агента забирает мышь целиком (agentMouse: колесо и клики по строкам).
// Остальное поверх экрана (overlay.go: поле комментария, строка имени группы, настройки,
// окно очереди) и выключенный перехват (S) мышь не пускают — она ничего не делает:
// события, пришедшие до того, как терминал выключил режим, отбрасываются.
func (m *Model) handleMouse(msg tea.MouseMsg) tea.Cmd {
	if m.mouseOff || msg.Action != tea.MouseActionPress {
		return nil
	}
	switch m.overlay() {
	case ovAgent:
		// Окно агента забирает мышь: колесо и клики — по его строкам.
		return m.agentMouse(msg)
	case noOverlay:
	default:
		return nil // остальное поверх экрана мышью не управляется, но дерево под ним не двигает
	}
	if m.forest == nil || m.help {
		return nil
	}
	var d int
	switch msg.Button {
	case tea.MouseButtonLeft:
		return m.treeClick(msg)
	case tea.MouseButtonWheelUp:
		d = -1
	case tea.MouseButtonWheelDown:
		d = 1
	default:
		return nil
	}
	m.clicked = ""
	overTree := msg.X < m.treeWidth()
	switch {
	case m.narrow():
		overTree = m.focus == focusTree
	case m.bottom():
		// Список — от верхней границы своей рамки до нижней.
		overTree = msg.Y <= 1+m.tabGap()+m.treeRows()+1
	}
	switch {
	case overTree && m.o.Prefs.Wheel == prefs.WheelScroll:
		// Колесо листает список, не двигая выбор: от каждого щелчка колеса (тачпад шлёт
		// их десятками) карточка не перерисовывается. Клавиша вернёт список к выбору
		// (selectIndex → scrollTree).
		h := m.treeRows()
		m.offset = max(0, min(m.offset+d*wheelStep, len(m.rows)-h))
		m.wheeled = true
	case overTree:
		if m.sessConfirm != "" {
			return nil // вопрос x — о выбранной сессии: выбор не уходит из-под него
		}
		m.wheeled = false
		return m.selectIndex(m.cursor+d, false)
	case d > 0:
		m.vp.ScrollDown(3)
	default:
		m.vp.ScrollUp(3)
	}
	return nil
}

// treeClick — клик по строке списка выбирает её: карточка показывает эту задачу, фокус —
// на списке. Второй клик подряд по выбранной строке — как Enter (раскрыть или свернуть,
// в узком режиме — открыть карточку); первый только запоминается, даже если выбор уже
// стоял там. Клик мимо строк (рамка, карточка, пустое место под списком) и, пока ждёт
// ответа вопрос x вкладки «Сессии», клик ничего не делает.
func (m *Model) treeClick(msg tea.MouseMsg) tea.Cmd {
	if m.narrow() && m.focus == focusDetail || m.sessConfirm != "" {
		return nil
	}
	// Строки списка — под верхней строкой, пустой строкой под вкладками и рамкой.
	line := msg.Y - 2 - m.tabGap()
	if msg.X <= 0 || msg.X >= m.treeWidth()-1 || line < 0 || line >= m.treeRows() {
		return nil
	}
	i := m.offset + line
	if i >= len(m.rows) {
		return nil
	}
	m.focus, m.wheeled = focusTree, false
	if key := m.rows[i].Key(); i != m.cursor || m.clicked != key {
		m.clicked = key
		return m.selectIndex(i, false)
	}
	return m.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
}

// wheelStep — на сколько строк листает дерево один щелчок колеса.
const wheelStep = 3

// --- Поиск ---

// startSearch включает ввод; закреплённый запрос продолжает редактироваться.
func (m *Model) startSearch() {
	if m.opts.Query == "" {
		// Начало нового поиска: запоминаем выбор, чтобы Esc вернул его,
		// если запрос ничего не нашёл.
		m.preSearch = m.selected
	}
	m.typing = true
	m.input.SetValue(m.opts.Query)
	m.input.CursorEnd()
	m.input.Focus()
}

// stopSearch выключает ввод, запрос не трогает.
func (m *Model) stopSearch() {
	m.typing = false
	m.input.Blur()
}

// searchKey — клавиши режима ввода: Enter закрепляет, Esc сбрасывает, остальное правит запрос.
func (m *Model) searchKey(msg tea.KeyMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		return m.clearQuery()
	case "enter":
		m.stopSearch()
		if strings.TrimSpace(m.opts.Query) == "" {
			// Пустой запрос из пробелов не закрепляется.
			return m.clearQuery()
		}
		return nil
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	if q := m.input.Value(); q != m.opts.Query {
		return tea.Batch(cmd, m.setQuery(q))
	}
	return cmd
}

// setQuery применяет новый запрос и ставит курсор на первое совпадение
// (не строку-контекст и не заголовок группы). Запрос, стёртый до пустого, ведёт себя
// как Esc: выбор сохраняется (keepSelection), ввод продолжается.
func (m *Model) setQuery(q string) tea.Cmd {
	m.opts.Query = q
	if strings.TrimSpace(q) == "" {
		return m.keepSelection(m.preSearch)
	}
	m.computeRows()
	i := 0
	for j, r := range m.rows {
		if !r.Context && !r.IsGroup {
			i = j
			break
		}
	}
	return m.selectIndex(i, false)
}

// resetQuery сбрасывает запрос и выходит из ввода; строки не пересчитывает.
func (m *Model) resetQuery() {
	m.stopSearch()
	m.opts.Query = ""
	m.input.SetValue("")
	m.preSearch = ""
}

// clearQuery сбрасывает запрос и выходит из ввода; выбор — см. keepSelection.
func (m *Model) clearQuery() tea.Cmd {
	prev := m.preSearch
	m.resetQuery()
	return m.keepSelection(prev)
}

// keepSelection пересчитывает строки после снятия запроса. Выбор остаётся, если задача
// видна. Найденная задача, которая без запроса скрылась бы в свёрнутой ветке или группе,
// остаётся выбранной: её предки и группа раскрываются (ruling V3). Если запрос ничего
// не нашёл и выбора нет, возвращается выбор до поиска prev, когда он виден.
func (m *Model) keepSelection(prev string) tea.Cmd {
	if m.forest == nil {
		return nil
	}
	if _, group := tree.ParseGroupKey(m.selected); m.selected != "" && !group {
		m.computeRows()
		if m.indexOf(m.selected) < 0 && m.tab == tabTasks {
			m.expandTo(m.selected)
		}
		return m.rebuild()
	}
	if m.selected == "" && prev != "" {
		m.computeRows()
		if i := m.indexOf(prev); i >= 0 {
			return m.selectIndex(i, false)
		}
	}
	return m.rebuild()
}

// --- Переходы по связям ---

// jump выбирает links[n-1] текущей карточки (goToTask).
func (m *Model) jump(n int) tea.Cmd {
	if n < 1 || n > len(m.links) {
		return nil
	}
	return m.goToTask(m.links[n-1])
}

// goToTask выбирает задачу id, делая её видимой (reveal). Из вкладок Specs и Decisions
// переход ведёт во вкладку Tasks: там видны все задачи. Задачи нет — пишет об этом в
// статус, выбор на месте.
func (m *Model) goToTask(id string) tea.Cmd {
	// switched — переход сменил вкладку: Tasks могла помнить выбранной ту же задачу,
	// и без force карточка осталась бы карточкой прежней вкладки (тело и ссылки).
	switched := false
	if _, ok := m.forest.Issue(id); ok && m.tab != tabTasks {
		m.enterTab(tabTasks)
		switched = true
	}
	if !m.reveal(id) {
		return nil
	}
	m.computeRows()
	if m.indexOf(id) < 0 && m.opts.Query != "" {
		// Задача не подходит под запрос: запрос сбрасывается.
		m.resetQuery()
		m.computeRows()
	}
	if i := m.indexOf(id); i >= 0 {
		return m.selectIndex(i, switched)
	}
	return m.selectIndex(m.targetIndex(m.forest), switched)
}

// current — строка под курсором.
func (m Model) current() (row tree.Row, ok bool) {
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		return tree.Row{}, false
	}
	return m.rows[m.cursor], true
}

// setExpanded запоминает ручное раскрытие узла или группы (ключ — Row.Key) и пересчитывает строки.
func (m *Model) setExpanded(id string, v bool) tea.Cmd {
	m.exp[id] = v
	return m.rebuild()
}
