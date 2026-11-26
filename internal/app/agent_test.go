package app

import (
	"context"
	"errors"
	"os/exec"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/nizom333/bdv/internal/agent"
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

	lists    int
	sent     []string // «сессия: текст»
	launches []string // «аккаунт|папка|имя|текст»
	attached []string // «аккаунт|id»
	saved    []agent.Config
}

var (
	accMain   = agent.Account{Main: true, Dir: "/h/.claude"}
	accOffice = agent.Account{Name: "office", Dir: "/h/.claude-office"}
)

func (f *fakeAgents) Config() agent.Config      { return f.cfg }
func (f *fakeAgents) ConfigErr() error          { return f.cfgErr }
func (f *fakeAgents) Accounts() []agent.Account { return f.accs }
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
	return f.listing
}
func (f *fakeAgents) Send(_ context.Context, s agent.Session, text string) error {
	f.sent = append(f.sent, s.Name+": "+text)
	return f.sendErr
}
func (f *fakeAgents) Launch(_ context.Context, acc agent.Account, dir, name, text string) (agent.Launched, error) {
	f.launches = append(f.launches, acc.Dir+"|"+dir+"|"+name+"|"+text)
	return f.launched, f.launchErr
}
func (f *fakeAgents) AttachCmd(acc agent.Account, id string) *exec.Cmd {
	f.attached = append(f.attached, acc.Dir+"|"+id)
	// Безвредная команда: harness всё равно не запускает ExecProcess.
	return exec.Command("true")
}

func sess(name, cwd string, acc agent.Account, k agent.RouteKind, busy bool) agent.Session {
	s := agent.Session{Name: name, Cwd: cwd, Account: acc, SessionID: name, PID: 1, Busy: busy, Route: agent.Route{Kind: k, Target: "x"}}
	if k == agent.Background {
		s.ID, s.PID = "bg-"+name, 0
	}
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
			sess("ghost", "/p/proj", accOffice, agent.Clipboard, false),
		}},
		launched: agent.Launched{ID: "d85d", Name: "ep.1"},
	}
}

// agentHarness — bdv с подменой сессий; выбрана задача ep.1.
func agentHarness(t *testing.T, f *fakeAgents, opts ...func(*Options)) *harness {
	t.Helper()
	h := newFlatHarness(t, fixtureMain, append([]func(*Options){func(o *Options) {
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

// agentBox — строки окна агента с экрана (между его уголками), без рамки.
func (h *harness) agentBox() []string {
	h.t.Helper()
	ls := h.viewLines()
	for y, l := range ls {
		pl := []rune(ansi.Strip(l))
		x0 := slices.Index(pl, '╭')
		if x0 < 0 || !strings.Contains(string(pl[x0:]), "Send ") {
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

// agentList — строки списка окна: после строки команды и пустой, до пустой.
func (h *harness) agentList() []string {
	var out []string
	for _, l := range h.agentBox()[2:] {
		if strings.TrimSpace(l) == "" {
			break
		}
		out = append(out, strings.Join(strings.Fields(l), " "))
	}
	return out
}

func TestAgentWindowListsSessions(t *testing.T) {
	h := agentHarness(t, newFakeAgents())
	h.wantStatus("m comment · a agent · ? help")
	h.keys("a")
	h.wantView("Send ep.1", "Command: /implement ep.1", "e edit")
	want := []string{
		"New session main",
		"New session office",
		"── This project (proj) ──",
		"▸ ● proj-free main free → Herdr",
		"● ghost office free → clipboard",
		"◐ proj-busy main busy → tmux",
		"○ proj-bg main background o open",
		"── Other sessions ──",
		"● other-free main free → Herdr",
	}
	got := h.agentList()
	for i := range got {
		// Хвост линии заголовка секции — сколько влезет «─».
		if strings.HasPrefix(got[i], "──") {
			got[i] = strings.TrimRight(got[i], "─") + "──"
		}
		got[i] = strings.TrimPrefix(got[i], "+ ")
	}
	if !slices.Equal(got, want) {
		t.Fatalf("list:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// Подсказка: что сделает Enter на свободной сессии.
	h.wantView("Enter types the command into the session · /p/proj/sub")
}

func TestAgentKeysStayInWindow(t *testing.T) {
	h := agentHarness(t, newFakeAgents())
	h.keys("a", "k", "k", "k")
	h.wantSelected("ep.1") // дерево не двигалось
	h.wantView("Enter starts claude --bg in /p/proj")
	h.keys("esc")
	h.wantNoView("Send ep.1")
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
	h.wantNoView("Send ep.1")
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
	h.wantStatus("⧉ /implement ep.1 copied · paste into proj-free (main) · its input has text")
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
	// Вторая строка — новая сессия office.
	h.keys("a", "g", "j", "enter")
	if !slices.Equal(f.launches, []string{"/h/.claude-office|/p/proj|ep.1|/implement ep.1"}) {
		t.Fatalf("launches = %v", f.launches)
	}
	h.wantStatus("✓ new session ep.1 (office) · o open")
	if f.cfg.LastAccount != "/h/.claude-office" {
		t.Fatalf("last account not saved: %+v", f.cfg)
	}
	// o, пока виден тост, открывает эту сессию.
	h.keys("o")
	if !slices.Equal(f.attached, []string{"/h/.claude-office|d85d"}) {
		t.Fatalf("attached = %v", f.attached)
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
	h.wantView("Send ep.1")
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
	if f.lists != lists {
		t.Fatal("A with a remembered account must not list sessions")
	}
	h.wantStatus("✓ new session ep.1 (office)")
}

func TestAgentEditTemplate(t *testing.T) {
	f := newFakeAgents()
	h := agentHarness(t, f)
	h.keys("a", "e")
	h.wantView("Template: /implement {id}", "{id} {short} {title}")
	h.keys("ctrl+u")
	h.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/go {id} now"), Paste: true})
	h.keys("enter")
	h.wantView("Command: /go ep.1 now")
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
	h.keys("a", "j", "j", "j")
	h.wantView("background: Enter copies the command and opens the session")
	h.keys("enter")
	if !slices.Equal(h.copied, []string{"/implement ep.1"}) || !slices.Equal(f.attached, []string{"/h/.claude|bg-proj-bg"}) {
		t.Fatalf("copied = %v, attached = %v", h.copied, f.attached)
	}
	// После выхода из сессии — напоминание, что команда в буфере.
	h.wantStatus("the command is in the clipboard")
}

func TestAgentOpenOnlyBackground(t *testing.T) {
	f := newFakeAgents()
	h := agentHarness(t, f)
	h.keys("a", "o")
	h.wantView("only background sessions open from here")
	if len(f.attached) != 0 {
		t.Fatal("interactive session must not be attached")
	}
}

func TestAgentAccountError(t *testing.T) {
	f := newFakeAgents()
	f.listing.Errors = []agent.AccountError{{Account: accOffice, Err: errors.New("not logged in\nmore")}}
	h := agentHarness(t, f)
	h.keys("a")
	h.wantView("⚠ office: not logged in")
	// Ошибка — сразу под строками «новая сессия», а не в конце длинного списка.
	if got := h.agentList()[2]; got != "⚠ office: not logged in" {
		t.Fatalf("row 3 = %q", got)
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
	h.wantView("Send ep")
	h.keys("esc")

	h2 := newFlatHarness(t, fixtureMain)
	h2.wantNoStatus("a agent")
	h2.keys("a")
	h2.wantStatus("claude is not in PATH")
	h2.wantNoView("Send ep")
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
		h.wantView("Send ep.1", "proj-free")
	}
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
	h.keys("enter", "j", "j", "j")
	h.wantView("○ proj-bg")
	h.keys("enter")
	if len(h.copied) != 0 || len(f.attached) != 0 {
		t.Fatalf("copied = %v, attached = %v", h.copied, f.attached)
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
	if len(f.attached) != 0 {
		t.Fatalf("attached = %v", f.attached)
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
	h.wantView("Send ep.1", "bdv settings: /h/.config/bdv/config.json: invalid character")
}
