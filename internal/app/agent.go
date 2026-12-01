package app

import (
	"cmp"
	"context"
	"errors"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/nizom333/bdv/internal/agent"
	"github.com/nizom333/bdv/internal/bd"
	"github.com/nizom333/bdv/internal/card"
	"github.com/nizom333/bdv/internal/files"
	"github.com/nizom333/bdv/internal/tree"
)

// --- Отправка задачи в сессию Claude Code (клавиши a и A) ---

// Agents — сессии Claude Code; в проде это *agent.Hub.
type Agents interface {
	Config() agent.Config
	ConfigErr() error
	SaveConfig(agent.Config) error
	Accounts() []agent.Account
	List(ctx context.Context, accs []agent.Account) agent.Listing
	Send(ctx context.Context, s agent.Session, text string) error
	Launch(ctx context.Context, acc agent.Account, sp agent.LaunchSpec) (agent.Launched, error)
	// OpenCmd — команда, открывающая сессию в этом терминале; nil — не открыть.
	OpenCmd(s agent.Session) *exec.Cmd
	// Настройки (s в окне): все аккаунты со скрытыми, имя и скрытие, файл настроек.
	AllAccounts() []agent.Account
	SetAccount(a agent.AccountConf) error
	ConfigPath() string
	// Reload перечитывает файл настроек (его могли исправить, пока bdv открыт).
	Reload()
	// Record запоминает, куда отправлена задача; Dispatches — записи отправок проекта
	// (карточка и окно показывают по ним сессию задачи и задачу сессии).
	Record(d agent.Dispatch) error
	Dispatches(project string) []agent.Dispatch
	// Stop останавливает сессию (вкладка «Сессии», x); Forget забывает закрытую —
	// записи bdv о ней.
	Stop(ctx context.Context, s agent.Session) error
	Forget(project string, d agent.Dispatch) error
	// Очередь проекта (queue.go): одна на проект, в файле рядом с записями отправок.
	Queue(project string) (*agent.Queue, error)
	SaveQueue(q *agent.Queue) error
	ClearQueue(project string) error
}

// agentToastFor — сколько держится итог отправки: дольше тоста копирования, в нём
// бывает подсказка o и причина копирования.
const agentToastFor = 6 * time.Second

// agentListTimeout — предел на сбор списка сессий (claude agents --json по аккаунтам).
const agentListTimeout = 15 * time.Second

// agentLaunchTimeout — предел на claude --bg.
const agentLaunchTimeout = 60 * time.Second

type agentRowKind int

const (
	rowNew   agentRowKind = iota // новая сессия: аккаунт выбирается ←→ (agentState.newDir)
	rowSess                      // сессия s аккаунта acc
	rowErr                       // ошибка аккаунта: text
	rowInfo                      // приглушённый текст: ищу сессии, сессий нет
	rowQueue                     // у эпика: очередь по его тикетам (queue.go)
)

type agentRow struct {
	kind agentRowKind
	acc  agent.Account
	s    agent.Session
	text string
	// depth — вложенность дочерней сессии Claude Desktop (0 — верхний уровень); last —
	// последняя среди братьев: «└», а не «├».
	depth int
	last  bool
}

func (r agentRow) selectable() bool {
	return r.kind == rowNew || r.kind == rowSess || r.kind == rowQueue
}

// key — строка между пересборками списка: на ней остаётся курсор.
func (r agentRow) key() string {
	switch r.kind {
	case rowNew:
		return "new"
	case rowQueue:
		return "queue"
	case rowSess:
		return "s:" + r.acc.Dir + ":" + r.s.SessionID + ":" + r.s.ID + ":" + strconv.Itoa(r.s.PID)
	}
	return ""
}

// agentState — окно «Отправить агенту».
type agentState struct {
	open   bool
	issue  string // полный id задачи
	short  string
	title  string
	tpl    string // шаблон команды на эту отправку
	epic   bool   // задача — эпик (спека): шаблон для эпиков
	status string // статус задачи: значок в шапке окна
	newDir string // аккаунт новой сессии — папка (←→): номер в accs устарел бы после настроек
	// editing — открыто поле ввода окна: шаблон на отправку или, в настройках,
	// шаблон по умолчанию и имя аккаунта (edit).
	editing bool
	input   textinput.Model
	loading bool
	seq     int // поколение запроса списка
	accs    []agent.Account
	list    agent.Listing
	rows    []agentRow
	cursor  int
	offset  int
	moved   bool   // человек двигал курсор: при пересборке не прыгать на «лучшую» строку
	busy    string // идёт отправка или запуск: текст в строке подсказки
	note    string // короткое сообщение в строке подсказки (o на интерактивной, ошибка сохранения)

	edit editKind      // что правится, пока editing
	conf agentSettings // экран настроек (s) вместо списка сессий
	// clicked — ключ строки первого клика (строки сессий — agentRow.key, настроек —
	// «set:N»): второй клик по ней — Enter. Ключ, а не номер: список может
	// пересобраться между кликами. Любая клавиша и пересборка без этой строки его
	// сбрасывают, поэтому курсор, поставленный не мышью, первым кликом не срабатывает.
	clicked string
}

// lastLaunch — последняя запущенная фоновая сессия: o открывает её, пока виден тост.
type lastLaunch struct {
	s     agent.Session // фоновая сессия: Account, ID
	toast int           // toastSeq тоста о запуске
}

// Сообщения окна.
type (
	agentListMsg struct {
		seq int
		l   agent.Listing
	}
	agentSentMsg struct {
		issue string
		s     agent.Session
		cmd   string
		err   error
	}
	agentLaunchedMsg struct {
		issue string
		acc   agent.Account
		cmd   string
		l     agent.Launched
		err   error
	}
	agentOpenedMsg struct {
		copied bool // перед attach команда скопирована в буфер
		err    error
	}
)

// cmd — команда для задачи по текущему шаблону окна.
func (a agentState) cmd() string {
	return agent.Config{Command: a.tpl}.Expand(a.issue, a.short, a.title)
}

// isSpec — задача — спека: эпик, но не шаблон-эпик (формула). Для неё — шаблон спеки.
func isSpec(iss *bd.Issue) bool { return iss.IssueType == "epic" && !bd.IsTemplate(*iss) }

// agentCommand — команда агенту для задачи iss по шаблону настроек агента (для эпика —
// шаблону спеки), как её собрало бы окно агента; без claude — шаблоны по умолчанию.
func (m Model) agentCommand(iss *bd.Issue) string {
	var cfg agent.Config
	if m.o.Agents != nil {
		cfg = m.o.Agents.Config()
	}
	tpl := cfg.Template()
	if isSpec(iss) {
		tpl = cfg.SpecTemplate()
	}
	return agent.Config{Command: tpl}.Expand(card.CleanLine(iss.ID),
		card.CleanLine(strings.TrimPrefix(iss.ID, m.prefix)), card.CleanLine(iss.Title))
}

// accName — имя аккаунта на экране.
func (m Model) accName(a agent.Account) string {
	if a.Name == "" && a.Main {
		return m.t.AgentMainAccount
	}
	return card.CleanLine(a.Name)
}

// project — сессии и записи отправок этого проекта; без агентов — пустой.
func (m Model) project() agent.Project {
	if m.o.Agents == nil {
		return agent.NewProject(m.projectDir(), nil, nil)
	}
	return agent.NewProject(m.projectDir(), m.o.Agents.Dispatches(m.projectDir()), m.o.Agents.AllAccounts())
}

// projectDir — корень проекта: там запускаются новые сессии и по нему делятся секции.
func (m Model) projectDir() string {
	if m.o.ProjectDir != "" {
		return m.o.ProjectDir
	}
	return m.o.InitDir
}

// agentTarget — выбранная задача для отправки; ok=false — тост, что нечего отправлять,
// или окно «Сначала» (blocked.go): задача ждёт других; mode — как её потом запустить.
func (m *Model) agentTarget(mode launchMode) (ok bool, cmd tea.Cmd) {
	if m.o.Agents == nil {
		return false, m.showToast(warn(m.t.AgentUnavailable), toastFor)
	}
	// Файл настроек мог измениться (или его исправили): окно — по свежему.
	m.o.Agents.Reload()
	iss := m.selectedIssue()
	if iss == nil {
		return false, m.showToast(m.t.AgentPickTask, toastFor)
	}
	if m.forest.Waiting(iss.ID) {
		// Задача ждёт других: агенту — сначала их (blocked.go).
		return false, m.openBlocked(iss, mode)
	}
	return true, nil
}

// showToast показывает тост в строке статуса на d; старый таймер его не снимет (seq).
func (m *Model) showToast(s string, d time.Duration) tea.Cmd { return m.setToast(s, d, false) }

// showCopied — удачное копирование: s (что скопировано) на d в зелёном окошке справа
// вверху (copiedBox), а не в строке статуса.
func (m *Model) showCopied(s string, d time.Duration) tea.Cmd { return m.setToast(s, d, true) }

// setToast — общее у showToast и showCopied.
func (m *Model) setToast(s string, d time.Duration, copied bool) tea.Cmd {
	m.toast, m.toastCopied = s, copied
	m.toastSeq++
	return m.o.After(d, toastClearMsg{seq: m.toastSeq})
}

// openAgent открывает окно для выбранной задачи и запускает сбор списка.
func (m *Model) openAgent() tea.Cmd {
	if ok, cmd := m.agentTarget(launchWindow); !ok {
		return cmd
	}
	m.initAgent()
	return m.reloadAgents()
}

// initAgent — окно для выбранной задачи без списка сессий.
func (m *Model) initAgent() {
	iss := m.selectedIssue()
	cfg := m.o.Agents.Config()
	in := textinput.New()
	in.Prompt = ""
	in.CharLimit = 300
	in.Cursor.SetMode(cursor.CursorStatic)
	m.ag = agentState{
		open: true,
		// id из данных bd: без управляющих символов, они ушли бы в терминал сессии.
		issue:  card.CleanLine(iss.ID),
		short:  card.CleanLine(strings.TrimPrefix(iss.ID, m.prefix)),
		title:  card.CleanLine(iss.Title),
		status: iss.Status,
		tpl:    cfg.Template(),
		input:  in,
		accs:   m.o.Agents.Accounts(),
	}
	m.ag.newDir = cfg.LastAccount
	if isSpec(iss) {
		m.ag.epic, m.ag.tpl = true, cfg.SpecTemplate()
	}
	if err := m.o.Agents.ConfigErr(); err != nil {
		m.ag.note = warn(m.t.AgentConfigFailed(oneLine(err)))
	}
	m.agentRows()
}

// reloadAgents пересобирает список сессий; ответ старого поколения отбрасывается.
func (m *Model) reloadAgents() tea.Cmd {
	m.ag.loading = true
	m.ag.seq++
	m.agentRows()
	seq, accs, ag, root := m.ag.seq, m.ag.accs, m.o.Agents, m.ctx
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(root, agentListTimeout)
		defer cancel()
		return agentListMsg{seq: seq, l: ag.List(ctx, accs)}
	}
}

func (m *Model) onAgentList(msg agentListMsg) tea.Cmd {
	if !m.ag.open || msg.seq != m.ag.seq {
		return nil
	}
	m.ag.loading = false
	m.ag.list = msg.l
	m.agentRows()
	return nil
}

// agentRows строит строки окна: «Новая сессия», ошибки аккаунтов, сессии этого
// проекта (и его подпапок: worktree, вложенные пакеты). Сессии других проектов не
// показываются. Курсор остаётся на той же строке, а пока человек его не двигал —
// встаёт на лучшую (agentBest).
func (m *Model) agentRows() {
	prev := ""
	if m.ag.cursor < len(m.ag.rows) {
		prev = m.ag.rows[m.ag.cursor].key()
	}
	rows := []agentRow{{kind: rowNew}}
	if m.ag.epic {
		// Эпик — ещё и очередь: тикеты по одному в новых сессиях.
		rows = []agentRow{{kind: rowQueue}, {kind: rowNew}}
	}
	for _, e := range m.ag.list.Errors {
		rows = append(rows, agentRow{kind: rowErr, text: m.accName(e.Account) + ": " + oneLine(e.Err)})
	}
	mine := m.project().Sessions(m.ag.list)
	rows = append(rows, sessionTree(mine)...)
	switch {
	case len(mine) > 0:
	case m.ag.loading:
		rows = append(rows, agentRow{kind: rowInfo, text: m.t.AgentLoading})
	default:
		rows = append(rows, agentRow{kind: rowInfo, text: m.t.AgentNoSessions})
	}
	m.ag.rows = rows
	if !slices.ContainsFunc(rows, func(r agentRow) bool { return r.key() == m.ag.clicked }) {
		m.ag.clicked = "" // строки первого клика больше нет
	}
	m.ag.cursor = -1
	if m.ag.moved && prev != "" {
		for i, r := range rows {
			if r.key() == prev {
				m.ag.cursor = i
			}
		}
	}
	if m.ag.cursor < 0 {
		m.ag.cursor = m.agentBest()
	}
	m.agentScroll()
}

// sessionTree — строки сессий: верхний уровень и под каждой сессией её дочерние
// (Claude Desktop, Session.Parent), внутри уровня — свободные выше, дальше по имени.
// Сессия открыта дважды (в терминале и в Desktop) — дети под строкой Desktop: их
// запустил Desktop.
func sessionTree(ss []agent.Session) []agentRow {
	by := func(a, b agent.Session) int {
		return cmp.Or(cmp.Compare(a.Rank(), b.Rank()), cmp.Compare(a.Name, b.Name))
	}
	slices.SortStableFunc(ss, by)
	// Родитель для детей: строка сессии Parent, у Desktop — приоритет.
	host := map[string]int{}
	for i, s := range ss {
		if j, ok := host[s.SessionID]; !ok || (s.Route.App == "Desktop" && ss[j].Route.App != "Desktop") {
			host[s.SessionID] = i
		}
	}
	kids := map[int][]int{}
	var roots []int
	for i, s := range ss {
		if p, ok := host[s.Parent]; ok && s.Parent != "" && p != i {
			kids[p] = append(kids[p], i)
		} else {
			roots = append(roots, i)
		}
	}
	var rows []agentRow
	done := map[int]bool{}
	var walk func(i, depth int, last bool)
	walk = func(i, depth int, last bool) {
		if done[i] {
			return // связи по кругу не зацикливают
		}
		done[i] = true
		s := ss[i]
		rows = append(rows, agentRow{kind: rowSess, acc: s.Account, s: s, depth: depth, last: last})
		for n, k := range kids[i] {
			walk(k, depth+1, n == len(kids[i])-1)
		}
	}
	for _, i := range roots {
		walk(i, 0, false)
	}
	for i := range ss { // осиротевшие циклом — тоже в списке
		if !done[i] {
			walk(i, 0, false)
		}
	}
	return rows
}

// agentBest — строка курсора по умолчанию: первая свободная сессия проекта, иначе
// «Новая сессия».
func (m Model) agentBest() int {
	for i, r := range m.ag.rows {
		if r.kind == rowSess && r.s.Rank() == 0 {
			return i
		}
	}
	// Иначе — новая сессия, а не очередь эпика над ней.
	for i, r := range m.ag.rows {
		if r.kind == rowNew {
			return i
		}
	}
	return 0
}

// newIndex — номер аккаунта новой сессии в accs; выбранного нет (скрыт, не выбирался) —
// первый.
func (a agentState) newIndex() int {
	for i, x := range a.accs {
		if x.Dir == a.newDir {
			return i
		}
	}
	return 0
}

// newAccount — аккаунт новой сессии.
func (a agentState) newAccount() (agent.Account, bool) {
	if len(a.accs) == 0 {
		return agent.Account{}, false
	}
	return a.accs[a.newIndex()], true
}

// agentSwitchAccount — ←→: аккаунт новой сессии по кругу.
func (m *Model) agentSwitchAccount(d int) {
	if n := len(m.ag.accs); n > 1 {
		m.ag.newDir = m.ag.accs[(m.ag.newIndex()+d+n)%n].Dir
		m.ag.note = ""
	}
}

// curRow — строка под курсором; ok=false — курсора нет (пустой список).
func (a agentState) curRow() (agentRow, bool) {
	if a.cursor < 0 || a.cursor >= len(a.rows) {
		return agentRow{}, false
	}
	return a.rows[a.cursor], true
}

// agentMove двигает курсор по выбираемым строкам на d (±1).
func (m *Model) agentMove(d int) {
	n := len(m.ag.rows)
	for i := m.ag.cursor + d; i >= 0 && i < n; i += d {
		if m.ag.rows[i].selectable() {
			m.ag.cursor = i
			m.ag.moved = true
			m.ag.note = ""
			break
		}
	}
	m.agentScroll()
}

func (m *Model) agentEdge(last bool) {
	idx := []int{}
	for i, r := range m.ag.rows {
		if r.selectable() {
			idx = append(idx, i)
		}
	}
	if len(idx) == 0 {
		return
	}
	m.ag.cursor = idx[0]
	if last {
		m.ag.cursor = idx[len(idx)-1]
	}
	m.ag.moved = true
	m.ag.note = ""
	m.agentScroll()
}

// agentKey — клавиши открытого окна.
func (m *Model) agentKey(msg tea.KeyMsg) tea.Cmd {
	m.ag.clicked = ""
	if m.ag.busy != "" {
		// Идёт отправка или запуск: ждём ответа (Ctrl+C обработан раньше).
		return nil
	}
	if m.ag.editing {
		return m.agentEditKey(msg)
	}
	if msg.Type == tea.KeyRunes && len(msg.Runes) > 1 {
		if msg.Paste {
			return nil
		}
		var cmds []tea.Cmd
		for _, r := range msg.Runes {
			cmds = append(cmds, m.agentKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}))
			if !m.ag.open || m.ag.busy != "" || m.ag.editing {
				break
			}
		}
		return tea.Batch(cmds...)
	}
	k := layoutKey(msg.String()) // клавиши в любой раскладке (layout.go)
	if m.ag.conf.open {
		return m.agentSettingsKey(k)
	}
	switch k {
	case "esc", "q":
		m.ag = agentState{}
	case "?":
		m.openHelp("agent") // справка открыта на разделе окна; закрылась — окно на месте
	case "j", "down":
		m.agentMove(1)
	case "k", "up":
		m.agentMove(-1)
	case "g", "home":
		m.agentEdge(false)
	case "G", "end":
		m.agentEdge(true)
	case "left", "h":
		m.agentSwitchAccount(-1)
	case "right", "l":
		m.agentSwitchAccount(1)
	case "r":
		return m.reloadAgents()
	case "e":
		return m.startEdit(editSend, m.ag.tpl)
	case "s":
		m.openAgentSettings()
	case "enter":
		return m.agentEnter()
	case "o":
		return m.agentOpenRow()
	case "c":
		return m.agentCopy()
	case "n":
		return m.agentNew()
	}
	return nil
}

// agentCopy — c: скопировать команду и закрыть окно; тост говорит, куда вставить.
func (m *Model) agentCopy() tea.Cmd {
	text := m.ag.cmd()
	if agent.CheckText(text) != nil {
		m.ag.note = warn(m.t.AgentUnsafe)
		return nil
	}
	if err := m.o.Copy(text); err != nil {
		m.ag.note = warn(m.t.CopyFailed(oneLine(err)))
		return nil
	}
	r, _ := m.ag.curRow()
	m.ag = agentState{}
	toast := m.t.AgentCopiedOnly(card.CleanLine(text))
	if r.kind == rowSess {
		toast = m.t.AgentCopied(card.CleanLine(text), card.CleanLine(r.s.Name)+" ("+m.accName(r.acc)+")")
	}
	return m.showCopied(toast, agentToastFor)
}

// agentNew — n: новая сессия в выбранном аккаунте, с любой строки.
func (m *Model) agentNew() tea.Cmd {
	if acc, ok := m.ag.newAccount(); ok {
		return m.agentLaunch(acc)
	}
	return nil
}

// closeEdit закрывает поле ввода окна.
func (m *Model) closeEdit() {
	m.ag.editing = false
	m.ag.input.Blur()
}

// agentEditKey — правка шаблона: Enter — на эту отправку, Ctrl+S — ещё и по умолчанию.
func (m *Model) agentEditKey(msg tea.KeyMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		m.closeEdit()
		return nil
	case "enter", "ctrl+s":
		v := strings.TrimSpace(m.ag.input.Value())
		if m.ag.edit != editSend {
			// Настройки: шаблон по умолчанию или имя аккаунта, сохраняются сразу.
			// Не сохранилось — поле остаётся с текстом: исправить, не набирая заново.
			if m.applyEdit(v) {
				m.closeEdit()
			}
			return nil
		}
		if v == "" {
			v = agent.DefaultTemplate(m.ag.epic)
		}
		if msg.String() == "ctrl+s" {
			if !m.saveDefaultTemplate(v, m.ag.epic) {
				return nil
			}
			m.ag.note = m.t.AgentSavedTemplate
		}
		m.ag.tpl = v
		m.closeEdit()
		return nil
	}
	if msg.Paste {
		msg.Runes = []rune(strings.ReplaceAll(strings.ReplaceAll(string(msg.Runes), "\r", " "), "\n", " "))
	}
	var cmd tea.Cmd
	m.ag.input, cmd = m.ag.input.Update(msg)
	return cmd
}

// agentEnter — действие строки под курсором.
func (m *Model) agentEnter() tea.Cmd {
	r, ok := m.ag.curRow()
	if !ok {
		return nil
	}
	switch r.kind {
	case rowNew:
		return m.agentNew()
	case rowQueue:
		issue := m.ag.issue
		m.ag = agentState{}
		return m.openQueue(tree.EpicSet, issue)
	case rowSess:
		if r.s.Route.Kind == agent.Background {
			// В фоновую сессию не вписать: команда — в буфер, сессия открывается.
			if agent.CheckText(m.ag.cmd()) != nil {
				m.ag.note = warn(m.t.AgentUnsafe)
				return nil
			}
			if err := m.o.Copy(m.ag.cmd()); err != nil {
				m.ag.note = warn(m.t.CopyFailed(oneLine(err)))
				return nil
			}
			return m.agentOpen(r.s, true)
		}
		m.ag.busy = m.t.AgentSending
		issue, s, text, root, ag := m.ag.issue, r.s, m.ag.cmd(), m.ctx, m.o.Agents
		return func() tea.Msg {
			// Herdr сам ограничивает ожидание (10 с); общий предел — с запасом.
			ctx, cancel := context.WithTimeout(root, 30*time.Second)
			defer cancel()
			return agentSentMsg{issue: issue, s: s, cmd: text, err: ag.Send(ctx, s, text)}
		}
	}
	return nil
}

// agentLaunch запускает фоновую сессию аккаунта acc с командой.
func (m *Model) agentLaunch(acc agent.Account) tea.Cmd {
	m.ag.busy = m.t.AgentLaunching
	sp, root, ag := m.launchSpec(m.ag.issue, m.ag.cmd(), m.ag.epic), m.ctx, m.o.Agents
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(root, agentLaunchTimeout)
		defer cancel()
		l, err := ag.Launch(ctx, acc, sp)
		return agentLaunchedMsg{issue: sp.Name, acc: acc, cmd: sp.Text, l: l, err: err}
	}
}

// launchSpec — новая сессия задачи id с командой text в папке проекта. Правило сессии —
// прогресс по шагам (agent.ProgressRule); эпику его не дают — его прогресс считают
// тикеты; выключено в настройках — никому.
func (m Model) launchSpec(id, text string, epic bool) agent.LaunchSpec {
	sp := agent.LaunchSpec{Dir: m.projectDir(), Name: id, Text: text}
	if !epic && !m.o.Agents.Config().NoProgress {
		sp.Rule = agent.ProgressRule(id)
	}
	return sp
}

// quickLaunch — клавиша A: новая сессия в последнем аккаунте без выбора. Аккаунт
// ещё не выбирался или пропал — открывается окно. Пока идёт запуск, окно открыто
// со строкой «запускаю…» (список не собирается): видно, что происходит, а ответ
// запуска его закроет.
func (m *Model) quickLaunch() tea.Cmd {
	if ok, cmd := m.agentTarget(launchQuick); !ok {
		return cmd
	}
	last := m.o.Agents.Config().LastAccount
	if m.o.Agents.ConfigErr() != nil {
		// Настройки не прочитаны: окно покажет предупреждение, а не молча запустит.
		last = ""
	}
	for _, a := range m.o.Agents.Accounts() {
		if last != "" && a.Dir == last {
			m.initAgent() // newDir — этот аккаунт
			m.ag.cursor = 0
			return m.agentLaunch(a)
		}
	}
	return m.openAgent()
}

// agentOpenRow — o: открыть сессию под курсором здесь же (фоновую или Herdr).
func (m *Model) agentOpenRow() tea.Cmd {
	r, ok := m.ag.curRow()
	if !ok || r.kind != rowSess {
		return nil
	}
	c := m.o.Agents.OpenCmd(r.s)
	if c == nil {
		m.ag.note = m.t.AgentNotOpenable
		return nil
	}
	return m.agentExec(c, false)
}

// agentOpen закрывает окно и отдаёт терминал сессии (claude attach, hc attach); по
// выходу bdv возвращается (agentOpenedMsg).
func (m *Model) agentOpen(s agent.Session, copied bool) tea.Cmd {
	c := m.o.Agents.OpenCmd(s)
	if c == nil && copied {
		// Открыть отсюда нельзя, но команда уже в буфере: так и сказать.
		m.ag.note = m.t.AgentNotOpenable
		return m.showCopied(m.t.AgentPastedHint, copiedFor)
	}
	if c == nil {
		return nil
	}
	return m.agentExec(c, copied)
}

// agentExec закрывает окно и запускает c на весь терминал.
func (m *Model) agentExec(c *exec.Cmd, copied bool) tea.Cmd {
	m.ag = agentState{}
	m.last = nil
	return m.o.Exec(c, func(err error) tea.Msg { return agentOpenedMsg{copied: copied, err: err} })
}

func (m *Model) onAgentSent(msg agentSentMsg) tea.Cmd {
	if !m.ag.open {
		return nil
	}
	m.ag = agentState{}
	var rec tea.Cmd
	if msg.err == nil || errors.Is(msg.err, agent.ErrNoEnter) {
		// Команда в сессии (Enter мог не нажаться — она уже вписана): карточка задачи
		// покажет эту сессию.
		rec = m.record(agent.DispatchOf(m.projectDir(), msg.issue, msg.s, m.o.Now()))
	}
	return tea.Batch(rec, m.sentToast(msg))
}

// sentToast — тост итога отправки msg.
func (m *Model) sentToast(msg agentSentMsg) tea.Cmd {
	cmd := card.CleanLine(msg.cmd)
	sess := card.CleanLine(msg.s.Name) + " (" + m.accName(msg.s.Account) + ")"
	var fb *agent.Fallback
	switch {
	case msg.err == nil:
		return m.showToast(m.t.AgentSent(cmd, card.CleanLine(msg.s.Name), msg.s.Route.Kind.Label()), agentToastFor)
	case errors.As(msg.err, &fb):
		if err := m.o.Copy(msg.cmd); err != nil {
			return m.showToast(warn(m.t.CopyFailed(oneLine(err))), agentToastFor)
		}
		s := m.t.AgentCopied(cmd, sess)
		if why := m.agentWhy(fb); why != "" {
			s += " · " + why
		}
		if fb.Reason == agent.ReasonFailed {
			// Скопировано, но терминал выдал ошибку — это не удача: красным в строке статуса.
			return m.showToast(warn(s), agentToastFor)
		}
		return m.showCopied(s, agentToastFor)
	case errors.Is(msg.err, agent.ErrUnsafeText):
		return m.showToast(warn(m.t.AgentUnsafe), agentToastFor)
	case errors.Is(msg.err, agent.ErrNoEnter):
		return m.showToast(m.t.AgentNoEnter(cmd, card.CleanLine(msg.s.Name)), agentToastFor)
	case errors.Is(msg.err, agent.ErrNotConfirmed):
		return m.showToast(warn(m.t.AgentNotConfirmed(card.CleanLine(msg.s.Name))), agentToastFor)
	}
	return m.showToast(warn(m.t.AgentSendFailed(oneLine(msg.err))), agentToastFor)
}

// agentWhy — почему команда скопирована, а не вписана; "" — понятно из колонки.
func (m Model) agentWhy(fb *agent.Fallback) string {
	switch fb.Reason {
	case agent.ReasonDraft:
		return m.t.AgentWhyDraft
	case agent.ReasonNoPrompt:
		return m.t.AgentWhyNoPrompt
	case agent.ReasonFailed:
		return oneLine(fb.Err)
	}
	return ""
}

func (m *Model) onAgentLaunched(msg agentLaunchedMsg) tea.Cmd {
	if !m.ag.open {
		return nil
	}
	m.ag = agentState{}
	if errors.Is(msg.err, agent.ErrUnsafeText) {
		return m.showToast(warn(m.t.AgentUnsafe), agentToastFor)
	}
	if msg.err != nil {
		return m.showToast(warn(m.t.AgentLaunchFailed(oneLine(msg.err))), agentToastFor)
	}
	rec := m.record(agent.Dispatch{Project: m.projectDir(), Issue: msg.issue, Account: msg.acc.Dir,
		ID: msg.l.ID, Name: msg.l.Name, Cwd: m.projectDir(), At: m.o.Now()})
	cfg := m.o.Agents.Config()
	if cfg.LastAccount != msg.acc.Dir {
		cfg.LastAccount = msg.acc.Dir
		// Не записалось — A просто снова откроет окно.
		_ = m.o.Agents.SaveConfig(cfg)
	}
	// «o открыть» — только если id известен: иначе открывать нечего.
	text := m.t.AgentLaunched(card.CleanLine(msg.l.Name), m.accName(msg.acc))
	if msg.l.ID != "" {
		text += " · " + m.t.AgentViaOpen
	}
	cmd := tea.Batch(rec, m.showToast(text, agentToastFor))
	m.last = nil
	if msg.l.ID != "" {
		m.last = &lastLaunch{s: agent.BackgroundSession(msg.acc, msg.l.ID, msg.l.Name), toast: m.toastSeq}
	}
	return cmd
}

func (m *Model) onAgentOpened(msg agentOpenedMsg) tea.Cmd {
	switch {
	case msg.err != nil:
		return m.showToast(warn(m.t.AgentOpenFailed(oneLine(msg.err))), agentToastFor)
	case msg.copied:
		return m.showCopied(m.t.AgentPastedHint, copiedFor)
	}
	return nil
}

// openLaunched — o в главном экране, пока виден тост о запуске: открыть ту сессию.
func (m *Model) openLaunched() (tea.Cmd, bool) {
	if m.last == nil || m.toast == "" || m.toastSeq != m.last.toast {
		return nil, false
	}
	l := *m.last
	m.toast, m.toastCopied = "", false
	return m.agentOpen(l.s, false), true
}

// configErr — причина ошибки записи config.json для экрана: занят другим bdv — своими
// словами каталога, иначе первая строка ошибки.
func (m Model) configErr(err error) string {
	if errors.Is(err, files.ErrLocked) {
		return m.t.ConfigBusy
	}
	return oneLine(err)
}

// oneLine — первая непустая строка ошибки без управляющих символов: firstLine режет
// только ошибки bd, а ошибки claude, tmux и hc бывают многострочными.
func oneLine(err error) string {
	if err == nil {
		return ""
	}
	for l := range strings.SplitSeq(firstLine(err), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			return card.CleanLine(l)
		}
	}
	return ""
}
