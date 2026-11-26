package agent

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeRun — подмена запуска команд: ответы по строке «имя арг…» и аккаунту
// (значение CLAUDE_CONFIG_DIR, "" — основной). Записывает все вызовы.
type fakeRun struct {
	mu    sync.Mutex
	out   map[string]string
	fail  map[string]error
	calls []Command
	// block — команды, которые ждут отмены контекста (таймаут).
	block map[string]bool
}

func newFakeRun() *fakeRun {
	return &fakeRun{out: map[string]string{}, fail: map[string]error{}, block: map[string]bool{}}
}

func keyOf(c Command) string {
	k := strings.Join(append([]string{c.Name}, c.Args...), " ")
	if c.Name == "osascript" && len(c.Args) > 2 {
		// Текст скрипта в ключ не идёт: только режим и аргументы.
		return strings.Join(append([]string{c.Name}, c.Args[2:]...), " ")
	}
	if c.Name != "claude" {
		return k
	}
	for _, kv := range c.Env {
		if v, ok := strings.CutPrefix(kv, configEnv+"="); ok {
			return k + " @" + v
		}
	}
	return k
}

func (f *fakeRun) run(ctx context.Context, c Command) ([]byte, error) {
	f.mu.Lock()
	f.calls = append(f.calls, c)
	k := keyOf(c)
	out, err, block := f.out[k], f.fail[k], f.block[k]
	f.mu.Unlock()
	if block {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, err
	}
	return []byte(out), nil
}

func (f *fakeRun) called(prefix string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, c := range f.calls {
		if k := keyOf(c); strings.HasPrefix(k, prefix) {
			out = append(out, k)
		}
	}
	return out
}

var (
	mainAcc  = Account{Main: true, Dir: "/h/.claude"}
	office   = Account{Name: "office", Dir: "/h/.claude-office"}
	accounts = []Account{mainAcc, office}
)

const agentsMain = `[
 {"id":"d01d14e2","cwd":"/p/uzum/.claude/worktrees/task-320","kind":"background","sessionId":"d01d14e2-66","name":"task-320","state":"blocked"},
 {"pid":101,"cwd":"/p/nexus-app","kind":"interactive","sessionId":"s1","name":"nexus-app-0d","status":"idle"},
 {"pid":102,"cwd":"/p/beads-viewer","kind":"interactive","sessionId":"s2","name":"beads-viewer-41","status":"busy"},
 {"pid":103,"cwd":"/p/blogs","kind":"interactive","sessionId":"s3","name":"iterm-one","status":"idle"},
 {"pid":104,"cwd":"/p/blogs","kind":"interactive","sessionId":"s4","name":"ghostty-one","status":"idle"}
]`

const agentsOffice = `[{"pid":201,"cwd":"/p/jira-cli","kind":"interactive","sessionId":"r1","name":"jira-cli-94","status":"idle"}]`

// envs — окружение процессов по pid: адреса терминалов.
var envs = map[int]map[string]string{
	101: {"HC_TERMINAL_ID": "t20", "HC_TERMINAL_SOCKET": "/s/herdr.sock"},
	// tmux внутри Herdr: самый внутренний — tmux.
	102: {"HC_TERMINAL_ID": "t1x", "TMUX": "/tmp/tmux-501/default,1234,0", "TMUX_PANE": "%3"},
	103: {"ITERM_SESSION_ID": "w0t1p0:ABC-123"},
	104: {"TERM_PROGRAM": "ghostty"},
	201: {"HC_TERMINAL_ID": "t1j", "HC_TERMINAL_SOCKET": "/s/herdr.sock"},
}

func newService(f *fakeRun) *Service {
	return &Service{
		Run: f.run,
		Environ: func(_ context.Context, pid int) (map[string]string, error) {
			if e, ok := envs[pid]; ok {
				return e, nil
			}
			return nil, fmt.Errorf("no process %d", pid)
		},
		// bdv сам запущен в терминале Herdr: его адрес есть в окружении.
		BaseEnv: []string{"PATH=/bin", "CLAUDE_CONFIG_DIR=/leftover", "HC_TERMINAL_ID=t1x", "HC_SCOPE=83-9d"},
		// Все программы терминалов «установлены»; отсутствие — отдельный тест.
		LookPath: func(n string) (string, error) { return "/bin/" + n, nil },
		Sleep:    func(time.Duration) {},
	}
}

func listed(l Listing) []string {
	var out []string
	for _, s := range l.Sessions {
		acc := s.Account.Name
		if s.Account.Main {
			acc = "main"
		}
		busy := ""
		if s.Busy {
			busy = " busy"
		}
		out = append(out, fmt.Sprintf("%s/%s%s %s", acc, s.Name, busy, s.Route))
	}
	return out
}

func TestListBothAccountsWithRoutes(t *testing.T) {
	f := newFakeRun()
	f.out["claude agents --json"] = agentsMain
	f.out["claude agents --json @/h/.claude-office"] = agentsOffice
	l := newService(f).List(context.Background(), accounts)
	want := []string{
		"main/task-320 background:d01d14e2",
		"main/nexus-app-0d herdr:t20",
		"main/beads-viewer-41 busy tmux:%3",
		"main/iterm-one iterm:ABC-123",
		"main/ghostty-one clipboard",
		"office/jira-cli-94 herdr:t1j",
	}
	if got := listed(l); !slices.Equal(got, want) {
		t.Fatalf("sessions:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if len(l.Errors) != 0 {
		t.Fatalf("errors: %v", l.Errors)
	}
}

func TestListAccountErrorKeepsOthers(t *testing.T) {
	f := newFakeRun()
	f.out["claude agents --json"] = agentsMain
	f.fail["claude agents --json @/h/.claude-office"] = errors.New("not logged in")
	l := newService(f).List(context.Background(), accounts)
	if len(l.Sessions) != 5 {
		t.Fatalf("main sessions lost: %v", listed(l))
	}
	if len(l.Errors) != 1 || l.Errors[0].Account.Dir != office.Dir || !strings.Contains(l.Errors[0].Err.Error(), "not logged in") {
		t.Fatalf("errors = %+v", l.Errors)
	}
}

func TestListUnknownProcessIsClipboard(t *testing.T) {
	// Окружение не прочиталось (процесс уже вышел, чужой пользователь) — буфер.
	f := newFakeRun()
	f.out["claude agents --json"] = `[{"pid":999,"cwd":"/p","kind":"interactive","sessionId":"x","name":"gone","status":"idle"}]`
	l := newService(f).List(context.Background(), []Account{mainAcc})
	if got := listed(l); !slices.Equal(got, []string{"main/gone clipboard"}) {
		t.Fatalf("got %v", got)
	}
}

func TestListReadsTerminalFromPsOnDarwin(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("ps -E — только macOS")
	}
	f := newFakeRun()
	f.out["claude agents --json"] = `[{"pid":74671,"cwd":"/p","kind":"interactive","sessionId":"x","name":"nexus","status":"idle"}]`
	// Вид настоящего вывода ps -E -ww -o command= -p: команда, затем окружение.
	f.out["ps -E -ww -o command= -p 74671"] = "claude --resume x PATH=/bin HC_SCOPE=8339-9d3e HC_TERMINAL_ID=t20 HC_TERMINAL_SOCKET=/Users/n/.local/state/herdr-core/default/default.sock TERM_PROGRAM=ghostty\n"
	s := newService(f)
	s.Environ = nil
	l := s.List(context.Background(), []Account{mainAcc})
	if got := listed(l); !slices.Equal(got, []string{"main/nexus herdr:t20"}) {
		t.Fatalf("got %v", got)
	}
	if l.Sessions[0].Route.Socket != "/Users/n/.local/state/herdr-core/default/default.sock" {
		t.Fatalf("socket = %q", l.Sessions[0].Route.Socket)
	}
}

func TestListTerminalProgramMissingIsClipboard(t *testing.T) {
	// tmux в окружении есть, а самой программы нет в PATH (другой PATH у bdv):
	// вписать нечем — строка сразу «буфер», а не ошибка при отправке.
	f := newFakeRun()
	f.out["claude agents --json"] = agentsMain
	s := newService(f)
	s.LookPath = func(n string) (string, error) {
		if n == "tmux" {
			return "", errors.New("not found")
		}
		return "/bin/" + n, nil
	}
	got := listed(s.List(context.Background(), []Account{mainAcc}))
	if !slices.Contains(got, "main/beads-viewer-41 busy clipboard") || !slices.Contains(got, "main/nexus-app-0d herdr:t20") {
		t.Fatalf("got %v", got)
	}
}

// Команда, оставившая потомка с нашим stdout, не держит вызов дольше таймаута.
func TestExecRunHonoursDeadlineWithOrphan(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := execRun(ctx, Command{Name: "sh", Args: []string{"-c", "sleep 5 & sleep 5"}})
	if err == nil {
		t.Fatal("want a deadline error")
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("execRun took %v", d)
	}
}

// Сессия, куда не вписать, знает, где работает: Claude Desktop (его дочерние сессии
// тоже в claude agents) или приложение терминала — окно пишет это вместо «буфер».
func TestListAppOfCopyOnlySessions(t *testing.T) {
	f := newFakeRun()
	f.out["claude agents --json"] = `[
 {"pid":104,"cwd":"/p","kind":"interactive","sessionId":"s4","name":"ghostty-one","status":"idle"},
 {"pid":105,"cwd":"/p","kind":"interactive","sessionId":"s5","name":"desk","status":"busy"},
 {"pid":106,"cwd":"/p","kind":"interactive","sessionId":"s6","name":"term","status":"idle"}]`
	s := newService(f)
	env := s.Environ
	s.Environ = func(ctx context.Context, pid int) (map[string]string, error) {
		switch pid {
		case 105:
			return map[string]string{"CLAUDE_CODE_ENTRYPOINT": "claude-desktop"}, nil
		case 106:
			return map[string]string{"TERM_PROGRAM": "Apple_Terminal"}, nil
		}
		return env(ctx, pid)
	}
	var got []string
	for _, x := range s.List(context.Background(), []Account{mainAcc}).Sessions {
		got = append(got, x.Name+"="+x.Route.App)
	}
	slices.Sort(got)
	if want := []string{"desk=Desktop", "ghostty-one=Ghostty", "term=Terminal"}; !slices.Equal(got, want) {
		t.Fatalf("apps = %v, want %v", got, want)
	}
}
