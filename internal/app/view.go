package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/nizom333/bdv/internal/card"
	"github.com/nizom333/bdv/internal/i18n"
	"github.com/nizom333/bdv/internal/theme"
	"github.com/nizom333/bdv/internal/tree"
)

// activeMark — знак активной панели перед заголовком её рамки. Цвет рамки в тестах
// (профиль Ascii) не виден, знак виден всегда.
const activeMark = "◆"

// blockedMark — знак заблокированной задачи: в дереве, верхней строке и карточке.
const blockedMark = card.BlockedMark

var (
	faintSt = lipgloss.NewStyle().Faint(true)
	boldSt  = lipgloss.NewStyle().Bold(true)
	// Цветные стили — из текущей темы (setTheme); okSt — удача (цвет закрытой задачи).
	accentSt, errorSt, warnSt, okSt lipgloss.Style
	// Линии дерева (tree.Guides): серые (из темы, setTheme), путь к выбранной строке —
	// цветом текста. Faint(false) задан явно: горящий путь не наследует приглушение
	// строки-контекста.
	guideSt   lipgloss.Style
	guideOnSt = lipgloss.NewStyle().Faint(false)
	// Рамки: активная акцентного цвета, неактивная приглушённая.
	borderOn, borderOff lipgloss.Style
	// Выбранная строка дерева: цветной фон в активной панели, серый — в неактивной.
	// У темы терминала фон подобран по контрасту WCAG с цветами строки (иконки
	// статусов, P0/P1): тёмная — тёмно-синий 17 (196 — 4.5:1, 208 — 7.5:1), светлая —
	// 195 (160 — 5.1:1, 136 — 3.1:1); неактивная — 236 и 254.
	selOn, selOff lipgloss.Style
)

// Стили экрана пусты до setTheme: его вызывает каждая новая модель (New) с темой из
// настроек. Тема — общая для программы палитра (как и у card): две модели в одной
// программе не живут, поэтому тесты не идут параллельно.

// setTheme ставит цвета темы th: стили экрана и палитру карточек (card.SetTheme).
func setTheme(th theme.Theme) {
	card.SetTheme(th)
	accentSt = lipgloss.NewStyle().Foreground(th.Accent)
	errorSt = lipgloss.NewStyle().Foreground(th.Error)
	warnSt = lipgloss.NewStyle().Foreground(th.Warn)
	okSt = lipgloss.NewStyle().Foreground(th.Status["closed"])
	guideSt = lipgloss.NewStyle().Foreground(th.Muted)
	borderOn = lipgloss.NewStyle().Foreground(th.Accent)
	borderOff = lipgloss.NewStyle().Foreground(th.Muted)
	selOn = lipgloss.NewStyle().Background(th.SelBg).Foreground(th.SelFg)
	selOff = lipgloss.NewStyle().Background(th.SelOff)
}

// sectionHead — заголовок раздела шириной tw: название акцентом и тонкая линия до края.
func sectionHead(title string, tw int) string {
	head := accentSt.Bold(true).Render(ansi.Truncate(title, tw, "…"))
	if rest := tw - ansi.StringWidth(title) - 1; rest > 0 {
		head += " " + faintSt.Render(strings.Repeat("─", rest))
	}
	return head
}

// choiceLines — раскрытый список вариантов под строкой настройки шириной tw: «● » у
// текущего (cur), «○ » у прочих, строка pick — выделена. Общий у страниц настроек bd
// и bdv.
func choiceLines(labels []string, cur, pick, tw int) []string {
	out := make([]string, len(labels))
	for j, l := range labels {
		dot := "○ "
		if j == cur {
			dot = "● "
		}
		line := "      " + dot + l
		if j == pick {
			line = selOn.Render(fit(ansi.Strip(line), tw))
		}
		out[j] = line
	}
	return out
}

// pad добивает строку пробелами до ширины w.
func pad(s string, w int) string {
	if d := w - ansi.StringWidth(s); d > 0 {
		return s + strings.Repeat(" ", d)
	}
	return s
}

// fit обрезает строку до ширины w и добивает пробелами.
func fit(s string, w int) string { return pad(ansi.Truncate(s, w, "…"), w) }

// Наименьшее окно, в котором рисуются рамки; в меньшем — одна строка TooSmall.
const (
	minWidth  = 20
	minHeight = 6
)

// View рисует текущий экран.
func (m Model) View() string {
	if m.width > 0 && m.height > 0 && (m.width < minWidth || m.height < minHeight) {
		return ansi.Truncate(m.t.TooSmall, m.width, "")
	}
	if m.forest == nil {
		if m.set.open && m.set.keys.shown {
			// Страница клавиш с экрана без базы (init.go).
			return m.keysPageView()
		}
		if m.help {
			// Справка с экрана без базы (init.go).
			return m.helpView()
		}
		if v, ok := m.initView(); ok {
			return v
		}
		if m.dolt.down {
			return m.doltView()
		}
		if m.loadErr != nil {
			return m.errorView()
		}
		return m.loadingView()
	}
	v := m.screenView()
	if box := m.copiedBox(); box != nil {
		v = overLines(v, m.width-ansi.StringWidth(box[0])-1, 1, box)
	}
	return v
}

// screenView — экран при загруженных задачах: настройки, справка, окно поверх главного
// экрана или он сам.
func (m Model) screenView() string {
	o := m.overlay()
	if o == ovSettings {
		return m.settingsView()
	}
	if m.help {
		return m.helpView()
	}
	switch o {
	case ovQueue:
		return m.queueView()
	case ovAgent:
		return m.agentView()
	case ovStatusWin:
		return m.statusWinView()
	case ovBlocked:
		return m.blockedView()
	}
	// Поле комментария и строка имени группы — внизу главного экрана.
	return m.mainView()
}

// copiedBox — окошко удачного копирования (тост с toastCopied): зелёная рамка, ✓ и что
// скопировано. Стоит справа вверху поверх любого экрана и клавиш не забирает; nil —
// показывать нечего. Шире половины экрана (но не уже copiedBoxMinW) не бывает: длинный
// текст переносится, до copiedBoxLines строк, остальное — «…».
func (m Model) copiedBox() []string {
	if !m.toastCopied || m.toast == "" || m.width < minWidth {
		return nil
	}
	text := okSt.Render("✓") + " " + m.toast
	maxInner := min(m.width-4, max(m.width/2, copiedBoxMinW))
	inner := min(ansi.StringWidth(text)+2, maxInner) // по пробелу с боков
	tw := inner - 2
	rows := strings.Split(ansi.Wrap(text, tw, ""), "\n")
	if len(rows) > copiedBoxLines {
		rows = rows[:copiedBoxLines]
		rows[len(rows)-1] = ansi.Truncate(rows[len(rows)-1], tw-1, "") + "…"
	}
	b := lipgloss.RoundedBorder()
	box := []string{okSt.Render(b.TopLeft + strings.Repeat(b.Top, inner) + b.TopRight)}
	for _, r := range rows {
		box = append(box, okSt.Render(b.Left)+" "+fit(r, tw)+" "+okSt.Render(b.Right))
	}
	return append(box, okSt.Render(b.BottomLeft+strings.Repeat(b.Bottom, inner)+b.BottomRight))
}

// Окошко копирования: не уже copiedBoxMinW колонок внутри рамки, текст — до
// copiedBoxLines строк.
const (
	copiedBoxMinW  = 32
	copiedBoxLines = 3
)

func (m Model) loadingView() string {
	if m.width <= 0 || m.height <= 0 {
		return m.t.Loading
	}
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.t.Loading)
}

// errorView — экран ошибки первой загрузки с полным stderr.
func (m Model) errorView() string {
	text := card.Clean(errText(m.loadErr))
	if m.width > 0 {
		text = ansi.Wrap(text, m.width, "")
	}
	return strings.Join([]string{m.t.LoadError, "", text, "", m.t.ErrorHint}, "\n")
}

// mainView — верхняя строка, строка вкладок, панели в рамках (список вкладки |
// карточка), статус-строка. В узком режиме показывается одна панель на всю ширину:
// та, что в фокусе.
func (m Model) mainView() string {
	tw, cw, h := m.treeWidth(), m.cardWidth(), m.treeHeight()
	lines := make([]string, 0, m.height)
	lines = append(lines, m.topBar())
	if m.tabGap() > 0 {
		lines = append(lines, strings.Repeat(" ", m.width)) // вкладки не прилипают к рамкам панелей
	}
	// Открытое поле комментария активно само, панели над ним — нет.
	on := !m.commenting
	switch {
	case m.commenting && h == 0:
		// Поле занимает всё тело, панели скрыты.
	case m.narrow() && m.focus == focusDetail:
		lines = append(lines, m.cardPane(cw, h, on)...)
	case m.narrow():
		lines = append(lines, m.treePane(tw, h, on)...)
	case m.bottom():
		lines = append(lines, m.treePane(m.width, m.treeRows(), on && m.focus == focusTree)...)
		if cr := m.cardRows(); cr > 0 {
			lines = append(lines, m.cardPane(m.width, cr, on && m.focus == focusDetail)...)
		}
	default:
		left := m.treePane(tw, h, on && m.focus == focusTree)
		right := m.cardPane(cw, h, on && m.focus == focusDetail)
		for i := range left {
			lines = append(lines, left[i]+right[i])
		}
	}
	if m.commenting {
		lines = append(lines, m.commentPane()...)
	}
	lines = append(lines, m.statusLine())
	return strings.Join(lines, "\n")
}

// frame обводит body скруглённой рамкой общей шириной w; заголовок title вписан
// в верхнюю границу, у активной панели перед ним activeMark.
func frame(title string, body []string, w int, active bool) []string {
	b := lipgloss.RoundedBorder()
	st, tst := borderOff, faintSt
	if active {
		st, tst = borderOn, accentSt.Bold(true)
		title = strings.TrimSpace(activeMark + " " + title)
	}
	inner := max(0, w-2)
	head := ""
	// «─ title » и хотя бы один «─» до уголка.
	if title != "" && inner > 4 {
		head = st.Render(b.Top+" ") + tst.Render(ansi.Truncate(title, inner-4, "…")) + " "
	}
	rest := max(0, inner-ansi.StringWidth(head))
	lines := make([]string, 0, len(body)+2)
	lines = append(lines, st.Render(b.TopLeft)+head+st.Render(strings.Repeat(b.Top, rest)+b.TopRight))
	left, right := st.Render(b.Left), st.Render(b.Right)
	for _, l := range body {
		if label, ok := strings.CutPrefix(l, sepMark); ok {
			lines = append(lines, sepLine(b, st, label, inner))
			continue
		}
		lines = append(lines, left+fit(l, inner)+right)
	}
	lines = append(lines, st.Render(b.BottomLeft+strings.Repeat(b.Bottom, inner)+b.BottomRight))
	return lines
}

// sepMark — начало строки тела frame, которая рисуется разделителем секций
// «├─ подпись ──┤» во всю ширину рамки (sep).
const sepMark = "\x00sep\x00"

// sep — строка-разделитель секций с подписью label ("" — линия без подписи).
func sep(label string) string { return sepMark + label }

// sepLine — разделитель ширины inner между боковыми линиями рамки: подпись бледная.
func sepLine(b lipgloss.Border, st lipgloss.Style, label string, inner int) string {
	head := ""
	if label != "" && inner > 6 {
		head = st.Render(b.Top+" ") + faintSt.Render(ansi.Truncate(label, inner-4, "…")) + " "
	}
	rest := max(0, inner-ansi.StringWidth(head))
	return st.Render(b.MiddleLeft) + head + st.Render(strings.Repeat(b.Top, rest)+b.MiddleRight)
}

// treePane — левая панель активной вкладки в рамке шириной w (вместе с рамкой), h строк
// тела: дерево Tasks или список вкладки. Текст пустой панели (в том числе ошибка
// загрузки вкладки) переносится по ширине.
func (m Model) treePane(w, h int, focused bool) []string {
	inner := max(0, w-2)
	var empty []string
	if len(m.rows) == 0 {
		empty = strings.Split(ansi.Wrap(m.emptyText(), max(1, inner-1), ""), "\n")
	}
	// Линии дерева — только у дерева задач; считаются по всем строкам: вертикаль идёт и
	// от строк выше окна.
	var guides [][]tree.Guide
	if m.tab == tabTasks {
		guides = tree.Guides(m.rows, m.cursor)
	}
	body := make([]string, 0, h)
	for i := 0; i < h; i++ {
		line := ""
		if idx := m.offset + i; idx < len(m.rows) {
			var g []tree.Guide
			if guides != nil {
				g = guides[idx]
			}
			line = m.tabLine(m.rows[idx], g, idx == m.cursor, focused, inner)
		} else if i < len(empty) {
			line = " " + empty[i]
		}
		body = append(body, line)
	}
	return frame(m.treeTitle(w), body, w, focused)
}

// taskRows — число видимых строк-задач, без заголовков групп.
func (m Model) taskRows() int {
	n := 0
	for _, r := range m.rows {
		if !r.IsGroup {
			n++
		}
	}
	return n
}

// emptyText — текст пустого дерева: нет совпадений поиска, нет готовых задач (R), нет
// задач вовсе, задачи спрятаны окном статусов (подсказка про f), закрытые уже показаны
// (подсказка про c ни к чему), иначе нет открытых.
func (m Model) emptyText() string {
	if m.tab != tabTasks {
		return m.tabEmpty()
	}
	if q := strings.TrimSpace(m.opts.Query); q != "" {
		return m.t.NoMatches(card.CleanLine(q))
	}
	if m.opts.ReadyOnly {
		return m.t.NoReady
	}
	if m.forest == nil || m.forest.Len() == 0 {
		return m.t.NoIssues
	}
	if m.statusFilterHides(nil) {
		return m.t.NoShownStatuses
	}
	if m.opts.ShowClosed {
		return m.t.NoIssues
	}
	return m.t.EmptyTree
}

// cardPane — карточка в рамке шириной w (вместе с рамкой), h строк тела; в заголовке
// рамки полный ID задачи или P<n> группы. Слева и справа поле в одну колонку.
func (m Model) cardPane(w, h int, focused bool) []string {
	title := m.cardTitleOf()
	tw := max(0, w-4)
	lines := strings.Split(m.vp.View(), "\n")
	body := make([]string, 0, h)
	for i := 0; i < h; i++ {
		line := ""
		if i < len(lines) {
			line = lines[i]
		}
		body = append(body, " "+fit(line, tw)+" ")
	}
	return frame(title, body, w, focused)
}

// rowBase — фон строки левой панели: выбранная — selOn в активной панели и selOff
// в неактивной, прочие — без фона. Общий для дерева и строк всех вкладок.
func rowBase(selected, focused bool) lipgloss.Style {
	switch {
	case selected && focused:
		return selOn
	case selected:
		return selOff
	}
	return lipgloss.NewStyle()
}

// seg — кусок строки дерева со своим стилем.
type seg struct {
	text string
	st   lipgloss.Style
}

// row собирает строку из кусков: каждый кусок получает недостающие свойства base (фон
// выбранной строки, faint), строка обрезается по ширине w и добивается фоном base.
func row(base lipgloss.Style, w int, segs ...seg) string {
	var sb strings.Builder
	for _, s := range segs {
		sb.WriteString(s.st.Inherit(base).Render(s.text))
	}
	line := ansi.Truncate(sb.String(), w, "…")
	if d := w - ansi.StringWidth(line); d > 0 {
		line += base.Render(strings.Repeat(" ", d))
	}
	return line
}

// treeLine — строка дерева шириной w: отступ, маркер, цветная иконка статуса,
// приоритет (при группах — только если он не равен приоритету группы), короткий ID,
// у ждущей задачи (tree.Forest.Waiting) красный blockedMark, заголовок и справа процент
// плана агента. Заголовок группы жирный: маркер, P<n> в цвете приоритета и число
// видимых задач группы. Выбранная строка — на фоне во всю ширину, контекст приглушён.
func (m Model) treeLine(r tree.Row, guides []tree.Guide, selected, focused bool, w int) string {
	base := rowBase(selected, focused)
	marker := " "
	if r.HasChildren {
		marker = "▸"
		if r.Expanded {
			marker = "▾"
		}
	}
	plain := lipgloss.NewStyle()
	if r.IsGroup {
		return row(base.Bold(true), w,
			seg{" " + marker + " ", plain},
			seg{m.prioText(r.Group, false), card.PrioStyle(r.Group)},
			seg{fmt.Sprintf(" · %d", r.GroupCount), plain})
	}
	if r.Context {
		base = base.Faint(true)
	}
	// Общий префикс проекта в дереве не показывается; карточка, ссылки и y — с полным ID.
	id, title := card.CleanLine(strings.TrimPrefix(r.Issue.ID, m.prefix)), card.CleanLine(r.Issue.Title)
	segs := []seg{m.markedLead(r.Issue.ID)}
	// Отступ — линиями дерева (tree.Guides): по клетке на уровень. На выбранной строке
	// все линии цветом её текста: серый Muted на фоне выделения в светлых темах не виден
	// (у Solarized light это один цвет). У листа место маркера продолжает его связку:
	// «├── ○».
	style := func(on bool) lipgloss.Style {
		if on || selected {
			return guideOnSt
		}
		return guideSt
	}
	for _, g := range guides {
		rs := []rune(g.Text)
		segs = append(segs, seg{string(rs[0]), style(g.Vert)}, seg{string(rs[1]), style(g.Tail)})
	}
	if len(guides) < r.Depth { // без линий (вызов не из дерева задач) — отступ пробелами
		segs = append(segs, seg{strings.Repeat("  ", r.Depth-len(guides)), plain})
	}
	markerSt := plain
	if n := len(guides); n > 0 && !r.HasChildren {
		marker, markerSt = string([]rune(guides[n-1].Text)[1]), style(guides[n-1].Tail)
	}
	segs = append(segs, seg{marker, markerSt}, seg{" ", plain},
		seg{card.StatusIcon(r.Issue.Status), card.StatusStyle(r.Issue.Status)}, seg{" ", plain})
	// При группах приоритет уже в заголовке группы: P<n> только у задач с другим
	// приоритетом (подзадачи). Без групп — у каждой строки.
	if !m.opts.GroupByPriority || r.Issue.Priority != r.Group {
		segs = append(segs, seg{m.prioText(r.Issue.Priority, true), card.PrioStyle(r.Issue.Priority)}, seg{" ", plain})
	}
	// ID приглушён, кроме выбранной строки: faint на фоне выделения плохо читается.
	idSt := faintSt
	if selected {
		idSt = plain
	}
	segs = append(segs, seg{id, idSt})
	if m.forest.Waiting(r.Issue.ID) {
		// Ждущая задача (не закрыта, есть открытый блокер): красный ⊘ между ID и заголовком.
		segs = append(segs, seg{" " + blockedMark, card.StatusStyle("blocked")})
	}
	// Справа — процент задачи по плану агента (card.TaskPercent), если план есть.
	return withRight(base, w, append(segs, seg{" " + title, plain}), card.TaskPercent(r.Issue))
}

// topBar — верхняя строка: имя проекта, вкладки и справа ход очереди. Числа задач по
// статусам — в заголовке списка «Задачи» (treeTitle).
func (m Model) topBar() string {
	tabs := m.tabBar()
	right := m.queueBar()
	tw, rw := ansi.StringWidth(tabs), ansi.StringWidth(right)
	s := tabs
	if p := card.CleanLine(m.o.Project); p != "" {
		// Вкладки и очередь важнее имени проекта: оно сокращается, а совсем без места —
		// уходит.
		room := m.width - 1 - tw - len(barSep)
		if rw > 0 {
			room -= rw + len(barSep)
		}
		if room >= minProjectRoom {
			s = accentSt.Bold(true).Render(ansi.Truncate(p, room, "…")) + barSep + tabs
		}
	}
	if right != "" {
		if gap := m.width - 1 - ansi.StringWidth(s) - rw; gap >= len(barSep) {
			s += strings.Repeat(" ", gap) + right
		} else {
			s += barSep + right
		}
	}
	return fit(" "+s, m.width)
}

// minProjectRoom — меньше места под имя проекта — его в верхней строке нет.
const minProjectRoom = 4

// barSep — между пунктами верхней строки и вкладками.
const barSep = "   "

// statusLine — слева по порядку: строка ввода, подтверждение копирования, ошибка
// обновления (⚠, красным) или время последнего успешного обновления, режимы словами,
// фильтр, сообщение; справа подсказки клавиш. Короткоживущее идёт раньше, чтобы его
// не обрезало. Если места мало, из подсказок остаётся только справка. При открытом
// поле комментария подсказок нет: клавиши идут в поле, у него своя подсказка.
// Подсказка «m» видна, только когда выбрана задача (не заголовок группы).
func (m Model) statusLine() string {
	var parts []string
	q := strings.TrimSpace(m.opts.Query)
	if m.typing {
		// Строка ввода первой, чтобы её не обрезало.
		parts = append(parts, m.input.View())
	}
	if m.gp.open {
		// Строка имени группы (t/T) — одна, без подсказок справа: клавиши идут в неё.
		return fit(m.groupPromptView(), m.width)
	}
	if n := len(m.marks()); n > 0 && m.forest != nil {
		parts = append(parts, accentSt.Render(markGlyph+" "+m.t.Marked(n)))
	}
	if m.toast != "" && !m.toastCopied {
		parts = append(parts, m.toast) // удачное копирование — в окошке (copiedBox)
	}
	switch {
	case m.forest != nil && m.doltStatus() != "":
		parts = append(parts, m.doltStatus())
	case m.refreshErr != "":
		parts = append(parts, errorSt.Render("⚠ "+m.t.RefreshFailed(m.refreshErr)))
	case !m.lastOK.IsZero():
		parts = append(parts, m.t.Updated(m.lastOK.Format("15:04:05")))
	}
	// Режимы — только там, где они действуют: c — во вкладках из леса, e, p и R — в Tasks.
	if m.opts.ShowClosed && m.tab.issues() {
		parts = append(parts, m.t.ClosedToggle)
	}
	if h := m.hidingText(); h != "" && m.tab.issues() {
		parts = append(parts, h)
	}
	if m.tab == tabTasks {
		if m.opts.ShowEvents {
			parts = append(parts, m.t.EventsToggle)
		}
		if !m.opts.GroupByPriority {
			parts = append(parts, m.t.NoGroupsToggle)
		}
		if m.opts.ReadyOnly {
			parts = append(parts, m.t.ReadyToggle)
		}
	}
	if m.mouseOff {
		parts = append(parts, m.t.MouseOffToggle)
	}
	if m.o.Agents != nil {
		if err := m.o.Agents.ConfigErr(); err != nil {
			// Битый config.json bdv виден всё время: пока он не исправлен, настройки
			// агента не сохраняются.
			parts = append(parts, m.configFailed(err))
		}
	}
	if !m.typing && q != "" {
		parts = append(parts, m.t.Filter(card.CleanLine(q)))
	}
	if m.status != "" {
		parts = append(parts, m.status)
	}
	left := strings.Join(parts, " · ")
	if m.commenting {
		return fit(left, m.width)
	}
	// Подсказки своей вкладки (hints): вкладки, поиск, комментарий, справка; «m» —
	// только при выбранной задаче. Берётся первый вариант, который влезает.
	opts := m.hints()
	right := opts[len(opts)-1]
	for _, r := range opts {
		if ansi.StringWidth(left)+1+ansi.StringWidth(r) <= m.width {
			right = r
			break
		}
	}
	lw := m.width - ansi.StringWidth(right) - 1
	if lw <= 0 {
		return fit(left, m.width)
	}
	return fit(left, lw) + " " + faintSt.Render(right)
}

// --- Карточка ---

// narrow — узкий режим: одна панель на всю ширину.
func (m Model) narrow() bool { return m.width < 80 || m.hideCard }

// treeWidth — ширина дерева с рамкой: 40% экрана в пределах [30, 60], в узком режиме вся ширина.
func (m Model) treeWidth() int {
	if m.narrow() || m.bottom() {
		return m.width
	}
	return max(30, min(m.width*40/100, 60))
}

// cardWidth — ширина карточки с рамкой: окно за вычетом дерева, в узком режиме вся ширина.
func (m Model) cardWidth() int {
	if m.narrow() || m.bottom() {
		return m.width
	}
	return max(0, m.width-m.treeWidth())
}

// cardText — ширина текста карточки: без рамки и полей в одну колонку с каждой стороны.
func (m Model) cardText() int { return max(0, m.cardWidth()-4) }

// --- Справка ---

// helpGap — пробелы между колонками справки; сами секции — в каталоге (HelpLeft, HelpRight).
const helpGap = 3

// helpColumn — строки секций: заголовок жирным акцентным с линией до края колонки,
// клавиши с отступом в два пробела, колонка действий — через пробел после самой длинной
// клавиши колонки. sep добавляет пустую строку между секциями; секция mark (заголовок)
// отмечена «◆» — раздел экрана, с которого открыта справка.
func helpColumn(secs []i18n.HelpSection, sep bool, mark string) []string {
	kw := 0
	for _, s := range secs {
		for _, k := range s.Keys {
			kw = max(kw, ansi.StringWidth(k.Key))
		}
	}
	// Ширина колонки — по самой длинной строке: до неё тянется линия заголовка.
	cw := 0
	for _, s := range secs {
		cw = max(cw, ansi.StringWidth(s.Title)+4)
		for _, k := range s.Keys {
			cw = max(cw, 2+kw+1+ansi.StringWidth(k.Action))
		}
	}
	var lines []string
	for i, s := range secs {
		if i > 0 && sep {
			lines = append(lines, "")
		}
		title := s.Title
		if title == mark && mark != "" {
			title = "◆ " + title
		}
		head := accentSt.Bold(true).Render(title)
		if rest := cw - ansi.StringWidth(title) - 1; rest > 0 {
			head += " " + faintSt.Render(strings.Repeat("─", rest))
		}
		lines = append(lines, head)
		for _, k := range s.Keys {
			lines = append(lines, "  "+accentSt.Render(pad(k.Key, kw+1))+k.Action)
		}
	}
	return lines
}

func maxWidth(lines []string) int {
	w := 0
	for _, l := range lines {
		w = max(w, ansi.StringWidth(l))
	}
	return w
}

// statusLegend — значки статусов со словами, одной строкой шириной до w (0 — любой).
func statusLegend(t *i18n.Catalog, w int) string {
	var parts []string
	for _, st := range statusOrder {
		parts = append(parts, card.StatusStyle(st).Render(card.StatusIcon(st))+" "+card.CleanLine(t.StatusLabel(st)))
	}
	parts = append(parts, card.StatusStyle("blocked").Render(blockedMark)+" "+t.LegendWaiting)
	s := strings.Join(parts, "  ")
	if w > 0 {
		s = ansi.Truncate(s, w, "…")
	}
	return s
}

// helpBody — тело справки каталога t под ширину w и высоту h (0 — неизвестны): две
// колонки, если влезают по ширине, иначе одна плотная; под ними HelpNote. Варианты от
// просторного к плотному: пустые строки между секциями, сверху и перед заметкой; затем
// без пустой строки сверху, без пустой строки перед заметкой; затем то же без пустых
// строк между секциями. Выбирается первый, что входит в высоту h; не входит ни один —
// последний, и справка прокручивается.
func helpBody(t *i18n.Catalog, w, h int, mark string) []string {
	note := []string{faintSt.Render(t.HelpNote)}
	if w > 0 && ansi.StringWidth(t.HelpNote) > w {
		note = strings.Split(faintSt.Render(ansi.Wrap(t.HelpNote, w, "")), "\n")
	}
	// Над заметкой — легенда значков статусов: в заголовке списка они часто без слов.
	note = append([]string{statusLegend(t, w)}, note...)
	left, right := helpColumn(t.HelpLeft, true, mark), helpColumn(t.HelpRight, true, mark)
	if w > 0 && w < maxWidth(left)+helpGap+maxWidth(right) {
		lines := append(helpColumn(t.HelpLeft, true, mark), append([]string{""}, helpColumn(t.HelpRight, true, mark)...)...)
		return append(append(lines, ""), note...)
	}
	var body []string
	for _, sep := range []bool{true, false} {
		left, right := helpColumn(t.HelpLeft, sep, mark), helpColumn(t.HelpRight, sep, mark)
		lw := maxWidth(left)
		var cols []string
		for i := 0; i < max(len(left), len(right)); i++ {
			l, r := "", ""
			if i < len(left) {
				l = left[i]
			}
			if i < len(right) {
				r = right[i]
			}
			// Колонки разделяет тонкая вертикальная линия: глазу легче держать строку.
			cols = append(cols, strings.TrimRight(pad(l, lw+1)+faintSt.Render("│")+" "+r, " "))
		}
		// air: 2 — пустые строки сверху и перед заметкой, 1 — только перед заметкой, 0 — нет.
		for air := 2; air >= 0; air-- {
			body = nil
			if air == 2 {
				body = append(body, "")
			}
			body = append(body, cols...)
			if air >= 1 {
				body = append(body, "")
			}
			body = append(body, note...)
			if h <= 0 || len(body) <= h {
				return body
			}
		}
	}
	return body
}

// helpWindow — тело справки, высота окна внутри рамки и наибольший сдвиг прокрутки.
// Тело с полем в одну колонку слева.
func (m Model) helpWindow() (body []string, page, maxOff int) {
	w := 0
	if m.width > 0 {
		w = max(1, m.width-3)
	}
	page = 0
	if m.height > 0 {
		page = max(1, m.height-2)
	}
	for _, l := range helpBody(m.t, w, page, m.helpMark()) {
		body = append(body, " "+l)
	}
	if page == 0 {
		page = len(body)
	}
	return body, page, max(0, len(body)-page)
}

// helpMark — заголовок раздела справки экрана, с которого её открыли ("" — нет).
func (m Model) helpMark() string {
	switch m.helpCtx {
	case "agent":
		return m.t.HelpLeft[agentHelpSection(m.t)].Title
	case "sessions":
		return m.t.HelpRight[sessionsHelpSection(m.t)].Title
	case "queue":
		return m.t.HelpLeft[queueHelpSection(m.t)].Title
	}
	return ""
}

// agentHelpSection, sessionsHelpSection — номера разделов окна агента и вкладки
// «Сессии» в справке: раздел с клавишей «← / →» и с клавишей «x, y». Ищутся по
// неменяемым клавишам: клавиши действий в справке — свои (keymap).
func agentHelpSection(t *i18n.Catalog) int    { return helpSectionWith(t.HelpLeft, "← / →") }
func sessionsHelpSection(t *i18n.Catalog) int { return helpSectionWith(t.HelpRight, "x, y") }

// queueHelpSection — раздел окна очереди: с клавишей «Space».
func queueHelpSection(t *i18n.Catalog) int { return helpSectionWith(t.HelpLeft, "Space") }

func helpSectionWith(secs []i18n.HelpSection, key string) int {
	for i, s := range secs {
		if slices.ContainsFunc(s.Keys, func(k i18n.HelpKey) bool { return k.Key == key }) {
			return i
		}
	}
	return 0
}

// openHelp открывает справку; ctx — экран («agent», «sessions» или ""): его раздел
// отмечен, и, если справка не влезает, она открыта на нём.
func (m *Model) openHelp(ctx string) {
	m.help, m.helpOff, m.helpCtx = true, 0, ctx
	if ctx == "" {
		return
	}
	body, _, maxOff := m.helpWindow()
	mark := "◆ " + m.helpMark()
	for i, l := range body {
		if strings.Contains(ansi.Strip(l), mark) {
			m.helpOff = min(max(0, i-1), maxOff)
			return
		}
	}
}

// helpView — справка в рамке на весь терминал; не влезающее тело прокручивается.
func (m Model) helpView() string {
	body, page, maxOff := m.helpWindow()
	title := m.t.HelpTitle
	if maxOff > 0 {
		title = m.t.HelpScroll
	}
	off := min(m.helpOff, maxOff)
	shown := slices.Clone(body[off:min(len(body), off+page)])
	if m.width <= 0 || m.height <= 0 {
		return strings.Join(append([]string{title}, shown...), "\n")
	}
	for len(shown) < page {
		shown = append(shown, "")
	}
	return strings.Join(frame(title, shown, m.width, true), "\n")
}
