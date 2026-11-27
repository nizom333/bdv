package app

import (
	"path/filepath"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/nizom333/bdv/internal/agent"
	"github.com/nizom333/bdv/internal/card"
	"github.com/nizom333/bdv/internal/queue"
)

// --- Вид окна агента ---
//
//	╭─ ◆ Claude Code ───────────────────────────────╮
//	│   ◐ 05la  Включение и выключение функций…     │ шапка: задача
//	│      ↳ nexus-app-0d · занята                  │ куда bdv её отправлял
//	├─ Команда ─────────────────────────────────────┤
//	│   ❯ /implement nexus-app-05la                 │
//	├─ Сессии ──────────────────────────────────────┤
//	│ ▸ + Новая сессия                 ← main →     │ список (прокручивается)
//	│   ● nexus-app-0d                Herdr  05la   │
//	├───────────────────────────────────────────────┤
//	│   подсказка к строке под курсором             │
//	│   клавиши                                     │
//	╰───────────────────────────────────────────────╯
//
// Состояние сессии — цветом значка (свободна — зелёный ●, занята — жёлтый ◐, фоновая —
// серый ○), а словом — только в подсказке к выбранной строке: в списке нет лишних слов.

// indent — отступ текста окна от рамки; в строках списка на его месте курсор «▸».
const indent = "   "

// padR — поле справа от текста окна.
const padR = 2

// maxTitleLines — сколько строк заголовка задачи показывает шапка: дальше «…».
const maxTitleLines = 4

// agentHeader — шапка окна шириной текста tw: задача (значок статуса, короткий id и
// заголовок целиком, с переносом) и, если bdv её уже отправлял, куда: «↳ сессия ·
// состояние».
func (m Model) agentHeader(tw int) []string {
	icon := card.StatusStyle(m.ag.status).Render(card.StatusIcon(m.ag.status))
	lead := 2 + ansi.StringWidth(m.ag.short) + 2 // «◐ 05la  »
	tab := indent + strings.Repeat(" ", lead)
	words := strings.Split(ansi.Wrap(m.ag.title, max(10, tw-lead), ""), "\n")
	if len(words) > maxTitleLines {
		words = words[:maxTitleLines]
		words[maxTitleLines-1] = ansi.Truncate(words[maxTitleLines-1]+" …", max(10, tw-lead), "…")
	}
	lines := []string{indent + icon + " " + faintSt.Render(m.ag.short) + "  " + boldSt.Render(words[0])}
	for _, w := range words[1:] {
		lines = append(lines, tab+boldSt.Render(w))
	}
	d, ok := m.dispatched(m.ag.issue)
	if !ok {
		return lines
	}
	s := tab + faintSt.Render("↳ "+card.CleanLine(d.Name))
	for _, x := range m.ag.list.Sessions {
		if d.Matches(x) {
			st := m.sessStatus(x)
			return append(lines, s+faintSt.Render(" · ")+st.style.Render(st.word))
		}
	}
	// «Закрыта» — только если её аккаунт в списке окна: скрытый аккаунт не опрашивался.
	listed := slices.ContainsFunc(m.ag.accs, func(a agent.Account) bool { return a.Dir == d.Account })
	if listed && !m.ag.loading && len(m.ag.list.Errors) == 0 {
		s += faintSt.Render(" · " + m.t.AgentClosed)
	}
	return append(lines, s)
}

// agentGeom — размеры окна: ширина целиком (с рамкой) по содержимому, не шире экрана
// без полей; ширина внутри рамки и текста с отступом; шапка; высота списка; air —
// пустые строки вокруг списка и между подсказкой и клавишами (воздух), пока по высоте
// помещается.
type agentGeom struct {
	bw, iw, tw, listH int
	air               bool
	head              []string
}

func (m Model) agentGeom() agentGeom {
	want, n := m.agentWant(), len(m.ag.rows)
	if m.ag.conf.open {
		want, n = m.settingsWidth(), m.ag.conf.lines()
	}
	g := agentGeom{bw: min(m.width-4, want+2)}
	if g.bw < 30 {
		g.bw = m.width
	}
	g.iw = max(1, g.bw-2)
	g.tw = max(1, g.iw-len(indent)-padR)
	if !m.ag.conf.open {
		g.head = m.agentHeader(g.tw)
	}
	// Сначала с воздухом и полями экрана; не помещается — без воздуха; потом без полей.
	for _, try := range []struct {
		air    bool
		margin int
	}{{true, 2}, {false, 2}, {false, 0}} {
		g.air = try.air
		room := m.height - try.margin - m.chromeOf(g)
		if room >= min(n, 3) || try.margin == 0 {
			g.listH = max(1, min(n, room))
			break
		}
	}
	return g
}

// chromeOf — строк окна вне прокручиваемого списка (с рамкой) при размерах g.
func (m Model) chromeOf(g agentGeom) int {
	air := 0
	if g.air {
		air = 1
	}
	if m.ag.conf.open {
		return 6 + air // рамка, файл, разделитель, подсказка, [воздух], клавиши, рамка
	}
	// Рамка, шапка, «Команда», команда, «Сессии», [воздух], [воздух], разделитель,
	// подсказка, [воздух], клавиши, рамка.
	return len(g.head) + 8 + 3*air
}

// agentRegionTop — строк окна над первой строкой списка (с верхней рамкой): для мыши.
func (m Model) agentRegionTop() int {
	if m.ag.conf.open {
		return 2
	}
	g := m.agentGeom()
	top := len(g.head) + 4
	if g.air {
		top++
	}
	return top
}

// agentBox — ширина окна целиком и высота списка.
func (m Model) agentBox() (bw, listH int) {
	g := m.agentGeom()
	return g.bw, g.listH
}

// agentWant — ширина текста окна (без рамки) по содержимому: не уже 52 и не шире 90;
// длинный заголовок задачи окно не растягивает дальше 72, он обрезается.
func (m Model) agentWant() int {
	cols := m.agentCols(1 << 10)
	want := len(indent) + 2 + cols.name + cols.right() + padR
	want = max(want, len(indent)+2+ansi.StringWidth(card.CleanLine(m.ag.cmd()))+padR)
	if len(m.ag.accs) > 1 {
		// По самому длинному имени: ←→ не меняют ширину окна.
		for _, a := range m.ag.accs {
			want = max(want, len(indent)+2+ansi.StringWidth(m.t.AgentNewSession)+2+ansi.StringWidth(m.accName(a))+4+padR)
		}
	}
	head := len(indent) + 2 + ansi.StringWidth(m.ag.short) + 2 + ansi.StringWidth(m.ag.title) + padR
	want = max(want, min(head, 72))
	// Строка клавиш без ↑↓ — целиком, пока экран позволяет.
	want = max(want, len(indent)+keyWidth(dropKey(m.t.AgentKeys, "↑↓"))+padR)
	return max(52, min(want, 90))
}

// agentScroll держит курсор в видимой части списка.
func (m *Model) agentScroll() {
	_, h := m.agentBox()
	if m.ag.cursor < m.ag.offset {
		m.ag.offset = m.ag.cursor
	}
	if m.ag.cursor >= m.ag.offset+h {
		m.ag.offset = m.ag.cursor - h + 1
	}
	m.ag.offset = max(0, min(m.ag.offset, len(m.ag.rows)-h))
}

// agentOrigin — левый верхний угол окна на экране и его строки.
func (m Model) agentOrigin() (x0, y0 int, box []string) {
	box = m.agentLines()
	bw := ansi.StringWidth(box[0])
	return max(0, (m.width-bw)/2), max(0, (m.height-len(box))/2), box
}

// agentMouse — колесо двигает выбор; клик выбирает строку, клик по выбранной —
// как Enter (двойной клик отправляет). Во время отправки и правки мышь молчит.
func (m *Model) agentMouse(msg tea.MouseMsg) tea.Cmd {
	if m.ag.busy != "" || m.ag.editing {
		return nil
	}
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		return m.agentKey(tea.KeyMsg{Type: tea.KeyUp})
	case tea.MouseButtonWheelDown:
		return m.agentKey(tea.KeyMsg{Type: tea.KeyDown})
	case tea.MouseButtonLeft:
	default:
		return nil
	}
	x0, y0, box := m.agentOrigin()
	bw := ansi.StringWidth(box[0])
	if msg.X <= x0 || msg.X >= x0+bw-1 {
		return nil
	}
	line := msg.Y - y0 - m.agentRegionTop()
	_, listH := m.agentBox()
	if line < 0 || line >= listH {
		return nil
	}
	if m.ag.conf.open {
		return m.settingsClick(line)
	}
	i := m.ag.offset + line
	if i >= len(m.ag.rows) || !m.ag.rows[i].selectable() {
		return nil
	}
	if m.secondClick(m.ag.rows[i].key()) {
		return m.agentEnter()
	}
	m.ag.cursor, m.ag.moved, m.ag.note = i, true, ""
	return nil
}

// secondClick — клик по строке key: true, если это второй клик по ней подряд (как
// Enter); первый только запоминается, даже если курсор уже стоял там (его поставил
// bdv, а не человек).
func (m *Model) secondClick(key string) bool {
	if key != "" && m.ag.clicked == key {
		return true
	}
	m.ag.clicked = key
	return false
}

// agentView — главный экран с окном поверх, по центру.
func (m Model) agentView() string {
	lines := strings.Split(m.mainView(), "\n")
	x0, y0, box := m.agentOrigin()
	bw := ansi.StringWidth(box[0])
	for i, bl := range box {
		y := y0 + i
		if y >= len(lines) {
			break
		}
		l := lines[y]
		lines[y] = pad(ansi.Cut(l, 0, x0), x0) + bl + ansi.Cut(l, x0+bw, m.width)
	}
	return strings.Join(lines, "\n")
}

// agentLines — окно в рамке.
func (m Model) agentLines() []string {
	g := m.agentGeom()
	if m.ag.conf.open {
		return frame(m.t.AgentSettingsTitle, m.agentSettingsLines(g.iw, g.tw, g.listH, g.air), g.bw, true)
	}
	body := append([]string{}, g.head...)
	body = append(body, sep(m.t.AgentCommandSection), m.agentCmdLine(g.tw), sep(m.t.AgentSessionsSection))
	if g.air {
		body = append(body, "")
	}
	cols := m.agentCols(g.iw) // одни на все строки: в них поиск по записям отправок
	for i := m.ag.offset; i < len(m.ag.rows) && i < m.ag.offset+g.listH; i++ {
		body = append(body, m.agentRowLine(i, g.iw, cols))
	}
	if g.air {
		body = append(body, "")
	}
	keys := m.t.AgentKeys
	if m.ag.editing {
		keys = m.t.AgentEditKeys
	}
	body = append(body, sep(""), indent+fit(m.agentHint(), g.tw))
	if g.air {
		body = append(body, "")
	}
	body = append(body, indent+keyLine(keys, g.tw))
	for i, l := range body {
		if !strings.HasPrefix(l, sepMark) {
			body[i] = ansi.Truncate(l, g.iw, "…")
		}
	}
	return frame(m.t.AgentTitle, body, g.bw, true)
}

// agentCmdLine — «❯ команда»; при правке — шаблон в поле ввода.
func (m Model) agentCmdLine(w int) string {
	val := boldSt.Render(card.CleanLine(m.ag.cmd()))
	if m.ag.editing {
		in := m.ag.input
		in.Width = max(1, w-3) // длинный шаблон прокручивается, курсор виден
		return indent + accentSt.Render("❯") + " " + in.View()
	}
	// Справа — как изменить команду: без подсказки клавишу e не найти.
	hint := faintSt.Render(m.t.AgentEditHint)
	room := w - 2 - ansi.StringWidth(m.t.AgentEditHint) - 2
	if room < 12 {
		return indent + accentSt.Render("❯") + " " + ansi.Truncate(val, max(1, w-2), "…")
	}
	return indent + accentSt.Render("❯") + " " + pad(ansi.Truncate(val, room, "…"), room) + "  " + hint
}

// agentColumns — ширины колонок справа от имени: аккаунт (только когда в списке
// сессии разных аккаунтов), доставка и задача (что bdv отправлял в сессию последним).
// Узко колонки сокращаются, а не переносятся: задача уходит, доставка — значком,
// аккаунт — три буквы.
type agentColumns struct {
	name, acc, via, task int
	shortVia, shortAcc   bool
}

func (c agentColumns) right() int {
	w := 0
	for _, x := range []int{c.acc, c.via, c.task} {
		if x > 0 {
			w += 2 + x
		}
	}
	return w
}

// agentCols — колонки строк сессий для ширины текста w.
func (m Model) agentCols(w int) agentColumns {
	var c agentColumns
	accs := map[string]bool{}
	for _, r := range m.ag.rows {
		if r.kind != rowSess {
			continue
		}
		accs[r.acc.Dir] = true
		c.name = max(c.name, ansi.StringWidth(card.CleanLine(r.s.Name)))
		c.via = max(c.via, ansi.StringWidth(m.viaText(r.s.Route, false)))
		if t, ok := m.sessionTask(r.s); ok {
			c.task = max(c.task, ansi.StringWidth(t))
		}
	}
	c.name = max(ansi.StringWidth(m.t.AgentNewSession), min(c.name, 36))
	c.task = min(c.task, 10)
	if len(accs) > 1 {
		for _, r := range m.ag.rows {
			if r.kind == rowSess {
				c.acc = max(c.acc, ansi.StringWidth(m.accName(r.acc)))
			}
		}
		c.acc = min(c.acc, 12)
	}
	// Сколько остаётся имени при ширине w; меньше 10 — сокращать справа.
	room := func() int { return w - len(indent) - 2 - c.right() - padR }
	if room() < 10 {
		c.task = 0
	}
	if room() < 10 && c.via > 2 {
		c.shortVia, c.via = true, 2
	}
	if room() < 10 && c.acc > 3 {
		if m.accsDistinctIn3() {
			c.shortAcc, c.acc = true, 3
		} else {
			c.acc = 0
		}
	}
	c.name = max(4, min(c.name, room()))
	return c
}

// sessionTask — короткий id задачи, которую bdv отправлял в сессию s последней.
func (m Model) sessionTask(s agent.Session) (string, bool) {
	if m.o.Agents == nil {
		return "", false
	}
	d, ok := agent.LatestFor(m.o.Agents.Dispatches(m.projectDir()), s)
	if !ok {
		return "", false
	}
	return card.CleanLine(strings.TrimPrefix(d.Issue, m.prefix)), true
}

// agentRowLine — строка списка i шириной iw (во всю ширину рамки: фон выбранной) с
// колонками c.
func (m Model) agentRowLine(i, iw int, c agentColumns) string {
	r := m.ag.rows[i]
	sel := i == m.ag.cursor
	switch r.kind {
	case rowErr:
		return indent + warn(r.text)
	case rowInfo:
		return indent + "  " + faintSt.Render(r.text)
	}
	cur := "   "
	if sel {
		cur = " ▸ "
	}
	plain := lipgloss.NewStyle()
	base := rowBase(sel, true)
	if r.kind == rowQueue {
		done, total := queue.Progress(m.forest, "epic", m.ag.issue)
		return row(base, iw, seg{cur, plain}, seg{"▶ ", accentSt}, seg{m.t.QueueStartRow, plain},
			seg{"  " + card.ProgressBar(done, total), plain})
	}
	if r.kind == rowNew {
		segs := []seg{{cur, plain}, {"+ ", accentSt}, {m.t.AgentNewSession, plain}}
		if acc, ok := m.ag.newAccount(); ok && len(m.ag.accs) > 1 {
			// Аккаунт новой сессии со стрелками: ←→ переключают его с любой строки.
			name := m.accName(acc)
			arr := faintSt
			if sel {
				arr = accentSt
			}
			gap := iw - len(indent) - 2 - ansi.StringWidth(m.t.AgentNewSession) - ansi.StringWidth(name) - 4 - padR
			segs = append(segs, seg{strings.Repeat(" ", max(1, gap)), plain},
				seg{"← ", arr}, seg{name, boldSt}, seg{" →", arr})
		}
		return row(base, iw, segs...)
	}
	st := m.sessStatus(r.s)
	if r.s.Route.Kind == agent.Background && !sel {
		base = base.Faint(true)
	}
	// Дочерняя сессия Desktop — с линией дерева перед значком.
	tree := ""
	if r.depth > 0 {
		tree = strings.Repeat("  ", r.depth-1) + "├ "
		if r.last {
			tree = strings.Repeat("  ", r.depth-1) + "└ "
		}
	}
	// Имя занимает всё место до колонок: они прижаты вправо, как «← аккаунт →».
	// len(indent), а не len(cur): в «▸» байт больше ширины.
	nameW := max(4, iw-len(indent)-2-ansi.StringWidth(tree)-c.right()-padR)
	segs := []seg{{cur, plain}, {tree, faintSt}, {st.mark, st.style}, {fit(card.CleanLine(r.s.Name), nameW), plain}}
	if c.acc > 0 {
		acc := m.accName(r.acc)
		if c.shortAcc {
			acc = ansi.Truncate(acc, 3, "")
		}
		segs = append(segs, seg{"  " + fit(acc, c.acc), faintSt})
	}
	segs = append(segs, seg{"  " + fit(m.viaText(r.s.Route, c.shortVia), c.via), faintSt})
	if c.task > 0 {
		t, _ := m.sessionTask(r.s)
		tst := faintSt
		if t == m.ag.short {
			tst = accentSt // задача этого окна уже здесь
		}
		segs = append(segs, seg{"  ", plain}, seg{fit(t, c.task), tst})
	}
	return row(base, iw, segs...)
}

// accsDistinctIn3 — имена аккаунтов окна различимы по первым трём буквам: иначе
// сокращение спутало бы аккаунты (office и offer — оба «rah»).
func (m Model) accsDistinctIn3() bool {
	seen := map[string]string{}
	for _, a := range m.ag.accs {
		n := m.accName(a)
		k := ansi.Truncate(n, 3, "")
		if prev, ok := seen[k]; ok && prev != n {
			return false
		}
		seen[k] = n
	}
	return true
}

// viaText — колонка доставки: «Herdr», «tmux», «iTerm2», у фоновой — «фон», у сессии,
// куда не вписать, — где она работает («Desktop», «Ghostty»); short — значок для
// узкого экрана: H, t, i, ○, ⧉.
func (m Model) viaText(r agent.Route, short bool) string {
	k := r.Kind
	switch {
	case k == agent.Background && short:
		return "○"
	case k == agent.Background:
		return m.t.AgentBackground
	case !k.Typeable() && short:
		return "⧉"
	case !k.Typeable():
		return m.appName(r)
	case short:
		return k.Label()[:1]
	}
	return k.Label()
}

// appName — где работает сессия, в которую не вписать; неизвестно — «только копия».
func (m Model) appName(r agent.Route) string {
	if r.App != "" {
		return card.CleanLine(r.App)
	}
	return m.t.AgentViaClipboard
}

// agentHint — строка под списком: идёт отправка, сообщение или что сделает Enter;
// у сессии — её состояние словом (в списке оно только цветом).
func (m Model) agentHint() string {
	switch {
	case m.ag.busy != "":
		return faintSt.Render(m.ag.busy)
	case m.ag.note != "":
		return m.ag.note
	case m.ag.editing:
		return faintSt.Render(m.t.AgentPlaceholders)
	}
	r, _ := m.ag.curRow()
	switch r.kind {
	case rowQueue:
		return faintSt.Render(m.t.QueueExplain)
	case rowNew:
		return faintSt.Render(m.t.AgentNewHint(m.tildePath(m.projectDir())))
	case rowSess:
		st := m.sessStatus(r.s)
		word := st.style.Render(st.word)
		if t, ok := m.sessionTask(r.s); ok && t == m.ag.short {
			word += faintSt.Render(" · ") + accentSt.Render(m.t.AgentTaskHere)
		}
		text := m.t.AgentSessHint
		switch {
		case r.s.Route.Kind == agent.Background:
			text = m.t.AgentBgHint
		case !r.s.Route.Kind.Typeable():
			text = m.t.AgentCopyHint(m.appName(r.s.Route))
		case r.s.Busy:
			text = m.t.AgentBusyHint
		case r.s.Route.Kind == agent.Herdr:
			text = m.t.AgentHerdrHint
		}
		return word + faintSt.Render(" · "+text)
	}
	return ""
}

// keyLine — строка клавиш «Enter отправить · c копия · …»: клавиша акцентом, подпись
// бледная, между пунктами два пробела. Не влезает в w — уходят пункты попроще
// (dropOrder), Enter и Esc остаются.
func keyLine(s string, w int) string {
	items := strings.Split(s, " · ")
	for _, k := range dropOrder {
		if keyWidth(strings.Join(items, " · ")) <= w {
			break
		}
		items = slices.DeleteFunc(items, func(it string) bool { return keyOf(it) == k })
	}
	// Всё ещё не влезает — одни клавиши, без подписей: Enter и Esc видны всегда.
	bare := keyWidth(strings.Join(items, " · ")) > w
	parts := make([]string, len(items))
	for i, it := range items {
		k, label, _ := strings.Cut(it, " ")
		parts[i] = accentSt.Render(k)
		if label != "" && !bare {
			parts[i] += " " + faintSt.Render(label)
		}
	}
	return ansi.Truncate(strings.Join(parts, "  "), w, "…")
}

// keyWidth — ширина строки клавиш s, как её рисует keyLine.
func keyWidth(s string) int {
	items := strings.Split(s, " · ")
	n := 2 * max(0, len(items)-1)
	for _, it := range items {
		n += ansi.StringWidth(it)
	}
	return n
}

// dropOrder — какие пункты строки клавиш уходят первыми, когда она не влезает.
var dropOrder = []string{"↑↓", "r", "s", "e", "Space", "n", "c", "Ctrl+S"}

func keyOf(item string) string { k, _, _ := strings.Cut(item, " "); return k }

// dropKey убирает из строки клавиш пункт клавиши k.
func dropKey(s, k string) string {
	items := slices.DeleteFunc(strings.Split(s, " · "), func(it string) bool { return keyOf(it) == k })
	return strings.Join(items, " · ")
}

// tildePath сокращает домашнюю папку до ~.
func (m Model) tildePath(p string) string {
	if home := m.o.Home; home != "" && (p == home || strings.HasPrefix(p, home+string(filepath.Separator))) {
		return "~" + p[len(home):]
	}
	return p
}
