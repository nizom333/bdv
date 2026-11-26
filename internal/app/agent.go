package app

import (
	"cmp"
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/nizom333/bdv/internal/agent"
	"github.com/nizom333/bdv/internal/card"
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
	Launch(ctx context.Context, acc agent.Account, dir, name, text string) (agent.Launched, error)
	// OpenCmd — команда, открывающая сессию в этом терминале; nil — не открыть.
	OpenCmd(s agent.Session) *exec.Cmd
	// Настройки (s в окне): все аккаунты со скрытыми, имя и скрытие, файл настроек.
	AllAccounts() []agent.Account
	SetAccount(a agent.AccountConf) error
	ConfigPath() string
	// Reload перечитывает файл настроек (его могли исправить, пока bdv открыт).
	Reload()
	// Record запоминает, куда отправлена задача; Dispatched — последняя отправка задачи
	// проекта (карточка показывает её сессию).
	Record(d agent.Dispatch) error
	Dispatched(project, issue string) (agent.Dispatch, bool)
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
	rowNew  agentRowKind = iota // новая сессия аккаунта acc
	rowSess                     // сессия s
	rowHead                     // заголовок секции text
	rowErr                      // ошибка аккаунта: text
	rowInfo                     // приглушённый текст: ищу сессии, сессий нет
)

type agentRow struct {
	kind agentRowKind
	acc  agent.Account
	s    agent.Session
	text string
	mine bool // сессия в папке этого проекта
}

func (r agentRow) selectable() bool { return r.kind == rowNew || r.kind == rowSess }

// key — строка между пересборками списка: на ней остаётся курсор.
func (r agentRow) key() string {
	switch r.kind {
	case rowNew:
		return "new:" + r.acc.Dir
	case rowSess:
		return "s:" + r.acc.Dir + ":" + r.s.SessionID + ":" + r.s.ID + ":" + strconv.Itoa(r.s.PID)
	}
	return ""
}

// agentState — окно «Отправить агенту».
type agentState struct {
	open  bool
	issue string // полный id задачи
	short string
	title string
	tpl   string // шаблон команды на эту отправку
	epic  bool   // задача — эпик (спека): шаблон для эпиков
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

// accName — имя аккаунта на экране.
func (m Model) accName(a agent.Account) string {
	if a.Name == "" && a.Main {
		return m.t.AgentMainAccount
	}
	return card.CleanLine(a.Name)
}

// projectDir — корень проекта: там запускаются новые сессии и по нему делятся секции.
func (m Model) projectDir() string {
	if m.o.ProjectDir != "" {
		return m.o.ProjectDir
	}
	return m.o.InitDir
}

// agentTarget — выбранная задача для отправки; ok=false — тост, что нечего отправлять.
func (m *Model) agentTarget() (ok bool, cmd tea.Cmd) {
	if m.o.Agents == nil {
		return false, m.showToast(warn(m.t.AgentUnavailable), toastFor)
	}
	// Файл настроек мог измениться (или его исправили): окно — по свежему.
	m.o.Agents.Reload()
	if m.selectedIssue() == nil {
		return false, m.showToast(m.t.AgentPickTask, toastFor)
	}
	return true, nil
}

// showToast показывает тост на d; старый таймер его не снимет (seq).
func (m *Model) showToast(s string, d time.Duration) tea.Cmd {
	m.toast = s
	m.toastSeq++
	return m.o.After(d, toastClearMsg{seq: m.toastSeq})
}

// openAgent открывает окно для выбранной задачи и запускает сбор списка.
func (m *Model) openAgent() tea.Cmd {
	if ok, cmd := m.agentTarget(); !ok {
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
		issue: card.CleanLine(iss.ID),
		short: card.CleanLine(strings.TrimPrefix(iss.ID, m.prefix)),
		title: card.CleanLine(iss.Title),
		tpl:   cfg.Template(),
		input: in,
		accs:  m.o.Agents.Accounts(),
	}
	if iss.IssueType == "epic" {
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

// inProject — папка сессии внутри корня проекта.
func inProject(cwd, root string) bool {
	if root == "" || cwd == "" {
		return false
	}
	cwd, root = filepath.Clean(cwd), filepath.Clean(root)
	return cwd == root || strings.HasPrefix(cwd, root+string(filepath.Separator))
}

// agentRows строит строки окна и ставит курсор: на ту же строку, что была, а пока
// человек не двигал курсор — на лучшую (agentBest).
func (m *Model) agentRows() {
	prev := ""
	if m.ag.cursor < len(m.ag.rows) {
		prev = m.ag.rows[m.ag.cursor].key()
	}
	var rows []agentRow
	for _, a := range m.ag.accs {
		rows = append(rows, agentRow{kind: rowNew, acc: a})
	}
	// Ошибки аккаунтов — сразу под их строками «новая сессия», на виду.
	for _, e := range m.ag.list.Errors {
		rows = append(rows, agentRow{kind: rowErr, text: m.accName(e.Account) + ": " + oneLine(e.Err)})
	}
	if m.ag.loading && len(m.ag.list.Sessions) == 0 {
		rows = append(rows, agentRow{kind: rowInfo, text: m.t.AgentLoading})
	} else {
		var mine, other []agent.Session
		for _, s := range m.ag.list.Sessions {
			if inProject(s.Cwd, m.projectDir()) {
				mine = append(mine, s)
			} else {
				other = append(other, s)
			}
		}
		by := func(a, b agent.Session) int {
			return cmp.Or(cmp.Compare(a.Rank(), b.Rank()), cmp.Compare(a.Name, b.Name))
		}
		slices.SortStableFunc(mine, by)
		slices.SortStableFunc(other, by)
		if len(mine) > 0 {
			name := card.CleanLine(m.o.Project)
			if name == "" {
				name = filepath.Base(m.projectDir())
			}
			rows = append(rows, agentRow{kind: rowHead, text: m.t.AgentThisProject(name)})
			for _, s := range mine {
				rows = append(rows, agentRow{kind: rowSess, acc: s.Account, s: s, mine: true})
			}
		}
		if len(other) > 0 {
			head := m.t.AgentOthers
			if len(mine) == 0 {
				head = m.t.AgentOpenSessions
			}
			rows = append(rows, agentRow{kind: rowHead, text: head})
			for _, s := range other {
				rows = append(rows, agentRow{kind: rowSess, acc: s.Account, s: s})
			}
		}
		if len(mine)+len(other) == 0 {
			rows = append(rows, agentRow{kind: rowInfo, text: m.t.AgentNoSessions})
		}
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

// agentBest — строка курсора по умолчанию: первая свободная сессия этого проекта,
// иначе «новая сессия» последнего аккаунта, иначе первая.
func (m Model) agentBest() int {
	for i, r := range m.ag.rows {
		if r.mine && r.s.Rank() == 0 {
			return i
		}
	}
	last := m.o.Agents.Config().LastAccount
	for i, r := range m.ag.rows {
		if r.kind == rowNew && r.acc.Dir == last {
			return i
		}
	}
	return 0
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
	case "j", "down":
		m.agentMove(1)
	case "k", "up":
		m.agentMove(-1)
	case "g", "home":
		m.agentEdge(false)
	case "G", "end":
		m.agentEdge(true)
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
	return m.showToast(toast, agentToastFor)
}

// agentNew — n: новая сессия в аккаунте строки под курсором (без строк — в последнем
// выбранном или первом).
func (m *Model) agentNew() tea.Cmd {
	if r, ok := m.ag.curRow(); ok && r.selectable() {
		return m.agentLaunch(r.acc)
	}
	if len(m.ag.accs) == 0 {
		return nil
	}
	acc := m.ag.accs[0]
	for _, a := range m.ag.accs {
		if a.Dir == m.o.Agents.Config().LastAccount {
			acc = a
		}
	}
	return m.agentLaunch(acc)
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
			v = agent.DefaultCommand
			if m.ag.epic {
				v = agent.DefaultSpecCommand
			}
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
		return m.agentLaunch(r.acc)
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
	dir, name, text, root, ag := m.projectDir(), m.ag.issue, m.ag.cmd(), m.ctx, m.o.Agents
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(root, agentLaunchTimeout)
		defer cancel()
		l, err := ag.Launch(ctx, acc, dir, name, text)
		return agentLaunchedMsg{issue: name, acc: acc, cmd: text, l: l, err: err}
	}
}

// quickLaunch — клавиша A: новая сессия в последнем аккаунте без выбора. Аккаунт
// ещё не выбирался или пропал — открывается окно. Пока идёт запуск, окно открыто
// со строкой «запускаю…» (список не собирается): видно, что происходит, а ответ
// запуска его закроет.
func (m *Model) quickLaunch() tea.Cmd {
	if ok, cmd := m.agentTarget(); !ok {
		return cmd
	}
	last := m.o.Agents.Config().LastAccount
	if m.o.Agents.ConfigErr() != nil {
		// Настройки не прочитаны: окно покажет предупреждение, а не молча запустит.
		last = ""
	}
	for _, a := range m.o.Agents.Accounts() {
		if last != "" && a.Dir == last {
			m.initAgent()
			for i, r := range m.ag.rows {
				if r.kind == rowNew && r.acc.Dir == a.Dir {
					m.ag.cursor = i
				}
			}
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
		return m.showToast(s, agentToastFor)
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
		ID: msg.l.ID, Name: msg.l.Name, At: m.o.Now()})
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
		return m.showToast(m.t.AgentPastedHint, toastFor)
	}
	return nil
}

// openLaunched — o в главном экране, пока виден тост о запуске: открыть ту сессию.
func (m *Model) openLaunched() (tea.Cmd, bool) {
	if m.last == nil || m.toast == "" || m.toastSeq != m.last.toast {
		return nil, false
	}
	l := *m.last
	m.toast = ""
	return m.agentOpen(l.s, false), true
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

// --- Вид окна ---

// Раскладка окна: над списком рамка, строка команды (или файла настроек) и пустая;
// всего обвязки — ещё пустая, подсказка, клавиши и нижняя рамка.
const (
	agentListTop = 3 // строк окна над первой строкой списка
	agentChrome  = 9 // строк окна вне списка (с рамкой) плюс поля экрана
)

// agentBox — размеры окна: ширина целиком (с рамкой) по содержимому, но не шире
// экрана без полей, и высота списка строк.
func (m Model) agentBox() (bw, listH int) {
	aw, sw, vw := m.agentCols()
	want := 4 + m.agentNameW() + 1 + aw + 1 + sw + 1 + vw
	// Окно не уже полной строки клавиш, пока экран позволяет: узко — короткая.
	want = max(want, ansi.StringWidth(m.t.AgentKeys), ansi.StringWidth(m.t.AgentEditKeys))
	want = max(want, ansi.StringWidth(m.t.AgentCommand+" "+m.ag.cmd()+"  "+m.t.AgentEdit))
	if m.ag.conf.open {
		want = m.settingsWidth()
	}
	bw = min(m.width-4, want+4)
	if bw < 30 {
		bw = m.width
	}
	// Рамка (2), команда, пустая, пустая, подсказка, клавиши — 7 строк обвязки.
	n := len(m.ag.rows)
	if m.ag.conf.open {
		n = m.ag.conf.lines()
	}
	listH = max(1, min(n, m.height-agentChrome))
	return bw, listH
}

// agentNameW — ширина колонки имени: самое длинное имя, от 12 до 36.
func (m Model) agentNameW() int {
	w := ansi.StringWidth(strings.TrimPrefix(m.t.AgentNewSession, "+ "))
	for _, r := range m.ag.rows {
		if r.kind == rowSess {
			w = max(w, ansi.StringWidth(card.CleanLine(r.s.Name)))
		}
	}
	return max(12, min(w, 36))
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
	line := msg.Y - y0 - agentListTop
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
	bw, listH := m.agentBox()
	iw := max(1, bw-4) // ширина текста: рамка и поле в один пробел с каждой стороны
	if m.ag.conf.open {
		var body []string
		for _, l := range m.agentSettingsLines(iw, listH) {
			body = append(body, " "+l+" ")
		}
		keys := m.t.AgentSettingsKeys
		if m.ag.editing {
			keys = m.t.AgentSaveKeys
		}
		body = append(body, "", " "+fit(m.agentSettingsHint(), iw)+" ", " "+fit(faintSt.Render(keys), iw)+" ")
		return frame(m.t.AgentSettingsTitle, body, bw, true)
	}
	body := []string{" " + m.agentCmdLine(iw) + " ", ""}
	for i := m.ag.offset; i < len(m.ag.rows) && i < m.ag.offset+listH; i++ {
		body = append(body, " "+m.agentRowLine(i, iw)+" ")
	}
	body = append(body, "", " "+fit(m.agentHint(), iw)+" ")
	keys := m.t.AgentKeys
	if ansi.StringWidth(keys) > iw {
		// Узко: без «↑↓ выбор», чтобы Esc был виден.
		keys = m.t.AgentKeysShort
	}
	if m.ag.editing {
		keys = m.t.AgentEditKeys
	}
	body = append(body, " "+fit(faintSt.Render(keys), iw)+" ")
	return frame(m.t.AgentTitle(card.CleanLine(m.ag.issue)), body, bw, true)
}

// agentCmdLine — «Команда: …» и справа «e изменить»; при правке — шаблон в поле ввода.
func (m Model) agentCmdLine(w int) string {
	label, val, right := m.t.AgentCommand, accentSt.Render(card.CleanLine(m.ag.cmd())), m.t.AgentEdit
	if m.ag.editing {
		label, val, right = m.t.AgentTemplate, m.ag.input.View(), m.t.AgentPlaceholders
	}
	left := boldSt.Render(label) + " " + val
	rw := ansi.StringWidth(right)
	if w-rw-1 < 20 {
		return fit(left, w)
	}
	return fit(left, w-rw-1) + " " + faintSt.Render(right)
}

// agentCols — ширины колонок аккаунта, статуса и доставки.
func (m Model) agentCols() (aw, sw, vw int) {
	for _, r := range m.ag.rows {
		if r.kind == rowNew || r.kind == rowSess {
			aw = max(aw, ansi.StringWidth(m.accName(r.acc)))
		}
	}
	aw = min(aw, 14)
	for _, s := range []string{m.t.AgentIdle, m.t.AgentBusy, m.t.AgentBackground} {
		sw = max(sw, ansi.StringWidth(s))
	}
	for _, s := range []string{"→ Herdr", "→ iTerm2", m.t.AgentViaClipboard, m.t.AgentViaOpen} {
		vw = max(vw, ansi.StringWidth(s))
	}
	return aw, sw, vw
}

// agentRowLine — строка списка i шириной w.
func (m Model) agentRowLine(i, w int) string {
	r := m.ag.rows[i]
	sel := i == m.ag.cursor
	switch r.kind {
	case rowHead:
		t := "── " + r.text + " "
		return faintSt.Render(t + strings.Repeat("─", max(0, w-ansi.StringWidth(t))))
	case rowErr:
		return fit(warn(r.text), w)
	case rowInfo:
		return fit(faintSt.Render("  "+r.text), w)
	}
	aw, sw, vw := m.agentCols()
	// Узко — колонки сокращаются, а не пропадают: доставка становится значком,
	// аккаунт — тремя буквами, и только потом уходит статус. Имя важнее всего.
	// Имя — по самому длинному, остаток ширины уходит вправо, а не в разрыв.
	shortVia, shortAcc, showStatus := false, false, true
	nw := min(m.agentNameW(), w-4-aw-sw-vw-3)
	if nw < 12 {
		shortVia, nw = true, nw+vw-2
		vw = 2
	}
	if nw < 12 && aw > 3 && m.accsDistinctIn3() {
		shortAcc, nw = true, nw+aw-3
		aw = 3
	}
	if nw < 12 {
		showStatus, nw = false, nw+sw+1
	}
	nw = max(4, min(nw, m.agentNameW()))
	mark, name, status, via := "+ ", strings.TrimPrefix(m.t.AgentNewSession, "+ "), "", ""
	// Цвет статуса — как у задач: свободна — зелёная (closed), занята — жёлтая
	// (in_progress); фоновая и «только копия» приглушены.
	plain := lipgloss.NewStyle()
	stSt, viaSt := plain, plain
	if r.kind == rowSess {
		name = card.CleanLine(r.s.Name)
		switch {
		case r.s.Route.Kind == agent.Background:
			mark, status = "○ ", m.t.AgentBackground
		case r.s.Busy:
			mark, status, stSt = "◐ ", m.t.AgentBusy, card.StatusStyle("in_progress")
		default:
			mark, status, stSt = "● ", m.t.AgentIdle, card.StatusStyle("closed")
		}
		via = m.viaText(r.s.Route.Kind, shortVia)
		if !r.s.Route.Kind.Typeable() && r.s.Route.Kind != agent.Background {
			viaSt = faintSt
		}
	}
	cur := "  "
	if sel {
		cur = "▸ "
	}
	acc := m.accName(r.acc)
	if shortAcc {
		acc = ansi.Truncate(acc, 3, "")
	}
	base := rowBase(sel, true)
	if r.kind == rowSess && r.s.Route.Kind == agent.Background && !sel {
		base = base.Faint(true)
	}
	segs := []seg{{cur, plain}, {mark, stSt}, {fit(name, nw) + " " + fit(acc, aw), plain}}
	if showStatus {
		segs = append(segs, seg{" ", plain}, seg{fit(status, sw), stSt})
	}
	if via != "" {
		segs = append(segs, seg{" ", plain}, seg{via, viaSt})
	}
	return row(base, w, segs...)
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

// viaText — колонка доставки: «→ Herdr», «→ буфер», «o открыть»; short — значок для
// узкого экрана: →H, →t, →i, ⧉, o.
func (m Model) viaText(k agent.RouteKind, short bool) string {
	switch {
	case k == agent.Background && short:
		return "o"
	case k == agent.Background:
		return m.t.AgentViaOpen
	case short && k.Typeable():
		return "→" + k.Label()[:1]
	case short:
		return "⧉"
	case !k.Typeable():
		return m.t.AgentViaClipboard
	}
	return "→ " + k.Label()
}

// agentHint — строка под списком: идёт отправка, сообщение или что сделает Enter.
func (m Model) agentHint() string {
	switch {
	case m.ag.busy != "":
		return faintSt.Render(m.ag.busy)
	case m.ag.note != "":
		return m.ag.note
	}
	r, _ := m.ag.curRow()
	switch r.kind {
	case rowNew:
		return faintSt.Render(m.t.AgentNewHint(m.tildePath(m.projectDir())))
	case rowSess:
		switch {
		case r.s.Route.Kind == agent.Background:
			return faintSt.Render(m.t.AgentBgHint)
		case r.s.Route.Kind == agent.Clipboard:
			return faintSt.Render(m.t.AgentClipHint)
		case r.s.Busy:
			return faintSt.Render(m.t.AgentBusyHint)
		case r.s.Route.Kind == agent.Herdr:
			return faintSt.Render(m.t.AgentHerdrHint(m.tildePath(r.s.Cwd)))
		}
		return faintSt.Render(m.t.AgentSessHint(m.tildePath(r.s.Cwd)))
	}
	return ""
}

// tildePath сокращает домашнюю папку до ~.
func (m Model) tildePath(p string) string {
	if home := m.o.Home; home != "" && (p == home || strings.HasPrefix(p, home+string(filepath.Separator))) {
		return "~" + p[len(home):]
	}
	return p
}
