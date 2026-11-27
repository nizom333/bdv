package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// Command — внешняя команда: имя, аргументы, полное окружение и папка ("" — текущая).
type Command struct {
	Name string
	Args []string
	Env  []string
	Dir  string
}

// Runner запускает команду и возвращает stdout; ошибка несёт первую строку stderr.
type Runner func(ctx context.Context, c Command) ([]byte, error)

// Service — работа с сессиями Claude Code. Нулевые поля получают настоящие реализации.
type Service struct {
	Run Runner
	// Environ — окружение процесса pid (адрес его терминала).
	Environ func(ctx context.Context, pid int) (map[string]string, error)
	BaseEnv []string            // окружение для команд; nil — os.Environ()
	Sleep   func(time.Duration) // пауза между вставкой и Enter; nil — time.Sleep
	// LookPath — есть ли программа (tmux, hc) в PATH; nil — exec.LookPath. Без неё
	// терминал этой программы не годится для доставки: строка сразу «буфер».
	LookPath func(string) (string, error)
	// HerdrWait — сколько ждать hc send (он ждёт черновик человека); 0 — 10 с.
	HerdrWait time.Duration
	// Signal — завершить процесс сессии в терминале (SIGTERM); nil — terminate.
	Signal func(pid int) error
	// DesktopDir — папка данных Claude Desktop (DesktopDir): по ней находятся родители
	// дочерних сессий Desktop; "" — список плоский.
	DesktopDir string
	desk       desktopCache
}

func (s *Service) run(ctx context.Context, c Command) ([]byte, error) {
	if s.Run != nil {
		return s.Run(ctx, c)
	}
	return execRun(ctx, c)
}

func (s *Service) baseEnv() []string {
	if s.BaseEnv != nil {
		return s.BaseEnv
	}
	return os.Environ()
}

func (s *Service) sleep(d time.Duration) {
	if s.Sleep != nil {
		s.Sleep(d)
		return
	}
	time.Sleep(d)
}

func (s *Service) environ(ctx context.Context, pid int) (map[string]string, error) {
	if s.Environ != nil {
		return s.Environ(ctx, pid)
	}
	return processEnv(ctx, s, pid)
}

// execRun — настоящий запуск: stdin пустой, stderr — в текст ошибки.
func execRun(ctx context.Context, c Command) ([]byte, error) {
	cmd := exec.CommandContext(ctx, c.Name, c.Args...)
	cmd.Env, cmd.Dir = c.Env, c.Dir
	// Убитая по контексту команда (claude, hc, tmux) может оставить потомка с нашим
	// stdout: без WaitDelay Run ждал бы его, и таймаут не срабатывал бы.
	cmd.WaitDelay = 500 * time.Millisecond
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	if ctx.Err() != nil {
		return out.Bytes(), ctx.Err()
	}
	if err != nil {
		if msg := firstLine(errb.String()); msg != "" {
			return out.Bytes(), errors.New(msg)
		}
		if msg := firstLine(out.String()); msg != "" {
			return out.Bytes(), errors.New(msg)
		}
		return out.Bytes(), err
	}
	return out.Bytes(), nil
}

// firstLine — первая непустая строка без пробелов по краям.
func firstLine(s string) string {
	for l := range strings.SplitSeq(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			return l
		}
	}
	return ""
}

// RouteKind — как текст попадает в сессию.
type RouteKind int

const (
	// Clipboard — терминалом сессии управлять нельзя: команда копируется в буфер.
	Clipboard RouteKind = iota
	Herdr
	Tmux
	ITerm
	// Background — фоновая сессия (claude --bg): открыть через claude attach.
	Background
)

// routeKinds — программа терминала и подпись для экрана по виду доставки. Одна
// таблица на всё: проверку PATH, колонку «доставка», тосты.
var routeKinds = map[RouteKind]struct{ prog, label string }{
	Herdr: {"hc", "Herdr"},
	Tmux:  {"tmux", "tmux"},
	ITerm: {"osascript", "iTerm2"},
}

// Program — программа, через которую вписывается текст; "" — вписать нельзя.
func (k RouteKind) Program() string { return routeKinds[k].prog }

// Label — имя терминала для экрана; "" — вписать нельзя.
func (k RouteKind) Label() string { return routeKinds[k].label }

// Typeable — в сессию можно вписать текст.
func (k RouteKind) Typeable() bool { return k.Program() != "" }

// Route — способ доставки и адрес: терминал Herdr, панель tmux, сессия iTerm2, id фоновой.
type Route struct {
	Kind   RouteKind
	Target string
	// Socket — сокет tmux или Herdr, из окружения процесса сессии.
	Socket string
	// App — где работает сессия, в которую не вписать: «Desktop» (Claude Desktop и его
	// дочерние сессии), «Ghostty», «Terminal»…; "" — неизвестно.
	App string
}

func (r Route) String() string {
	switch r.Kind {
	case Herdr:
		return "herdr:" + r.Target
	case Tmux:
		return "tmux:" + r.Target
	case ITerm:
		return "iterm:" + r.Target
	case Background:
		return "background:" + r.Target
	}
	return "clipboard"
}

// Session — сессия Claude Code из claude agents --json.
type Session struct {
	Account   Account
	ID        string // короткий id фоновой сессии (для attach); у интерактивной ""
	SessionID string
	Name      string
	Cwd       string
	PID       int
	Busy      bool // занята: status busy или state working
	// Blocked — фоновая сессия ждёт человека (state blocked): разрешение, вопрос.
	Blocked bool
	Route   Route
	// Parent — SessionID сессии, из которой Claude Desktop запустил эту; "" — нет.
	Parent string
	// StartedAt — когда сессия запущена (startedAt claude agents); нулевое — неизвестно.
	StartedAt time.Time
}

// Rank — порядок в списке: свободные, в которые можно вписать; свободные через
// буфер; занятые; фоновые. Ранг 0 — лучшая цель для отправки.
func (s Session) Rank() int {
	switch {
	case s.Route.Kind == Background:
		return 3
	case s.Busy:
		return 2
	case !s.Route.Kind.Typeable():
		return 1
	}
	return 0
}

// BackgroundSession — фоновая сессия аккаунта acc с id (из claude --bg).
func BackgroundSession(acc Account, id, name string) Session {
	return Session{Account: acc, ID: id, Name: name, Route: Route{Kind: Background, Target: id}}
}

// AccountError — список одного аккаунта не получен.
type AccountError struct {
	Account Account
	Err     error
}

// Listing — сессии всех аккаунтов по порядку аккаунтов и ошибки отдельных аккаунтов.
type Listing struct {
	Sessions []Session
	Errors   []AccountError
}

// agentJSON — элемент claude agents --json.
type agentJSON struct {
	ID        string `json:"id"`
	PID       int    `json:"pid"`
	Cwd       string `json:"cwd"`
	Kind      string `json:"kind"`
	SessionID string `json:"sessionId"`
	Name      string `json:"name"`
	Status    string `json:"status"`
	State     string `json:"state"`
	StartedAt int64  `json:"startedAt"`
}

// List собирает сессии аккаунтов параллельно; у каждой интерактивной определяет
// способ доставки по окружению её процесса.
func (s *Service) List(ctx context.Context, accs []Account) Listing {
	per := make([][]Session, len(accs))
	errs := make([]error, len(accs))
	var wg sync.WaitGroup
	for i, a := range accs {
		wg.Go(func() { per[i], errs[i] = s.listAccount(ctx, a) })
	}
	wg.Wait()
	var l Listing
	for i, a := range accs {
		if errs[i] != nil {
			l.Errors = append(l.Errors, AccountError{Account: a, Err: errs[i]})
			continue
		}
		l.Sessions = append(l.Sessions, per[i]...)
	}
	if links := s.desk.links(s.DesktopDir); len(links) > 0 {
		for i := range l.Sessions {
			l.Sessions[i].Parent = links[l.Sessions[i].SessionID]
		}
	}
	return l
}

func (s *Service) listAccount(ctx context.Context, a Account) ([]Session, error) {
	out, err := s.run(ctx, Command{Name: "claude", Args: []string{"agents", "--json"}, Env: a.Env(s.baseEnv())})
	if err != nil {
		return nil, err
	}
	var items []agentJSON
	if err := json.Unmarshal(out, &items); err != nil {
		return nil, fmt.Errorf("claude agents --json: %w", err)
	}
	ss := make([]Session, len(items))
	var wg sync.WaitGroup
	for i, it := range items {
		ss[i] = Session{
			Account: a, SessionID: it.SessionID, Name: it.Name, Cwd: it.Cwd, PID: it.PID,
			Busy: it.Status == "busy" || it.State == "working", Blocked: it.State == "blocked",
		}
		if it.StartedAt > 0 {
			ss[i].StartedAt = time.UnixMilli(it.StartedAt)
		}
		if it.Kind == "background" {
			ss[i].ID = it.ID
			ss[i].Route = Route{Kind: Background, Target: it.ID}
			continue
		}
		if it.PID <= 0 {
			continue
		}
		wg.Go(func() {
			env, err := s.environ(ctx, it.PID)
			if err == nil {
				ss[i].Route = s.usable(routeOf(env))
			}
		})
	}
	wg.Wait()
	return ss, nil
}

// usable — r, если программа его терминала установлена; иначе буфер.
func (s *Service) usable(r Route) Route {
	look := s.LookPath
	if look == nil {
		look = exec.LookPath
	}
	if prog := r.Kind.Program(); prog != "" {
		if _, err := look(prog); err != nil {
			return Route{App: r.App}
		}
	}
	return r
}

// routeOf — способ доставки по окружению процесса: от самого внутреннего терминала
// (tmux внутри Herdr — это tmux) к внешнему.
func routeOf(env map[string]string) Route {
	r := routeOfTerminal(env)
	r.App = appOf(env)
	return r
}

// terminalApps — TERM_PROGRAM → имя приложения на экране.
var terminalApps = map[string]string{
	"ghostty": "Ghostty", "Apple_Terminal": "Terminal", "vscode": "VS Code",
	"WarpTerminal": "Warp", "iTerm.app": "iTerm2", "WezTerm": "WezTerm",
}

// appOf — где работает сессия: Claude Desktop или приложение терминала.
func appOf(env map[string]string) string {
	if env["CLAUDE_CODE_ENTRYPOINT"] == "claude-desktop" {
		return "Desktop"
	}
	if p := env["TERM_PROGRAM"]; p != "" {
		if a, ok := terminalApps[p]; ok {
			return a
		}
		return p
	}
	return ""
}

// routeOfTerminal — способ доставки по окружению процесса.
func routeOfTerminal(env map[string]string) Route {
	if pane := env["TMUX_PANE"]; pane != "" && env["TMUX"] != "" {
		sock, _, _ := strings.Cut(env["TMUX"], ",")
		return Route{Kind: Tmux, Target: pane, Socket: sock}
	}
	if t := env["HC_TERMINAL_ID"]; t != "" {
		return Route{Kind: Herdr, Target: t, Socket: env["HC_TERMINAL_SOCKET"]}
	}
	if id := env["ITERM_SESSION_ID"]; id != "" {
		if _, uuid, ok := strings.Cut(id, ":"); ok && uuid != "" {
			return Route{Kind: ITerm, Target: uuid}
		}
	}
	return Route{}
}
