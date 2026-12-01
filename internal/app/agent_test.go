package app

import (
	"context"
	"errors"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/nizom333/bdv/internal/agent"
	"github.com/nizom333/bdv/internal/i18n"
)

// fakeAgents — подмена сессий Claude Code: заготовленный список, запись отправок,
// запусков и attach.
type fakeAgents struct {
	cfg       agent.Config
	cfgErr    error
	saveErr   error
	accs      []agent.Account
	listing   agent.Listing
	sendErr   error
	launched  agent.Launched
	launchErr error

	lists       int
	sent        []string // «сессия: текст»
	launches    []string // «аккаунт|папка|имя|текст»
	rules       []string // правило сессии каждого запуска ("" — без правила)
	opened      []string // OpenCmd: «аккаунт|id» или «аккаунт|hc:терминал»
	saved       []agent.Config
	accountSets []string // SetAccount: «папка|имя|скрыт»
	fixOnReload bool     // Reload «находит» исправленный config.json
	records     []agent.Dispatch
	stopped     []string // Stop: имена сессий
	queue       *agent.Queue
	queueSaves  int
}

func (f *fakeAgents) Queue(string) (*agent.Queue, error) {
	if f.queue == nil {
		return nil, nil
	}
	q := *f.queue
	return &q, nil
}
func (f *fakeAgents) SaveQueue(q *agent.Queue) error {
	c := *q
	f.queue = &c
	f.queueSaves++
	return nil
}
func (f *fakeAgents) ClearQueue(string) error {
	f.queue = nil
	return nil
}
func (f *fakeAgents) Record(d agent.Dispatch) error {
	f.records = append(f.records, d)
	return nil
}
func (f *fakeAgents) Stop(_ context.Context, s agent.Session) error {
	f.stopped = append(f.stopped, s.Name)
	return nil
}
func (f *fakeAgents) Forget(project string, d agent.Dispatch) error {
	f.records = slices.DeleteFunc(f.records, func(x agent.Dispatch) bool {
		return x.Project == project && x.Account == d.Account && x.SessionID == d.SessionID && x.ID == d.ID
	})
	return nil
}
func (f *fakeAgents) Dispatches(project string) []agent.Dispatch {
	var out []agent.Dispatch
	for _, d := range f.records {
		if d.Project == project {
			out = append(out, d)
		}
	}
	return out
}

var (
	accMain   = agent.Account{Main: true, Dir: "/h/.claude"}
	accOffice = agent.Account{Name: "office", Dir: "/h/.claude-office"}
)

func (f *fakeAgents) Config() agent.Config { return f.cfg }
func (f *fakeAgents) ConfigErr() error     { return f.cfgErr }
func (f *fakeAgents) Reload() {
	if f.fixOnReload {
		f.cfgErr = nil
	}
}
func (f *fakeAgents) Accounts() []agent.Account {
	var out []agent.Account
	for _, a := range f.accs {
		if !a.Hidden {
			out = append(out, a)
		}
	}
	return out
}
func (f *fakeAgents) AllAccounts() []agent.Account { return slices.Clone(f.accs) }
func (f *fakeAgents) ConfigPath() string           { return "/h/.config/bdv/config.json" }
func (f *fakeAgents) SetAccount(c agent.AccountConf) error {
	dir, name, hidden := c.Dir, c.Name, c.Hidden
	if f.saveErr != nil {
		return f.saveErr
	}
	for i, a := range f.accs {
		if a.Dir == dir {
			f.accs[i].Name, f.accs[i].Hidden = name, hidden
		}
	}
	f.accountSets = append(f.accountSets, dir+"|"+name+"|"+strconv.FormatBool(hidden))
	return nil
}
func (f *fakeAgents) SaveConfig(c agent.Config) error {
	if f.saveErr != nil {
		return f.saveErr
	}
	f.cfg = c
	f.saved = append(f.saved, c)
	return nil
}
func (f *fakeAgents) List(context.Context, []agent.Account) agent.Listing {
	f.lists++
	// Копия: тест меняет f.listing между запросами, как меняются настоящие сессии.
	return agent.Listing{Sessions: slices.Clone(f.listing.Sessions), Errors: slices.Clone(f.listing.Errors)}
}
func (f *fakeAgents) Send(_ context.Context, s agent.Session, text string) error {
	f.sent = append(f.sent, s.Name+": "+text)
	return f.sendErr
}
func (f *fakeAgents) Launch(_ context.Context, acc agent.Account, sp agent.LaunchSpec) (agent.Launched, error) {
	f.launches = append(f.launches, acc.Dir+"|"+sp.Dir+"|"+sp.Name+"|"+sp.Text)
	f.rules = append(f.rules, sp.Rule)
	return f.launched, f.launchErr
}
func (f *fakeAgents) OpenCmd(s agent.Session) *exec.Cmd {
	// Что открывать, решает настоящий agent.Service: подделка не повторяет его логику.
	c := (&agent.Service{BaseEnv: []string{}}).OpenCmd(s)
	if c == nil {
		return nil
	}
	f.opened = append(f.opened, s.Account.Dir+"|"+strings.Join(c.Args, " "))
	// Безвредная команда: harness всё равно не запускает её (Options.Exec).
	return exec.Command("true")
}

func sess(name, cwd string, acc agent.Account, k agent.RouteKind, busy bool) agent.Session {
	s := agent.Session{Name: name, Cwd: cwd, Account: acc, SessionID: name, PID: 1, Busy: busy, Route: agent.Route{Kind: k, Target: "x"}}
	if k == agent.Background {
		s.ID, s.PID = "bg-"+name, 0
	}
	return s
}

// desktop — сессия в Claude Desktop: вписать нельзя, только скопировать.
func desktop(s agent.Session) agent.Session {
	s.Route.App = "Desktop"
	return s
}

func newFakeAgents() *fakeAgents {
	return &fakeAgents{
		accs: []agent.Account{accMain, accOffice},
		listing: agent.Listing{Sessions: []agent.Session{
			sess("other-free", "/p/elsewhere", accMain, agent.Herdr, false),
			sess("proj-busy", "/p/proj", accMain, agent.Tmux, true),
			sess("proj-free", "/p/proj/sub", accMain, agent.Herdr, false),
			sess("proj-bg", "/p/proj", accMain, agent.Background, false),
			desktop(sess("ghost", "/p/proj", accOffice, agent.Clipboard, false)),
			sess("rh-free", "/p/proj", accOffice, agent.Herdr, false),
		}},
		launched: agent.Launched{ID: "d85d", Name: "ep.1"},
	}
}

// agentHarness — bdv с подменой сессий; выбрана задача ep.1. Здесь она ничего не ждёт
// (fixtureFree), иначе a и A открыли бы окно «Сначала» (blocked.go).
func agentHarness(t *testing.T, f *fakeAgents, opts ...func(*Options)) *harness {
	t.Helper()
	h := newFlatHarness(t, fixtureFree(), append([]func(*Options){func(o *Options) {
		o.Agents = f
		o.ProjectDir = "/p/proj"
		o.Project = "proj"
		// claude attach не запускается: сразу как будто человек вышел из сессии.
		o.Exec = func(_ *exec.Cmd, cb tea.ExecCallback) tea.Cmd {
			return func() tea.Msg { return cb(nil) }
		}
	}}, opts...)...)
	h.keys("j")
	h.wantSelected("ep.1")
	return h
}

// fixtureFree — fixtureMain, где ep.1 не ждёт bl.
func fixtureFree() string {
	return strings.Replace(fixtureMain, `,{"issue_id":"ep.1","depends_on_id":"bl","type":"blocks"}`, "", 1)
}

// agentBox — строки окна агента с экрана (между его уголками), без рамки.
func (h *harness) agentBox() []string {
	h.t.Helper()
	ls := h.viewLines()
	for y, l := range ls {
		pl := []rune(ansi.Strip(l))
		x0 := slices.Index(pl, '╭')
		if x0 < 0 || !strings.Contains(string(pl[x0:]), "Claude Code") {
			continue
		}
		x1 := x0 + slices.Index(pl[x0:], '╮')
		var out []string
		for _, b := range ls[y+1:] {
			r := []rune(ansi.Strip(b))
			if len(r) <= x1 || r[x0] == '╰' {
				break
			}
			out = append(out, string(r[x0+1:x1]))
		}
		return out
	}
	h.t.Fatalf("окна агента нет на экране:\n%s", h.view())
	return nil
}

// agentList — строки списка окна: между разделителем «Sessions» и следующим.
func (h *harness) agentList() []string {
	var out []string
	in := false
	for _, l := range h.agentBox() {
		sep := strings.HasPrefix(l, "─")
		switch {
		case sep && strings.Contains(l, "Sessions"):
			in = true
		case sep && in:
			return out
		case in && strings.TrimSpace(l) != "": // пустые — воздух вокруг списка
			out = append(out, strings.Join(strings.Fields(l), " "))
		}
	}
	return out
}

func TestAgentWindowListsSessions(t *testing.T) {
	h := agentHarness(t, newFakeAgents())
	h.wantStatus("m comment · a agent · ? help")
	h.keys("a")
	h.wantView("Claude Code", "Карточка Записи", "❯ /implement ep.1", "─ Command", "─ Sessions")
	// Только сессии этого проекта, куда можно вписать (и фоновые); аккаунт —
	// колонкой, раз сессии разных аккаунтов; состояние — значком.
	want := []string{
		"+ New session ← main →",
		"▸ ● proj-free main Herdr",
		"● rh-free office Herdr",
		"● ghost office Desktop", // Claude Desktop: вписать нельзя, Enter копирует
		"◐ proj-busy main tmux",
		"○ proj-bg main background",
	}
	if got := h.agentList(); !slices.Equal(got, want) {
		t.Fatalf("list:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	h.wantNoView("other-free")
	// Подсказка: состояние словом и что сделает Enter.
	h.wantView("free · Enter types · o opens it here, Ctrl+\\ back")
}

func TestAgentKeysStayInWindow(t *testing.T) {
	h := agentHarness(t, newFakeAgents())
	h.keys("a", "k", "k", "k")
	h.wantSelected("ep.1") // дерево не двигалось
	h.wantView("new background session in /p/proj")
	h.keys("esc")
	h.wantNoView("Claude Code")
	h.keys("j")
	h.wantSelected("bl") // закрытая ep.2 скрыта
}

func TestAgentSendToSession(t *testing.T) {
	f := newFakeAgents()
	h := agentHarness(t, f)
	h.keys("a", "enter")
	if !slices.Equal(f.sent, []string{"proj-free: /implement ep.1"}) {
		t.Fatalf("sent = %v", f.sent)
	}
	h.wantNoView("Claude Code")
	h.wantStatus("✓ /implement ep.1 → proj-free (Herdr)")
	if len(h.copied) != 0 {
		t.Fatalf("copied = %v", h.copied)
	}
}

func TestAgentFallbackCopies(t *testing.T) {
	f := newFakeAgents()
	f.sendErr = &agent.Fallback{Reason: agent.ReasonDraft}
	h := agentHarness(t, f)
	h.keys("a", "enter")
	if !slices.Equal(h.copied, []string{"/implement ep.1"}) {
		t.Fatalf("copied = %v", h.copied)
	}
	h.wantCopyBox("/implement ep.1 copied · paste into proj-free (main) · its input has text")
}

// Терминал выдал ошибку — команда скопирована, но это не удача: красным в строке
// статуса, без зелёного окошка.
func TestAgentFallbackFailedIsWarning(t *testing.T) {
	f := newFakeAgents()
	f.sendErr = &agent.Fallback{Reason: agent.ReasonFailed, Err: errors.New("herdr: no pane")}
	h := agentHarness(t, f)
	h.keys("a", "enter")
	if !slices.Equal(h.copied, []string{"/implement ep.1"}) {
		t.Fatalf("copied = %v", h.copied)
	}
	h.wantStatus("⚠ /implement ep.1 copied", "herdr: no pane")
	if text, _ := h.copyBoxText(); text != "" {
		t.Fatalf("copy box on a failure: %q", text)
	}
}

func TestAgentNotConfirmedDoesNotCopy(t *testing.T) {
	f := newFakeAgents()
	f.sendErr = agent.ErrNotConfirmed
	h := agentHarness(t, f)
	h.keys("a", "enter")
	if len(h.copied) != 0 {
		t.Fatalf("copied = %v: a timed-out send must not be duplicated", h.copied)
	}
	h.wantStatus("Herdr did not confirm sending to proj-free")
}

func TestAgentLaunchNewSession(t *testing.T) {
	f := newFakeAgents()
	h := agentHarness(t, f)
	// «Новая сессия», аккаунт стрелкой — office.
	h.keys("a", "g", "right")
	h.wantView("← office →")
	h.keys("enter")
	if !slices.Equal(f.launches, []string{"/h/.claude-office|/p/proj|ep.1|/implement ep.1"}) {
		t.Fatalf("launches = %v", f.launches)
	}
	h.wantStatus("✓ new session ep.1 (office) · o open")
	if !slices.Equal(f.rules, []string{agent.ProgressRule("ep.1")}) {
		t.Fatalf("session rule = %q", f.rules)
	}
	if f.cfg.LastAccount != "/h/.claude-office" {
		t.Fatalf("last account not saved: %+v", f.cfg)
	}
	// o, пока виден тост, открывает эту сессию.
	h.keys("o")
	if !slices.Equal(f.opened, []string{"/h/.claude-office|claude attach d85d"}) {
		t.Fatalf("attached = %v", f.opened)
	}
}

// Правило прогресса — только у задачи без своих тикетов: эпику (/implement-spec) его не
// дают, прогресс эпика — его тикеты. Выключено в настройках — не дают никому.
func TestAgentLaunchProgressRule(t *testing.T) {
	f := newFakeAgents()
	h := agentHarness(t, f)
	h.keys("k", "a", "g", "j", "enter") // эпик ep: над «New session» — очередь тикетов
	if len(f.rules) != 1 || f.rules[0] != "" || !strings.HasSuffix(f.launches[0], "|/implement-spec ep") {
		t.Fatalf("epic: launches %q rules %q", f.launches, f.rules)
	}
	f.cfg.NoProgress, f.cfg.LastAccount = true, "/h/.claude-office"
	h.keys("j", "A") // ep.1, сразу новая сессия
	if len(f.rules) != 2 || f.rules[1] != "" || !strings.HasSuffix(f.launches[1], "|/implement ep.1") {
		t.Fatalf("progress off: launches %q rules %q", f.launches, f.rules)
	}
}

func TestAgentLaunchError(t *testing.T) {
	f := newFakeAgents()
	f.launchErr = errors.New("Workspace not trusted. Run `claude` in /p/proj once and accept the trust prompt, then retry.")
	h := agentHarness(t, f)
	h.keys("a", "g", "enter")
	h.wantStatus("session not started: Workspace not trusted")
	if f.cfg.LastAccount != "" {
		t.Fatal("failed launch must not remember the account")
	}
}

func TestAgentQuickLaunch(t *testing.T) {
	f := newFakeAgents()
	h := agentHarness(t, f)
	// Аккаунт ещё не выбирался — A открывает окно.
	h.keys("A")
	h.wantView("Claude Code")
	if len(f.launches) != 0 {
		t.Fatal("A without a remembered account must not launch")
	}
	h.keys("esc")
	f.cfg.LastAccount = "/h/.claude-office"
	lists := f.lists
	h.keys("A")
	if !slices.Equal(f.launches, []string{"/h/.claude-office|/p/proj|ep.1|/implement ep.1"}) {
		t.Fatalf("launches = %v", f.launches)
	}
	// Список окна не собирается; один запрос — для строки Session в карточке.
	if f.lists > lists+1 {
		t.Fatalf("A with a remembered account must not list sessions for the window: %d lists", f.lists-lists)
	}
	h.wantStatus("✓ new session ep.1 (office)")
	h.wantCard("Session ep.1 · office")
}

func TestAgentEditTemplate(t *testing.T) {
	f := newFakeAgents()
	h := agentHarness(t, f)
	h.keys("a", "e")
	h.wantView("❯ /implement {id}", "{id} {short} {title}")
	h.keys("ctrl+u")
	h.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/go {id} now"), Paste: true})
	h.keys("enter")
	h.wantView("❯ /go ep.1 now")
	if len(f.saved) != 0 {
		t.Fatal("Enter must not save the template")
	}
	h.keys("e", "ctrl+s")
	if len(f.saved) != 1 || f.saved[0].Command != "/go {id} now" {
		t.Fatalf("saved = %+v", f.saved)
	}
	h.wantView("template saved")
	h.keys("enter")
	if !slices.Equal(f.sent, []string{"proj-free: /go ep.1 now"}) {
		t.Fatalf("sent = %v", f.sent)
	}
}

func TestAgentBackgroundEnterCopiesAndOpens(t *testing.T) {
	f := newFakeAgents()
	h := agentHarness(t, f)
	h.keys("a", "j", "j", "j", "j")
	h.wantView("background · Enter copies and opens it (paste the command)")
	h.keys("enter")
	if !slices.Equal(h.copied, []string{"/implement ep.1"}) || !slices.Equal(f.opened, []string{"/h/.claude|claude attach bg-proj-bg"}) {
		t.Fatalf("copied = %v, attached = %v", h.copied, f.opened)
	}
	// После выхода из сессии — напоминание, что команда в буфере.
	h.wantCopyBox("the command is in the clipboard")
}

func TestAgentOpenSessions(t *testing.T) {
	// Сессия Herdr открывается здесь же (hc attach); tmux — нет: она в чужом окне.
	f := newFakeAgents()
	h := agentHarness(t, f)
	h.keys("a", "o")
	if !slices.Equal(f.opened, []string{"/h/.claude|hc attach x"}) {
		t.Fatalf("attached = %v", f.opened)
	}
	h.wantNoView("Claude Code")
	h.keys("a", "j", "j", "j")
	h.wantView("▸ ◐ proj-busy")
	h.keys("o")
	h.wantView("o opens only background and Herdr sessions")
	if len(f.opened) != 1 {
		t.Fatalf("tmux session must not be opened: %v", f.opened)
	}
}

func TestAgentAccountError(t *testing.T) {
	f := newFakeAgents()
	f.listing.Errors = []agent.AccountError{{Account: accOffice, Err: errors.New("not logged in\nmore")}}
	h := agentHarness(t, f)
	h.keys("a")
	h.wantView("⚠ office: not logged in")
	// Ошибка — сразу под «Новая сессия», а не в конце длинного списка.
	if got := h.agentList()[1]; got != "⚠ office: not logged in" {
		t.Fatalf("row 2 = %q", got)
	}
}

func TestAgentTypedWithoutEnter(t *testing.T) {
	f := newFakeAgents()
	f.sendErr = agent.ErrNoEnter
	h := agentHarness(t, f)
	h.keys("a", "enter")
	if len(h.copied) != 0 {
		t.Fatalf("copied = %v: the text is already typed", h.copied)
	}
	h.wantStatus("/implement ep.1 typed into proj-free — press Enter there")
}

func TestAgentNeedsTaskAndClaude(t *testing.T) {
	h := agentHarness(t, newFakeAgents())
	h.keys("k") // эпик ep — тоже задача; заголовков групп нет в плоском режиме
	h.keys("a")
	h.wantView("Claude Code", "Команды и таблица", "❯ /implement-spec ep")
	h.keys("esc")

	h2 := newFlatHarness(t, fixtureMain)
	h2.wantNoStatus("a agent")
	h2.keys("a")
	h2.wantStatus("claude is not in PATH")
	h2.wantNoView("Claude Code")
}

func TestAgentNarrowFits(t *testing.T) {
	h := agentHarness(t, newFakeAgents())
	h.keys("a")
	for _, w := range []int{120, 80, 50, 34} {
		h.send(tea.WindowSizeMsg{Width: w, Height: 24})
		for i, l := range h.viewLines() {
			if got := ansi.StringWidth(l); got > w {
				t.Fatalf("width %d: line %d is %d wide: %q", w, i, got, ansi.Strip(l))
			}
		}
		h.wantView("Claude Code", "proj-free")
	}
	// Узко колонки сокращаются: доставка — буквой, а не переносится.
	h.send(tea.WindowSizeMsg{Width: 40, Height: 24})
	h.wantView("proj-free", "office")
	h.wantNoView("Herdr")
}

func TestAgentUnsafeTemplateIsRefused(t *testing.T) {
	// Шаблон, начинающийся с «-», не уходит ни в сессию, ни в буфер.
	f := newFakeAgents()
	f.sendErr = agent.ErrUnsafeText
	h := agentHarness(t, f)
	h.keys("a", "enter")
	if len(h.copied) != 0 {
		t.Fatalf("copied = %v", h.copied)
	}
	h.wantStatus("the command must not start with")
}

func TestAgentUnsafeTemplateOnBackgroundRow(t *testing.T) {
	// Человек вводит шаблон с ведущим «-»: на фоновой строке команда не копируется
	// и сессия не открывается.
	f := newFakeAgents()
	h := agentHarness(t, f)
	h.keys("a", "e", "ctrl+u")
	h.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("-x {id}"), Paste: true})
	h.keys("enter", "j", "j", "j", "j")
	h.wantView("○ proj-bg")
	h.keys("enter")
	if len(h.copied) != 0 || len(f.opened) != 0 {
		t.Fatalf("copied = %v, attached = %v", h.copied, f.opened)
	}
	h.wantView("the command must not start with")
}

func TestAgentLaunchWithoutIDHasNoOpenHint(t *testing.T) {
	f := newFakeAgents()
	f.launched = agent.Launched{Name: "ep.1"} // id не удалось узнать
	h := agentHarness(t, f)
	h.keys("a", "g", "enter")
	h.wantStatus("✓ new session ep.1 (main)")
	h.wantNoStatus("o open")
	h.keys("o")
	if len(f.opened) != 0 {
		t.Fatalf("attached = %v", f.opened)
	}
}

func TestAgentQuickLaunchWithBrokenConfigOpensWindow(t *testing.T) {
	f := newFakeAgents()
	f.cfg.LastAccount = "/h/.claude-office"
	f.cfgErr = errors.New("/h/.config/bdv/config.json: invalid character 'b'")
	h := agentHarness(t, f)
	h.keys("A")
	if len(f.launches) != 0 {
		t.Fatalf("launched with unreadable settings: %v", f.launches)
	}
	h.wantView("Claude Code", "bdv settings: /h/.config/bdv/config.json: invalid character")
}

func TestAgentSettingsTemplate(t *testing.T) {
	f := newFakeAgents()
	h := agentHarness(t, f)
	h.keys("a", "s")
	h.wantView("Agent settings", "saved at once to /h/.config/bdv/config.json", "Commands", "default", "/implement {id}", "Accounts")
	h.keys("enter", "ctrl+u")
	h.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/go {short}"), Paste: true})
	h.keys("enter")
	if len(f.saved) != 1 || f.saved[0].Command != "/go {short}" {
		t.Fatalf("saved = %+v", f.saved)
	}
	h.wantView("saved")
	// Назад к сессиям: команда уже по новому шаблону.
	h.keys("esc")
	h.wantView("❯ /go ep.1")
}

// Пункт «progress» под шаблонами: Enter и Space переключают правило прогресса новых
// сессий; значение сохраняется сразу.
func TestAgentSettingsProgress(t *testing.T) {
	f := newFakeAgents()
	h := agentHarness(t, f)
	h.keys("a", "s", "j", "j")
	h.wantView("▸ progress", "on", "task sessions plan 3-6 steps, bdv shows %")
	h.keys("enter")
	if len(f.saved) != 1 || !f.saved[0].NoProgress {
		t.Fatalf("saved = %+v", f.saved)
	}
	h.wantView("▸ progress", "off", "saved")
	h.keys(" ")
	if len(f.saved) != 2 || f.saved[1].NoProgress {
		t.Fatalf("saved = %+v", f.saved)
	}
	h.wantView("▸ progress", "on")
}

func TestAgentSettingsRenameAndHide(t *testing.T) {
	f := newFakeAgents()
	h := agentHarness(t, f)
	lists := f.lists
	h.keys("a", "s", "j", "j", "j", "j")
	h.wantView("office", "shown", "/h/.claude-office")
	h.keys("enter")
	h.wantView("new name · empty — the folder name")
	h.keys("ctrl+u")
	h.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("offc"), Paste: true})
	h.keys("enter")
	h.keys(" ")
	if !slices.Equal(f.accountSets, []string{"/h/.claude-office|offc|false", "/h/.claude-office|offc|true"}) {
		t.Fatalf("renamed = %v", f.accountSets)
	}
	h.wantView("offc", "hidden")
	// Назад: список собран заново, скрытого аккаунта в нём нет.
	h.keys("esc")
	if f.lists <= lists+1 {
		t.Fatal("closing settings must rebuild the session list")
	}
	h.wantView("Claude Code")
	for _, l := range h.agentList() {
		if strings.HasPrefix(l, "+ New session offc") || strings.HasPrefix(l, "+ New session office") {
			t.Fatalf("hidden account still offered: %q", l)
		}
	}
}

func TestAgentSettingsKeepsOneAccount(t *testing.T) {
	f := newFakeAgents()
	f.accs = []agent.Account{accMain}
	h := agentHarness(t, f)
	h.keys("a", "s", "j", "j", "j", " ")
	if len(f.accountSets) != 0 {
		t.Fatalf("the last account was hidden: %v", f.accountSets)
	}
	h.wantView("the last shown account can't be hidden")
}

func TestAgentMouse(t *testing.T) {
	f := newFakeAgents()
	h := agentHarness(t, f)
	h.keys("a")
	// Клик выбирает строку, второй клик по ней — отправка.
	h.clickOn("rh-free")
	h.wantView("▸ ● rh-free")
	if len(f.sent) != 0 {
		t.Fatal("first click must only select")
	}
	h.clickOn("rh-free")
	if !slices.Equal(f.sent, []string{"rh-free: /implement ep.1"}) {
		t.Fatalf("sent = %v", f.sent)
	}
	// Колесо двигает выбор, а не дерево под окном.
	h.keys("a")
	h.send(tea.MouseMsg{X: 60, Y: 20, Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown})
	h.wantView("▸ ● rh-free")
	h.wantSelected("ep.1")
}

func TestAgentBrokenConfigWarnsAtStart(t *testing.T) {
	// Битый config.json виден сразу в статусной строке, не только в окне агента.
	f := newFakeAgents()
	f.cfgErr = errors.New("/h/.config/bdv/config.json: invalid character 'b'")
	h := newFlatHarness(t, fixtureMain, func(o *Options) { o.Agents = f })
	h.wantStatus("⚠ bdv settings: /h/.config/bdv/config.json: invalid character")
}

func TestAgentFirstClickNeverSends(t *testing.T) {
	// Курсор уже стоит на лучшей строке: первый клик по ней только выбирает, иначе
	// команда ушла бы туда, куда человек ещё не смотрел.
	f := newFakeAgents()
	h := agentHarness(t, f)
	h.keys("a")
	h.wantView("▸ ● proj-free")
	h.clickOn("proj-free")
	if len(f.sent) != 0 {
		t.Fatalf("first click sent: %v", f.sent)
	}
	h.clickOn("proj-free")
	if !slices.Equal(f.sent, []string{"proj-free: /implement ep.1"}) {
		t.Fatalf("sent = %v", f.sent)
	}
	// Клавиши сбрасывают «первый клик»: после j клик по строке снова только выбирает.
	h.keys("a")
	h.clickOn("rh-free")
	h.keys("k")
	h.clickOn("rh-free")
	if len(f.sent) != 1 {
		t.Fatalf("click after a key move sent: %v", f.sent)
	}
}

func TestAgentSettingsCloseDropsOldRows(t *testing.T) {
	// Пока список собирается заново, строк скрытого аккаунта нет: по ним уже не отправить.
	f := newFakeAgents()
	h := agentHarness(t, f)
	h.keys("a", "s", "j", "j", "j", "j", " ")
	h.holdAg = true
	h.keys("esc")
	h.wantView("looking for sessions…")
	h.wantNoView("ghost")
	h.holdAg = false
	h.release()
}

func TestAgentSettingsScroll(t *testing.T) {
	f := newFakeAgents()
	for i := range 20 {
		f.accs = append(f.accs, agent.Account{Name: "acc" + strconv.Itoa(i), Dir: "/h/.claude-" + strconv.Itoa(i)})
	}
	h := agentHarness(t, f)
	h.send(tea.WindowSizeMsg{Width: 100, Height: 20})
	h.keys("a", "s", "G")
	h.wantView("acc19")
	h.wantFits(100, 20, "настройки агента")
	h.keys("g")
	h.wantView("default")
}

func TestAgentKeysLineHasRefresh(t *testing.T) {
	h := agentHarness(t, newFakeAgents())
	h.keys("a")
	h.wantView("s settings", "r refresh")
}

func TestAgentSettingsRefusesUnsafeTemplate(t *testing.T) {
	f := newFakeAgents()
	h := agentHarness(t, f)
	h.keys("a", "s", "enter", "ctrl+u")
	h.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("-x {id}"), Paste: true})
	h.keys("enter")
	if len(f.saved) != 0 {
		t.Fatalf("unsafe template saved: %+v", f.saved)
	}
	h.wantView("the command must not start with")
	// И правка на одну отправку с Ctrl+S — тоже.
	h.keys("esc", "e", "ctrl+u")
	h.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("-x"), Paste: true})
	h.keys("ctrl+s")
	if len(f.saved) != 0 {
		t.Fatalf("unsafe template saved by Ctrl+S: %+v", f.saved)
	}
}

func TestAgentSettingsRefusesDuplicateName(t *testing.T) {
	f := newFakeAgents()
	h := agentHarness(t, f)
	h.keys("a", "s", "j", "j", "j", "j", "enter", "ctrl+u")
	h.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("main"), Paste: true})
	h.keys("enter")
	if len(f.accountSets) != 0 {
		t.Fatalf("duplicate name saved: %v", f.accountSets)
	}
	h.wantView("main is already taken")
}

func TestAgentNarrowKeepsAccountsDistinct(t *testing.T) {
	// office и offer в три буквы — оба «rah»: тогда аккаунт не сокращается.
	f := newFakeAgents()
	f.accs = append(f.accs, agent.Account{Name: "offer", Dir: "/h/.claude-offer"})
	f.listing.Sessions = append(f.listing.Sessions, sess("r2", "/p/proj", f.accs[2], agent.Herdr, false))
	h := agentHarness(t, f)
	h.keys("a")
	// Узко аккаунт пришлось бы сократить до «rah» у обоих — колонка уходит целиком.
	h.send(tea.WindowSizeMsg{Width: 26, Height: 24})
	h.wantView("proj-free")
	h.wantNoView("rah ")
}

func TestAgentBrokenConfigWarningStays(t *testing.T) {
	f := newFakeAgents()
	f.cfgErr = errors.New("config.json: invalid character 'b'")
	h := newFlatHarness(t, fixtureMain, func(o *Options) { o.Agents = f })
	h.keys("j", "j")
	h.wantStatus("⚠ bdv settings: config.json: invalid character")
}

func TestAgentResetNameKeepsUnique(t *testing.T) {
	// Пустое имя возвращает имя папки («office»): если оно уже у другого, сброс отклоняется.
	f := newFakeAgents()
	f.accs = append(f.accs, agent.Account{Name: "office", Dir: "/h/.claude-other"})
	f.accs[1].Name = "rh"
	h := agentHarness(t, f)
	h.keys("a", "s", "j", "j", "j", "j", "enter", "ctrl+u", "enter")
	if len(f.accountSets) != 0 {
		t.Fatalf("reset to a taken folder name saved: %v", f.accountSets)
	}
	h.wantView("office is already taken")
	// Поле не закрылось: можно исправить, не набирая заново.
	h.wantView("Enter save")
}

func TestAgentRenameMainStartsWithItsName(t *testing.T) {
	h := agentHarness(t, newFakeAgents())
	h.keys("a", "s", "j", "j", "j", "enter")
	h.wantView("▸ main", "new name")
}

func TestAgentConfigWarningClearsAfterFix(t *testing.T) {
	f := newFakeAgents()
	f.cfgErr = errors.New("config.json: invalid character 'b'")
	h := newFlatHarness(t, fixtureMain, func(o *Options) { o.Agents = f })
	h.wantStatus("bdv settings:")
	f.fixOnReload = true
	h.keys("j", "a")
	h.keys("esc")
	h.wantNoStatus("bdv settings:")
}

func TestAgentKeysFit80(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.EN, i18n.RU} {
		h := agentHarness(t, newFakeAgents(), func(o *Options) { o.Lang = lang })
		h.send(tea.WindowSizeMsg{Width: 80, Height: 24})
		h.keys("a")
		h.wantView("Esc")
	}
}

func TestAgentSettingsClickWhenScrolled(t *testing.T) {
	f := newFakeAgents()
	for i := range 20 {
		f.accs = append(f.accs, agent.Account{Name: "acc" + strconv.Itoa(i), Dir: "/h/.claude-" + strconv.Itoa(i)})
	}
	h := agentHarness(t, f)
	h.send(tea.WindowSizeMsg{Width: 100, Height: 20})
	h.keys("a", "s", "G")
	h.clickOn("acc15")
	h.clickOn("acc15")
	h.wantView("▸ acc15", "new name")
}
