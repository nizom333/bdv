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
	got, err := newService(f).Launch(context.Background(), office, "/p/nexus-app", "nexus-app-rus", "/implement nexus-app-rus")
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

func TestLaunchMainHasNoConfigDir(t *testing.T) {
	f := newFakeRun()
	f.out["claude --bg -n x /implement x"] = "backgrounded · aa11 · x\n"
	if _, err := newService(f).Launch(context.Background(), mainAcc, "/p", "x", "/implement x"); err != nil {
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
	_, err := newService(f).Launch(context.Background(), mainAcc, "/p", "x", "/implement x")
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
	got, err := newService(f).Launch(context.Background(), mainAcc, "/p", "x", "/implement x")
	if err != nil || got.ID != "bb22" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestAttachCmd(t *testing.T) {
	s := newService(newFakeRun())
	c := s.AttachCmd(office, "d85dcc7a")
	if !slices.Equal(c.Args[1:], []string{"attach", "d85dcc7a"}) {
		t.Fatalf("args = %v", c.Args)
	}
	if !slices.Contains(c.Env, "CLAUDE_CONFIG_DIR=/h/.claude-office") {
		t.Fatalf("env = %v", c.Env)
	}
}
