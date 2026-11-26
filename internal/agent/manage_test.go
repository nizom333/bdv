package agent

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// Фоновая сессия останавливается и удаляется штатно: claude stop и claude rm от её
// аккаунта.
func TestStopBackground(t *testing.T) {
	f := newFakeRun()
	s := newService(f)
	err := s.Stop(context.Background(), BackgroundSession(office, "d85d", "x"))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range f.calls {
		got = append(got, keyOf(c))
	}
	want := []string{"claude stop d85d @/h/.claude-office", "claude rm d85d @/h/.claude-office"}
	if !slices.Equal(got, want) {
		t.Fatalf("calls = %v", got)
	}
}

// Сессия в терминале — SIGTERM её процессу; Desktop — нельзя (его сессии ведёт Desktop).
func TestStopInteractiveAndDesktop(t *testing.T) {
	s := newService(newFakeRun())
	var killed []int
	s.Signal = func(pid int) error { killed = append(killed, pid); return nil }
	term := Session{Account: mainAcc, SessionID: "s1", PID: 4242, Route: Route{Kind: Herdr, Target: "t1"}}
	f := newFakeRun()
	f.out["claude agents --json"] = `[{"pid":4242,"cwd":"/p","kind":"interactive","sessionId":"s1","name":"n","status":"idle"}]`
	s.Run = f.run
	if err := s.Stop(context.Background(), term); err != nil || !slices.Equal(killed, []int{4242}) {
		t.Fatalf("err = %v, killed = %v", err, killed)
	}
	desk := Session{Account: mainAcc, SessionID: "s2", PID: 77, Route: Route{App: "Desktop"}}
	if err := s.Stop(context.Background(), desk); !errors.Is(err, ErrDesktop) || len(killed) != 1 {
		t.Fatalf("desktop: err = %v, killed = %v", err, killed)
	}
}

// Команда, чтобы открыть сессию в отдельном окне: папка в кавычках, аккаунт — через
// CLAUDE_CONFIG_DIR, у фоновой — claude attach.
func TestResumeCommand(t *testing.T) {
	main := Session{Account: mainAcc, SessionID: "90d8", Cwd: "/p/my app"}
	if got := ResumeCommand(main); got != "cd '/p/my app' && claude --resume 90d8" {
		t.Fatalf("main: %q", got)
	}
	rh := Session{Account: office, SessionID: "r1", Cwd: "/p/it's"}
	if got := ResumeCommand(rh); got != `cd '/p/it'\''s' && CLAUDE_CONFIG_DIR='/h/.claude-office' claude --resume r1` {
		t.Fatalf("office: %q", got)
	}
	bg := BackgroundSession(mainAcc, "d85d", "x")
	if got := ResumeCommand(bg); got != "claude attach d85d" {
		t.Fatalf("background: %q", got)
	}
}

// Закрытая сессия забывается: записи bdv о ней уходят, о других — остаются.
func TestHubForget(t *testing.T) {
	dir := t.TempDir()
	env := map[string]string{"XDG_STATE_HOME": dir, "XDG_CONFIG_HOME": dir}
	h := NewHub(func(k string) string { return env[k] }, dir)
	at := time.Date(2026, 11, 26, 19, 0, 0, 0, time.UTC)
	for _, d := range []Dispatch{
		{Project: "/p", Issue: "a", Account: "/h/.claude", SessionID: "s1", At: at},
		{Project: "/p", Issue: "b", Account: "/h/.claude", SessionID: "s1", At: at},
		{Project: "/p", Issue: "c", Account: "/h/.claude", SessionID: "s2", At: at},
	} {
		if err := h.Record(d); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.Forget("/p", Dispatch{Account: "/h/.claude", SessionID: "s1"}); err != nil {
		t.Fatal(err)
	}
	ds := h.Dispatches("/p")
	if len(ds) != 1 || ds[0].Issue != "c" {
		t.Fatalf("left = %+v", ds)
	}
	if _, err := LoadDispatches(DispatchFile(filepath.Join(dir, "bdv", "projects"), "/p")); err != nil {
		t.Fatal(err)
	}
}

// Время запуска сессии — из startedAt (мс) claude agents.
func TestListStartedAt(t *testing.T) {
	f := newFakeRun()
	f.out["claude agents --json"] = `[{"pid":101,"cwd":"/p","kind":"interactive","sessionId":"s","name":"n","status":"idle","startedAt":1795278550742}]`
	l := newService(f).List(context.Background(), []Account{mainAcc})
	if got := l.Sessions[0].StartedAt; got.UnixMilli() != 1795278550742 {
		t.Fatalf("started = %v", got)
	}
}

// Где работает сессия, неизвестно (окружение не прочиталось, Windows) — не трогать:
// это может быть Claude Desktop.
func TestStopUnknownRouteRefused(t *testing.T) {
	s := newService(newFakeRun())
	s.Signal = func(int) error { t.Fatal("signal sent"); return nil }
	sess := Session{Account: mainAcc, SessionID: "s1", PID: 4242}
	if err := s.Stop(context.Background(), sess); !errors.Is(err, ErrUnknownTerminal) {
		t.Fatalf("err = %v", err)
	}
}

// PID проверяется заново перед сигналом: сессия вышла, PID занял другой процесс —
// сигнала нет.
func TestStopChecksPIDIsStillTheSession(t *testing.T) {
	f := newFakeRun()
	f.out["claude agents --json"] = `[{"pid":4242,"cwd":"/p","kind":"interactive","sessionId":"other","name":"n","status":"idle"}]`
	s := newService(f)
	s.Signal = func(int) error { t.Fatal("signal to a reused PID"); return nil }
	sess := Session{Account: mainAcc, SessionID: "s1", PID: 4242, Route: Route{Kind: Herdr, Target: "t1"}}
	if err := s.Stop(context.Background(), sess); !errors.Is(err, ErrGone) {
		t.Fatalf("err = %v", err)
	}
}

// claude stop не прошёл (сессия уже остановлена) — claude rm всё равно пробуется.
func TestStopBackgroundRemovesEvenIfStopFails(t *testing.T) {
	f := newFakeRun()
	f.fail["claude stop d85d"] = errors.New("not running")
	s := newService(f)
	if err := s.Stop(context.Background(), BackgroundSession(mainAcc, "d85d", "x")); err != nil {
		t.Fatal(err)
	}
	if k := keyOf(f.calls[len(f.calls)-1]); k != "claude rm d85d" {
		t.Fatalf("last call = %s", k)
	}
}

// id в команде — в кавычках, если в нём есть что-то кроме букв, цифр и «-».
func TestResumeCommandQuotesID(t *testing.T) {
	if got := ResumeCommand(Session{Account: mainAcc, SessionID: "a;rm -rf ~"}); got != "claude --resume 'a;rm -rf ~'" {
		t.Fatalf("got %q", got)
	}
}
