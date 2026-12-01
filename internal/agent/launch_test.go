package agent

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestLaunchInAccount(t *testing.T) {
	f := newFakeRun()
	// Настоящий вывод claude --bg (2026-11-26).
	f.out["claude --bg -n nexus-app-rus /implement nexus-app-rus @/h/.claude-office"] = "Starting background service…\n" +
		"backgrounded · d85dcc7a · nexus-app-rus\n  claude agents             list sessions\n  claude attach d85dcc7a    open in this terminal\n"
	got, err := newService(f).Launch(context.Background(), office, LaunchSpec{Dir: "/p/nexus-app", Name: "nexus-app-rus", Text: "/implement nexus-app-rus"})
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "d85dcc7a" || got.Name != "nexus-app-rus" {
		t.Fatalf("launched = %+v", got)
	}
	c := f.calls[0]
	if c.Dir != "/p/nexus-app" {
		t.Fatalf("dir = %q", c.Dir)
	}
}

// Правило сессии (Rule) уходит флагом --append-system-prompt перед промптом: сам
// промпт — та же команда, без приписок. Пустое правило — флага нет.
func TestLaunchAppendsSystemPrompt(t *testing.T) {
	f := newFakeRun()
	rule := ProgressRule("x")
	f.out["claude --bg -n x --append-system-prompt "+rule+" /implement x"] = "backgrounded · aa11 · x\n"
	got, err := newService(f).Launch(context.Background(), mainAcc, LaunchSpec{Dir: "/p", Name: "x", Text: "/implement x", Rule: rule})
	if err != nil || got.ID != "aa11" {
		t.Fatalf("got %+v, %v", got, err)
	}
	if args := f.calls[0].Args; args[len(args)-1] != "/implement x" {
		t.Fatalf("prompt changed: %q", args)
	}
	if _, err := newService(f).Launch(context.Background(), mainAcc, LaunchSpec{Dir: "/p", Name: "x", Text: "/implement x", Rule: "line\nbreak"}); err != ErrUnsafeText {
		t.Fatalf("unsafe rule: %v", err)
	}
}

// Правило прогресса называет задачу, поля metadata и просит не тратить на них ход. bd
// ставится перед командой через «;», а не «&&»: сбой записи прогресса не отменяет работу.
func TestProgressRule(t *testing.T) {
	p := ProgressRule("bdv-12")
	for _, want := range []string{"bd update bdv-12", "progress_total", "progress_done", "progress_step", "3-6 steps", "; <command>"} {
		if !strings.Contains(p, want) {
			t.Errorf("rule lacks %q: %s", want, p)
		}
	}
	if strings.Contains(p, "&&") {
		t.Errorf("rule chains with &&: %s", p)
	}
	if CheckText(p) != nil || len(strings.Fields(p)) > 90 {
		t.Fatalf("rule unsafe or long (%d words): %s", len(strings.Fields(p)), p)
	}
}

func TestLaunchMainHasNoConfigDir(t *testing.T) {
	f := newFakeRun()
	f.out["claude --bg -n x /implement x"] = "backgrounded · aa11 · x\n"
	if _, err := newService(f).Launch(context.Background(), mainAcc, LaunchSpec{Dir: "/p", Name: "x", Text: "/implement x"}); err != nil {
		t.Fatal(err)
	}
	for _, kv := range f.calls[0].Env {
		if strings.HasPrefix(kv, "CLAUDE_CONFIG_DIR=") {
			t.Fatalf("main account launched with %s", kv)
		}
	}
}

func TestLaunchUntrustedWorkspace(t *testing.T) {
	f := newFakeRun()
	f.fail["claude --bg -n x /implement x"] = errors.New("Workspace not trusted. Run `claude` in /p once and accept the trust prompt, then retry.")
	_, err := newService(f).Launch(context.Background(), mainAcc, LaunchSpec{Dir: "/p", Name: "x", Text: "/implement x"})
	if err == nil || !strings.Contains(err.Error(), "Workspace not trusted") {
		t.Fatalf("err = %v", err)
	}
}

func TestLaunchUnparsedOutputFindsByName(t *testing.T) {
	f := newFakeRun()
	f.out["claude --bg -n x /implement x"] = "started\n"
	// Прошлый запуск той же задачи оставил сессию с тем же именем: нужна новая.
	f.out["claude agents --json"] = `[
	 {"id":"bb22","cwd":"/p","kind":"background","sessionId":"bb22-1","name":"x","state":"working","startedAt":200},
	 {"id":"old1","cwd":"/p","kind":"background","sessionId":"old1-1","name":"x","state":"blocked","startedAt":100}]`
	got, err := newService(f).Launch(context.Background(), mainAcc, LaunchSpec{Dir: "/p", Name: "x", Text: "/implement x"})
	if err != nil || got.ID != "bb22" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestOpenCmd(t *testing.T) {
	s := newService(newFakeRun())
	bg := Session{Account: office, ID: "d85d", Route: Route{Kind: Background, Target: "d85d"}}
	c := s.OpenCmd(bg)
	if c == nil || !slices.Equal(c.Args, []string{"claude", "attach", "d85d"}) || !slices.Contains(c.Env, "CLAUDE_CONFIG_DIR=/h/.claude-office") {
		t.Fatalf("background open = %v", c)
	}
	// Сессия в терминале Herdr открывается hc attach: этот терминал «садится» на её
	// терминал, Ctrl+\ возвращает в bdv.
	c = s.OpenCmd(herdrSess)
	if c == nil || !slices.Equal(c.Args, []string{"hc", "attach", "t20"}) || !slices.Contains(c.Env, "HC_TERMINAL_SOCKET=/s/herdr.sock") {
		t.Fatalf("herdr open = %v", c)
	}
	for _, sess := range []Session{tmuxSess, itermSess, {Name: "g"}} {
		if c := s.OpenCmd(sess); c != nil {
			t.Fatalf("%v must not be openable, got %v", sess.Route, c.Args)
		}
	}
}

func TestSessionRank(t *testing.T) {
	// Свободные, в которые можно вписать; свободные через буфер; занятые; фоновые.
	free := Session{Route: Route{Kind: Herdr}}
	clip := Session{}
	busy := Session{Route: Route{Kind: Tmux}, Busy: true}
	bg := Session{Route: Route{Kind: Background}}
	if !(free.Rank() < clip.Rank() && clip.Rank() < busy.Rank() && busy.Rank() < bg.Rank()) {
		t.Fatalf("ranks: %d %d %d %d", free.Rank(), clip.Rank(), busy.Rank(), bg.Rank())
	}
}
