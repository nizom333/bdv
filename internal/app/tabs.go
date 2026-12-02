package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/nizom333/bdv/internal/bd"
	"github.com/nizom333/bdv/internal/card"
	"github.com/nizom333/bdv/internal/tree"
)

// --- Вкладки (v1.4): Tasks, Specs, Decisions, Memory, Templates ---
//
// Инвариант состояния. Поля дерева в Model — rows, cursor, offset, selected, opts.Query
// и preSearch — всегда принадлежат активной вкладке m.tab. Состояние неактивных вкладок
// лежит в m.views[t] и переносится туда и обратно только в enterTab. Пока активна другая
// вкладка, состояние Tasks читается так: запрос — views[tabTasks].query (tasksOpts),
// выбор и курсор — views[tabTasks], лес на момент ухода — views[tabTasks].forest.
// Общее для всех вкладок: переключатели opts (кроме Query), раскрытие m.exp (оно есть
// только у Tasks), фокус и кеши карточек.

// tab — вкладка главного экрана. Одна переменная вместо флагов режимов: клавиши
// и отрисовка спрашивают m.tab.
type tab int

const (
	tabTasks tab = iota
	tabSpecs
	tabDecisions
	tabMemory
	tabTemplates
	tabSessions // сессии Claude Code этого проекта (sessions_tab.go)
	tabCount    // число вкладок, не вкладка
)

// String — имя вкладки для Model.Tab: "tasks", "specs", "decisions", "memory", "templates".
func (t tab) String() string {
	switch t {
	case tabSpecs:
		return "specs"
	case tabDecisions:
		return "decisions"
	case tabMemory:
		return "memory"
	case tabTemplates:
		return "templates"
	case tabSessions:
		return "sessions"
	}
	return "tasks"
}

// issues — строки вкладки — задачи леса (Tasks, Specs, Decisions): у них карточка задачи,
// комментарии, копирование и bd show. Строки Memory и Templates — записи вне леса.
func (t tab) issues() bool { return t == tabTasks || t == tabSpecs || t == tabDecisions }

// lazy — вкладка загружается своим чтением bd при первом входе и по r.
func (t tab) lazy() bool { return t == tabMemory || t == tabTemplates || t == tabSessions }

// member — задача входит в плоскую вкладку t: Specs — эпик, но не шаблон (шаблоны —
// во вкладке Templates), Decisions — задача типа decision. У прочих вкладок плоского
// списка из леса нет.
func (t tab) member(is *bd.Issue) bool {
	switch t {
	case tabSpecs:
		return is.IssueType == "epic" && !bd.IsTemplate(*is)
	case tabDecisions:
		return is.IssueType == "decision"
	}
	return false
}

// tabView — состояние неактивной вкладки: курсор, сдвиг дерева, выбор и поиск.
// Раскрытие веток и групп живёт в m.exp: оно есть только у Tasks.
type tabView struct {
	cursor, offset int
	selected       string
	query          string
	preSearch      string
	// forest — лес на момент ухода из вкладки: если выбор за это время исчез из списка,
	// замена ищется по нему (tree.Nearest знает соседей и родителя исчезнувшей задачи).
	forest *tree.Forest
}

// Ключи строк Memory и Templates: префикс отделяет их от ID задач, чтобы поиск задачи
// в лесу (bd show, копирование, комментарий) по ним никогда не срабатывал.
const (
	memoryKey   = "memory:"
	formulaKey  = "formula:"
	templateKey = "template:"
)

// entry — строка вкладки Memory или Templates: ключ строки, имя слева, пометка справа
// (formula/template), строка meta и текст карточки (markdown).
type entry struct {
	key, name, kind, meta, text string
}

// lazyTab — данные вкладки Memory, Templates или «Сессии»: Memory и Templates читаются
// при запуске (видны ли вкладки) и по r, «Сессии» — при первом входе и по r.
type lazyTab struct {
	loaded, loading bool
	err             string // очищенная первая строка ошибки последней загрузки; "" — нет
	items           []entry
	// row — носители строк для дерева: tree.Row требует *bd.Issue, у записи его нет,
	// поэтому строка несёт задачу-пустышку только с ключом и именем. В лес она не попадает.
	row []bd.Issue
	gen int // растёт с каждой загрузкой: часть ключа кеша рендера карточки
}

// Сообщения загрузки вкладок.
type (
	memoriesMsg struct {
		items []bd.Memory
		err   error
	}
	templatesMsg struct {
		formulas  []bd.Formula
		templates []bd.Issue
		err       error
	}
)

// Tab — активная вкладка: "tasks", "specs", "decisions", "memory" или "templates".
func (m Model) Tab() string { return m.tab.String() }

// tabShown — вкладка есть в строке вкладок и в переключении: «Сессии» — только если
// claude есть в PATH (без него сессий нет); Решения, Шаблоны и Память — только если
// в них что-то есть: пустые не занимают место. Активная видна всегда, чтобы не пропасть
// из-под курсора.
func (m Model) tabShown(t tab) bool {
	switch t {
	case tabSessions:
		return m.o.Agents != nil
	case tabDecisions, tabMemory, tabTemplates:
		return t == m.tab || m.tabHasItems(t)
	}
	return true
}

// tabHasItems — во вкладке есть строки при нынешних фильтрах (решения — те, что в её
// счётчике) или ленивая вкладка не прочиталась: ошибку чтения должно быть видно.
func (m Model) tabHasItems(t tab) bool {
	if l := m.lazyOf(t); l != nil {
		return len(l.items) > 0 || l.err != ""
	}
	return m.forest != nil && m.tabCountOf(t) > 0
}

// loadExtras — фоновое чтение после первой загрузки и по r: Память и Шаблоны (по ним
// видно, показывать ли вкладки) и свои статусы для окна f.
func (m *Model) loadExtras() tea.Cmd {
	return tea.Batch(m.loadTab(tabMemory), m.loadTab(tabTemplates), m.loadCustomStatuses())
}

// lazyOf — данные ленивой вкладки t; nil для вкладок из леса.
func (m *Model) lazyOf(t tab) *lazyTab {
	switch t {
	case tabMemory:
		return &m.mem
	case tabTemplates:
		return &m.templates
	case tabSessions:
		return &m.sessT
	}
	return nil
}

// enterTab сохраняет состояние активной вкладки и восстанавливает состояние t; строки
// не пересчитывает и выбор не трогает — это делают switchTab или jump.
func (m *Model) enterTab(t tab) {
	m.sessConfirm = "" // вопрос «остановить?» — только на своей вкладке
	clear(m.marked)    // отметки — только на своей вкладке: t не тронет скрытые задачи
	m.views[m.tab] = tabView{m.cursor, m.offset, m.selected, m.opts.Query, m.preSearch, m.forest}
	m.tab = t
	v := m.views[t]
	m.cursor, m.offset, m.selected, m.opts.Query, m.preSearch = v.cursor, v.offset, v.selected, v.query, v.preSearch
	m.input.SetValue(v.query)
	m.vp.SetYOffset(0)
}

// switchTab — клавиши [ и ]: соседняя вкладка по кругу (d = -1 или +1). Ленивая
// вкладка при первом входе загружается. Исчезнувший за время отсутствия выбор
// заменяется по лесу на момент ухода (tabView.forest). Если во вкладке нечего выбрать,
// фокус возвращается к списку: в узком режиме иначе осталась бы пустая рамка карточки.
func (m *Model) switchTab(d int) tea.Cmd {
	next := m.tab
	for {
		next = tab((int(next) + d + int(tabCount)) % int(tabCount))
		if m.tabShown(next) {
			break
		}
	}
	m.enterTab(next)
	var load tea.Cmd
	if l := m.lazyOf(m.tab); l != nil && !l.loaded {
		load = m.loadTab(m.tab)
	}
	m.computeRows()
	f := m.views[m.tab].forest
	if f == nil {
		f = m.forest
	}
	cmd := m.selectIndex(m.targetIndex(f), true)
	if m.selected == "" {
		m.focus = focusTree
	}
	return tea.Batch(load, cmd)
}

// loadTab запускает чтение ленивой вкладки t; повторно, пока идёт прежнее, — нет.
// Предел — DetailTimeout, контекст корневой.
func (m *Model) loadTab(t tab) tea.Cmd {
	l := m.lazyOf(t)
	if l == nil || l.loading {
		return nil
	}
	l.loading = true
	if t == tabSessions {
		return m.loadSessions()
	}
	src, root, d, tc := m.o.Source, m.ctx, m.o.DetailTimeout, m.t
	if t == tabMemory {
		return func() tea.Msg {
			ctx, cancel := context.WithTimeout(root, d)
			defer cancel()
			items, err := src.Memories(ctx)
			return memoriesMsg{items: items, err: timeoutErr(ctx, err, d, tc)}
		}
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(root, d)
		defer cancel()
		fs, ferr := src.Formulas(ctx)
		ts, terr := src.Templates(ctx)
		return templatesMsg{formulas: fs, templates: ts, err: timeoutErr(ctx, errors.Join(ferr, terr), d, tc)}
	}
}

// onMemories — ответ bd memories: записи по ключам, текст — markdown.
func (m *Model) onMemories(msg memoriesMsg) tea.Cmd {
	var items []entry
	for _, it := range msg.items {
		items = append(items, entry{key: memoryKey + it.Key, name: it.Key, text: it.Text})
	}
	return m.applyLazy(tabMemory, items, msg.err)
}

// onTemplates — ответ bd formula list и bd list --include-templates: сначала формулы
// по имени, затем шаблоны по заголовку.
func (m *Model) onTemplates(msg templatesMsg) tea.Cmd {
	var fs, ts []entry
	for _, f := range msg.formulas {
		meta := joinMeta(m.t.KindFormula, f.Type, f.Source)
		fs = append(fs, entry{key: formulaKey + f.Name, name: f.Name, kind: m.t.KindFormula, meta: meta, text: f.Description})
	}
	for _, is := range msg.templates {
		meta := joinMeta(m.t.KindTemplate, is.ID)
		ts = append(ts, entry{key: templateKey + is.ID, name: is.Title, kind: m.t.KindTemplate, meta: meta, text: is.Description})
	}
	byName := func(s []entry) {
		sort.SliceStable(s, func(i, j int) bool { return card.CleanLine(s[i].name) < card.CleanLine(s[j].name) })
	}
	byName(fs)
	byName(ts)
	return m.applyLazy(tabTemplates, append(fs, ts...), msg.err)
}

// joinMeta — непустые части строки meta через « · ».
func joinMeta(parts ...string) string {
	var out []string
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, " · ")
}

// applyLazy кладёт загруженные записи вкладки t. Ошибка очищает список: в панели
// видна только она, r повторяет чтение. Активная вкладка перерисовывается сразу.
func (m *Model) applyLazy(t tab, items []entry, err error) tea.Cmd {
	l := m.lazyOf(t)
	l.loading, l.loaded = false, true
	l.gen++
	l.err = ""
	if err != nil {
		l.err = card.CleanLine(firstLine(err))
		items = nil
	}
	l.items = items
	l.row = make([]bd.Issue, len(items))
	for i, e := range items {
		l.row[i] = bd.Issue{ID: e.key, Title: e.name}
	}
	if m.tab != t || m.forest == nil {
		return nil
	}
	m.computeRows()
	cmd := m.selectIndex(m.targetIndex(m.forest), true)
	if m.selected == "" {
		// Вкладка опустела: фокус к списку, как при входе в пустую (switchTab).
		m.focus = focusTree
	}
	return cmd
}

// tabRows — строки вкладки t для текущих фильтров (Tasks — дерево, Specs и Decisions —
// плоские списки леса, Memory и Templates — записи).
func (m *Model) tabRows(t tab) []tree.Row {
	switch t {
	case tabSpecs:
		// Свои группы — перед эпиками (groups.go).
		return append(tree.LabelGroupRows(m.forest, m.opts), tree.Flat(m.forest, m.opts, t.member)...)
	case tabDecisions:
		return tree.Flat(m.forest, m.opts, t.member)
	case tabMemory, tabTemplates, tabSessions:
		l := m.lazyOf(t)
		rows := make([]tree.Row, len(l.row))
		for i := range l.row {
			rows[i] = tree.Row{Issue: &l.row[i]}
		}
		return rows
	}
	return tree.Rows(m.forest, m.opts, m.exp)
}

// entryOf — запись выбранной строки ленивой вкладки.
func (m Model) entryOf(key string) (entry, bool) {
	l := m.lazyOf(m.tab)
	if l == nil {
		return entry{}, false
	}
	for _, e := range l.items {
		if e.key == key {
			return e, true
		}
	}
	return entry{}, false
}

// flatTarget — строка выбора плоской вкладки после пересчёта: та же запись, иначе
// строка на месте курсора (ближайшая снизу), иначе первая.
func (m Model) flatTarget() int {
	if i := m.indexOf(m.selected); i >= 0 {
		return i
	}
	return max(0, min(m.cursor, len(m.rows)-1))
}

// tabCountOf — число в строке вкладок: спеки и решения при текущем c (без поиска),
// записи загруженной ленивой вкладки; -1 — число неизвестно (не загружено) или не нужно.
func (m Model) tabCountOf(t tab) int {
	switch t {
	case tabSpecs, tabDecisions:
		n := m.forest.Count(func(is *bd.Issue) bool { return t.member(is) && tree.Passes(is, m.opts) })
		if t == tabSpecs {
			o := m.opts
			o.Query = ""
			n += len(tree.LabelGroupRows(m.forest, o))
		}
		return n
	case tabMemory, tabTemplates, tabSessions:
		l := m.lazyOf(t)
		if !l.loaded || l.err != "" {
			return -1
		}
		return len(l.items)
	}
	return -1
}

// tabBar — строка вкладок «  Tasks 86   Specs 2   Decisions 1   Memory 2   Templates 3»:
// активная — жирная на фоне выделения с полями, у прочих число бледное, пустые (0)
// бледные целиком. Без разделителей: вкладки отделяет воздух. Без отступа и подгонки
// по ширине: их делает верхняя строка (topBar).
func (m Model) tabBar() string {
	names := []string{m.t.TabTasks, m.t.TabSpecs, m.t.TabDecisions, m.t.TabMemory, m.t.TabTemplates, m.t.TabSessions}
	var parts []string
	for i, name := range names {
		t := tab(i)
		if !m.tabShown(t) {
			continue
		}
		n := m.tabCountOf(t)
		num := ""
		if n >= 0 {
			num = fmt.Sprintf(" %d", n)
		}
		switch {
		case t == m.tab:
			parts = append(parts, activeTab(name+num))
		case n == 0:
			parts = append(parts, faintSt.Render(" "+name+num+" "))
		default:
			parts = append(parts, " "+name+faintSt.Render(num)+" ")
		}
	}
	return strings.Join(parts, " ")
}

// activeTab — открытая вкладка: жирная на фоне выделения, с полями. Общая для строки
// вкладок главного экрана и экрана настроек.
func activeTab(label string) string { return selOn.Bold(true).Render(" " + label + " ") }

// treeTitle — заголовок рамки списка шириной w (вместе с рамкой): у «Задач» — с
// числами по статусам. Словами, сколько влезает, по порядку пунктов («◐ 2 в работе ·
// ○ 85 открыто · ⊘ 29»), остальные — значками и числами; не влезает и так — рамка
// обрежет «…». Числа — видимые при текущих c и e; значки объясняет справка (?).
func (m Model) treeTitle(w int) string {
	title := m.tabTitle()
	if m.tab != tabTasks || m.forest == nil {
		return title
	}
	words, icons := m.countParts()
	if len(icons) == 0 {
		return title
	}
	// Место под заголовок: рамка (2), «─ » и « ─» до уголков (4), знак активной панели.
	room := w - 2 - 4 - ansi.StringWidth(activeMark+" ")
	for k := len(words); k >= 0; k-- {
		parts := append(slices.Clone(words[:k]), icons[k:]...)
		sep := " "
		if k > 0 {
			sep = " · "
		}
		if t := title + " ─ " + strings.Join(parts, sep); k == 0 || ansi.StringWidth(t) <= room {
			return t
		}
	}
	return title
}

// countParts — пункты чисел по статусам и ждущих: words — со словами («◐ 2 в работе»),
// icons — те же значками и числами («◐ 2»).
func (m Model) countParts() (words, icons []string) {
	o := m.opts
	o.Pin = "" // закреплённая ссылкой задача — не часть фильтра, в числа не входит
	counts := tree.StatusCounts(m.forest, o)
	words = m.statusParts(counts, false, true)
	icons = m.statusParts(counts, false, false)
	if n := tree.WaitingCount(m.forest, o); n > 0 {
		mark := card.StatusStyle("blocked").Render(blockedMark)
		words = append(words, mark+" "+m.t.Waiting(n))
		icons = append(icons, mark+fmt.Sprintf(" %d", n))
	}
	return words, icons
}

// tabTitle — заголовок рамки левой панели: «Tasks (N)», «Specs (N)» …
func (m Model) tabTitle() string {
	n := m.taskRows()
	switch m.tab {
	case tabSpecs:
		return m.t.SpecsTitle(n)
	case tabDecisions:
		return m.t.DecisionsTitle(n)
	case tabMemory:
		return m.t.MemoryTitle(n)
	case tabTemplates:
		return m.t.TemplatesTitle(n)
	case tabSessions:
		return m.t.SessionsTitle(n)
	}
	return m.t.Tasks(n)
}

// flatLine — строка плоской вкладки шириной w: иконка статуса, P<n> (withPrio), короткий
// ID, ⊘ у ждущей, заголовок; right (прогресс спеки) прижат к правому краю.
func (m Model) flatLine(r tree.Row, selected, focused bool, w int, withPrio bool, right string) string {
	base := rowBase(selected, focused)
	plain := lipgloss.NewStyle()
	idSt := faintSt
	if selected {
		idSt = plain
	}
	segs := []seg{m.markedLead(r.Issue.ID), {card.StatusIcon(r.Issue.Status), card.StatusStyle(r.Issue.Status)}, {" ", plain}}
	if withPrio {
		segs = append(segs, seg{m.prioText(r.Issue.Priority, true), card.PrioStyle(r.Issue.Priority)}, seg{" ", plain})
	}
	segs = append(segs, seg{card.CleanLine(strings.TrimPrefix(r.Issue.ID, m.prefix)), idSt})
	if m.forest.Waiting(r.Issue.ID) {
		segs = append(segs, seg{" " + blockedMark, card.StatusStyle("blocked")})
	}
	segs = append(segs, seg{" " + card.CleanLine(r.Issue.Title), plain})
	return withRight(base, w, segs, right)
}

// entryLine — строка записи Memory или Templates: имя и приглушённая пометка вида справа.
func (m Model) entryLine(r tree.Row, selected, focused bool, w int) string {
	base := rowBase(selected, focused)
	right := ""
	if e, ok := m.entryOf(r.Issue.ID); ok && e.kind != "" {
		right = faintSt.Render(card.CleanLine(e.kind))
	}
	return withRight(base, w, []seg{{" " + card.CleanLine(r.Issue.Title), lipgloss.NewStyle()}}, right)
}

// withRight — строка row шириной w, у которой готовый текст right прижат вправо через
// пробел; если места нет, right не показывается.
func withRight(base lipgloss.Style, w int, segs []seg, right string) string {
	rw := ansi.StringWidth(right)
	if right == "" || w-rw-1 < 8 {
		return row(base, w, segs...)
	}
	return row(base, w-rw-1, segs...) + base.Render(" ") + base.Render(right)
}

// tabLine — строка дерева активной вкладки.
// guides — линии дерева строки (tree.Guides), только у дерева задач.
func (m Model) tabLine(r tree.Row, guides []tree.Guide, selected, focused bool, w int) string {
	switch m.tab {
	case tabSpecs:
		if name, ok := tree.ParseLabelGroupKey(r.Issue.ID); ok {
			return m.labelGroupLine(r, name, selected, focused, w)
		}
		return m.flatLine(r, selected, focused, w, false, card.ProgressBar(m.forest.Progress(r.Issue.ID)))
	case tabDecisions:
		return m.flatLine(r, selected, focused, w, true, "")
	case tabMemory, tabTemplates:
		return m.entryLine(r, selected, focused, w)
	case tabSessions:
		return m.sessTabLine(r.Issue.ID, selected, focused, w)
	}
	return m.treeLine(r, guides, selected, focused, w)
}

// tabEmpty — текст пустой панели вкладки: загрузка, ошибка, нет совпадений, нет записей.
func (m Model) tabEmpty() string {
	if l := m.lazyOf(m.tab); l != nil {
		switch {
		case l.loading && len(l.items) == 0:
			return m.t.TabLoading
		case l.err != "" && m.tab == tabSessions:
			return "⚠ " + l.err
		case m.tab == tabSessions:
			return m.t.NoProjectSessions
		case l.err != "" && m.tab == tabMemory:
			return "⚠ " + m.t.MemoryFailed(l.err)
		case l.err != "":
			return "⚠ " + m.t.TemplatesFailed(l.err)
		case m.tab == tabMemory:
			return m.t.NoMemories
		}
		return m.t.NoTemplates
	}
	if q := strings.TrimSpace(m.opts.Query); q != "" {
		return m.t.NoMatches(card.CleanLine(q))
	}
	if m.statusFilterHides(m.tab.member) {
		return m.t.NoShownStatuses
	}
	none, noOpen := m.t.NoSpecs, m.t.NoOpenSpecs
	if m.tab == tabDecisions {
		none, noOpen = m.t.NoDecisions, m.t.NoOpenDecisions
	}
	if !m.opts.ShowClosed && m.forest.Count(m.tab.member) > 0 {
		return noOpen
	}
	return none
}

// ticketLines — тикеты по порядку выполнения строками карточки: блокеры — короткими ID.
func (m Model) ticketLines(rows []tree.TicketRow) []card.TicketLine {
	var out []card.TicketLine
	for _, r := range rows {
		waits := make([]string, len(r.Waits))
		for i, w := range r.Waits {
			waits[i] = card.CleanLine(strings.TrimPrefix(w, m.prefix))
		}
		out = append(out, card.TicketLine{Issue: r.Issue, Prefix: r.Prefix, Waits: waits, Ready: r.Ready})
	}
	return out
}

// specInput дополняет вход карточки спеки: прогресс в чипах, дети без событий —
// секцией Tickets.
func (m *Model) specInput(in *card.Input) {
	id := in.Issue.ID
	in.Children = m.forest.Tickets(id)
	in.ChildrenTitle = "Tickets"
	// Деревом по порядку выполнения: под блокером, со стрелкой (tree.TicketTree).
	in.Tickets = m.ticketLines(m.forest.TicketTree(id))
	in.Progress = card.ProgressBar(m.forest.Progress(id))
}

// entryCard — карточка записи Memory или Templates: имя, строка meta, текст как markdown
// (card.Doc). Кешируется по поколению загрузки и ширине.
func (m *Model) entryCard() {
	if m.tab == tabSessions {
		m.sessCard()
		return
	}
	e, ok := m.entryOf(m.selected)
	if !ok {
		m.vp.SetContent("")
		return
	}
	l := m.lazyOf(m.tab)
	key := fmt.Sprintf("%s|%d|%d|%s", m.tab, l.gen, m.cardText(), e.key)
	r, ok := m.renders[key]
	if !ok {
		r = rendered{text: card.Doc(e.name, e.meta, e.text, m.o.MarkdownStyle, m.cardText())}
		m.renders[key] = r
	}
	m.vp.SetContent(r.text)
	m.vp.SetYOffset(m.vp.YOffset)
}

// cardTitleOf — заголовок рамки карточки: ID задачи, P<n> группы или имя записи.
func (m Model) cardTitleOf() string {
	if p, ok := tree.ParseGroupKey(m.selected); ok && m.tab == tabTasks {
		return m.prioText(p, false)
	}
	if name, ok := tree.ParseLabelGroupKey(m.selected); ok && m.tab == tabSpecs {
		return "# " + card.CleanLine(name)
	}
	if m.tab.lazy() {
		if e, ok := m.entryOf(m.selected); ok {
			return card.CleanLine(e.name)
		}
		return ""
	}
	return card.CleanLine(m.selected)
}

// selectedIssue — выбранная задача леса; nil — заголовок группы, запись Memory или
// Templates, пустой выбор.
func (m Model) selectedIssue() *bd.Issue {
	if !m.tab.issues() || m.selected == "" || m.forest == nil {
		return nil
	}
	if _, group := tree.ParseGroupKey(m.selected); group {
		return nil
	}
	is, _ := m.forest.Issue(m.selected)
	return is
}

// tabKeyAllowed — клавиша k действует в активной вкладке: R, p и e — только в Tasks,
// c, f и / — во вкладках из леса. Остальные клавиши одинаковы во всех вкладках.
func (m Model) tabKeyAllowed(k string) bool {
	switch k {
	case "R", "p", "e":
		return m.tab == tabTasks
	case "c", "f", "/":
		return m.tab.issues()
	}
	return true
}

// hints — подсказки клавиш справа в статус-строке активной вкладки, от полных
// к коротким: статус-строка берёт первый вариант, который влезает.
func (m Model) hints() []string {
	tabs := m.t.TabsHint + " · "
	if m.tab == tabSessions {
		return []string{tabs + m.t.SessHint + " · " + m.t.HelpHint, m.t.SessHint + " · " + m.t.HelpHint, m.t.HelpHint}
	}
	if m.tab.lazy() {
		return []string{tabs + m.t.ReloadHint + " · " + m.t.HelpHint, m.t.HelpHint}
	}
	right := m.t.SearchHint + " · " + m.t.HelpHint
	if len(m.marked) > 0 {
		// Отмечены задачи: подсказки — что с ними делать.
		return []string{m.t.MarkHint + " · " + m.t.HelpHint, m.t.HelpHint}
	}
	if m.selectedIssue() != nil {
		right = m.t.SearchHint + " · " + m.t.CommentHint + " · " + m.t.HelpHint
		if m.o.Agents != nil {
			// Без claude клавиша a только скажет, что его нет: подсказка не нужна.
			right = m.t.SearchHint + " · " + m.t.CommentHint + " · " + m.t.AgentHint + " · " + m.t.HelpHint
		}
	}
	return []string{tabs + right, right, m.t.HelpHint}
}

// tasksOpts — фильтры дерева Tasks: общие переключатели и запрос вкладки Tasks.
func (m Model) tasksOpts() tree.Options {
	o := m.opts
	if m.tab != tabTasks {
		o.Query = m.views[tabTasks].query
	}
	return o
}
