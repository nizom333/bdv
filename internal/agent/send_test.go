package agent

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// Экран Claude Code в tmux (capture-pane -p -e), снятый вживую: подсказка в строке
// ввода приглушена (ESC[2m), черновик — обычный текст.
const (
	rule        = "\x1b[38;5;244m────────────────────────────────────────\n"
	status      = "\x1b[39m  \x1b[38;5;154mOpus 5.5\x1b[90m │ beads-viewer\n"
	screenEmpty = "● done\n\n" + rule + "\x1b[39m❯ \x1b[2mTry \"edit <filepath> to…\"\x1b[0m\n" + rule + status
	screenDraft = "● done\n\n" + rule + "\x1b[39m❯ draft text\n" + rule + status
	// Черновик во второй строке поля ввода.
	screenDraft2 = "● done\n\n" + rule + "\x1b[39m❯ \n  second line\n" + rule + status
	// Открыт диалог разрешения: строки ввода нет.
	screenDialog = "Do you want to proceed?\n❯ 1. Yes\n  2. No\n\nEsc to cancel\n"
)

var (
	tmuxSess  = Session{Name: "bv", Account: mainAcc, Route: Route{Kind: Tmux, Target: "%3", Socket: "/tmp/tmux-501/default"}}
	herdrSess = Session{Name: "nexus", Account: mainAcc, Route: Route{Kind: Herdr, Target: "t20", Socket: "/s/herdr.sock"}}
	itermSess = Session{Name: "it", Account: mainAcc, Route: Route{Kind: ITerm, Target: "ABC-123"}}
)

func fallbackReason(t *testing.T, err error) Reason {
	t.Helper()
	var fb *Fallback
	if !errors.As(err, &fb) {
		t.Fatalf("err = %v, want *Fallback", err)
	}
	return fb.Reason
}

func TestSendTmuxEmptyPrompt(t *testing.T) {
	f := newFakeRun()
	f.out["tmux -S /tmp/tmux-501/default capture-pane -p -e -t %3"] = screenEmpty
	if err := newService(f).Send(context.Background(), tmuxSess, "/implement nexus-app-rus"); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"tmux -S /tmp/tmux-501/default capture-pane -p -e -t %3",
		"tmux -S /tmp/tmux-501/default set-buffer -b bdv-send -- /implement nexus-app-rus",
		"tmux -S /tmp/tmux-501/default paste-buffer -p -d -b bdv-send -t %3",
		"tmux -S /tmp/tmux-501/default send-keys -t %3 Enter",
	}
	if got := f.called("tmux"); !slices.Equal(got, want) {
		t.Fatalf("calls:\n%s", strings.Join(got, "\n"))
	}
}

func TestSendTmuxDraftIsNotTouched(t *testing.T) {
	for name, screen := range map[string]string{"one line": screenDraft, "second line": screenDraft2} {
		t.Run(name, func(t *testing.T) {
			f := newFakeRun()
			f.out["tmux -S /tmp/tmux-501/default capture-pane -p -e -t %3"] = screen
			err := newService(f).Send(context.Background(), tmuxSess, "/implement x")
			if r := fallbackReason(t, err); r != ReasonDraft {
				t.Fatalf("reason = %v, want ReasonDraft", r)
			}
			if got := f.called("tmux"); len(got) != 1 {
				t.Fatalf("typed into a draft: %v", got)
			}
		})
	}
}

func TestSendTmuxDialogOpen(t *testing.T) {
	f := newFakeRun()
	f.out["tmux -S /tmp/tmux-501/default capture-pane -p -e -t %3"] = screenDialog
	err := newService(f).Send(context.Background(), tmuxSess, "/implement x")
	if r := fallbackReason(t, err); r != ReasonNoPrompt {
		t.Fatalf("reason = %v, want ReasonNoPrompt", r)
	}
}

func TestSendTmuxFailureFallsBack(t *testing.T) {
	f := newFakeRun()
	f.fail["tmux -S /tmp/tmux-501/default capture-pane -p -e -t %3"] = errors.New("can't find pane: %3")
	err := newService(f).Send(context.Background(), tmuxSess, "/implement x")
	if r := fallbackReason(t, err); r != ReasonFailed {
		t.Fatalf("reason = %v", r)
	}
	if !strings.Contains(err.Error(), "can't find pane") {
		t.Fatalf("err = %v", err)
	}
}

func TestSendHerdr(t *testing.T) {
	f := newFakeRun()
	if err := newService(f).Send(context.Background(), herdrSess, "/implement x"); err != nil {
		t.Fatal(err)
	}
	if got := f.called("hc"); !slices.Equal(got, []string{"hc send t20 /implement x"}) {
		t.Fatalf("calls = %v", got)
	}
	c := f.calls[len(f.calls)-1]
	if !slices.Contains(c.Env, "HC_TERMINAL_SOCKET=/s/herdr.sock") {
		t.Fatalf("hc env lacks the session socket: %v", c.Env)
	}
	// Изнутри терминала Herdr hc send подписывает текст (<hc from="t1x">…</hc>), и
	// слэш-команда приходит в Claude сообщением, а не командой (проверено вживую).
	for _, kv := range c.Env {
		if strings.HasPrefix(kv, "HC_TERMINAL_ID=") || strings.HasPrefix(kv, "HC_SCOPE=") {
			t.Fatalf("hc send must run without the sender's terminal identity: %s", kv)
		}
	}
}

func TestSendHerdrTimeoutIsNotFallback(t *testing.T) {
	// hc send ждёт, пока человек допишет черновик. Не дождались — неизвестно, ушёл ли
	// текст: копировать в буфер нельзя (дубль).
	f := newFakeRun()
	f.block["hc send t20 /implement x"] = true
	s := newService(f)
	s.HerdrWait = 10 * time.Millisecond
	err := s.Send(context.Background(), herdrSess, "/implement x")
	if !errors.Is(err, ErrNotConfirmed) {
		t.Fatalf("err = %v, want ErrNotConfirmed", err)
	}
	var fb *Fallback
	if errors.As(err, &fb) {
		t.Fatal("timeout must not fall back to clipboard")
	}
}

func TestSendHerdrErrorFallsBack(t *testing.T) {
	f := newFakeRun()
	f.fail["hc send t20 /implement x"] = errors.New("terminal not found: t20")
	err := newService(f).Send(context.Background(), herdrSess, "/implement x")
	if r := fallbackReason(t, err); r != ReasonFailed {
		t.Fatalf("reason = %v", r)
	}
}

func TestSendITerm(t *testing.T) {
	f := newFakeRun()
	f.out["osascript read ABC-123"] = "● done\n────\n❯ \n────\n  Opus\n"
	if err := newService(f).Send(context.Background(), itermSess, "/implement x"); err != nil {
		t.Fatal(err)
	}
	if got := f.called("osascript"); !slices.Equal(got, []string{"osascript read ABC-123", "osascript write ABC-123 /implement x", "osascript enter ABC-123"}) {
		t.Fatalf("calls = %v", got)
	}
}

func TestSendITermAnyTextFallsBack(t *testing.T) {
	// Без стилей подсказку от черновика не отличить: любой текст — в буфер.
	f := newFakeRun()
	f.out["osascript read ABC-123"] = "────\n❯ Try \"edit <filepath> to…\"\n────\n"
	err := newService(f).Send(context.Background(), itermSess, "/implement x")
	if r := fallbackReason(t, err); r != ReasonDraft {
		t.Fatalf("reason = %v", r)
	}
	if got := f.called("osascript write"); len(got) != 0 {
		t.Fatalf("wrote anyway: %v", got)
	}
}

func TestSendWithoutTerminal(t *testing.T) {
	f := newFakeRun()
	s := newService(f)
	clip := Session{Name: "g", Account: mainAcc}
	if r := fallbackReason(t, s.Send(context.Background(), clip, "x")); r != ReasonNoTerminal {
		t.Fatalf("reason = %v", r)
	}
	bg := Session{Name: "b", Account: mainAcc, ID: "d01", Route: Route{Kind: Background, Target: "d01"}}
	if r := fallbackReason(t, s.Send(context.Background(), bg, "x")); r != ReasonBackground {
		t.Fatalf("reason = %v", r)
	}
	if len(f.calls) != 0 {
		t.Fatalf("no commands expected: %v", f.called(""))
	}
}

func TestSendEnterFailedIsNotFallback(t *testing.T) {
	// Текст уже в поле ввода: копировать в буфер нельзя, человек нажмёт Enter сам.
	f := newFakeRun()
	f.out["tmux -S /tmp/tmux-501/default capture-pane -p -e -t %3"] = screenEmpty
	f.fail["tmux -S /tmp/tmux-501/default send-keys -t %3 Enter"] = errors.New("lost server")
	if err := newService(f).Send(context.Background(), tmuxSess, "x"); !errors.Is(err, ErrNoEnter) {
		t.Fatalf("tmux err = %v, want ErrNoEnter", err)
	}
	f = newFakeRun()
	f.out["osascript read ABC-123"] = "────\n❯ \n────\n"
	f.fail["osascript enter ABC-123"] = errors.New("iTerm2 got an error")
	if err := newService(f).Send(context.Background(), itermSess, "x"); !errors.Is(err, ErrNoEnter) {
		t.Fatalf("iterm err = %v, want ErrNoEnter", err)
	}
}

func TestUnsafeTextIsNeverSent(t *testing.T) {
	// id задачи приходит из данных bd: перевод строки или ESC в нём сработали бы в
	// терминале как нажатия клавиш, ведущий «-» — как флаг hc или claude.
	for _, text := range []string{"/implement x\n/rm -rf", "/implement \x1b[2Jx", "--dangerously-skip-permissions", "/implement x\r", ""} {
		f := newFakeRun()
		f.out["tmux -S /tmp/tmux-501/default capture-pane -p -e -t %3"] = screenEmpty
		for _, sess := range []Session{tmuxSess, herdrSess, itermSess} {
			if err := newService(f).Send(context.Background(), sess, text); !errors.Is(err, ErrUnsafeText) {
				t.Fatalf("Send(%q) via %v = %v, want ErrUnsafeText", text, sess.Route, err)
			}
		}
		if _, err := newService(f).Launch(context.Background(), mainAcc, LaunchSpec{Dir: "/p", Name: "x", Text: text}); !errors.Is(err, ErrUnsafeText) {
			t.Fatalf("Launch(%q) = %v", text, err)
		}
		if len(f.calls) != 0 {
			t.Fatalf("commands ran for %q: %v", text, f.called(""))
		}
	}
}

func TestLaunchSanitizesName(t *testing.T) {
	f := newFakeRun()
	f.out["claude --bg -n nexus-app-rus.1 /implement x"] = "backgrounded · aa · nexus-app-rus.1\n"
	if _, err := newService(f).Launch(context.Background(), mainAcc, LaunchSpec{Dir: "/p", Name: "--nexus app/rus.1\x1b", Text: "/implement x"}); err != nil {
		t.Fatal(err)
	}
	if got := f.called("claude"); !slices.Equal(got, []string{"claude --bg -n nexus-app-rus.1 /implement x"}) {
		t.Fatalf("calls = %v", got)
	}
}
