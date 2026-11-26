package agent

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
)

// Reason — почему текст не вписан в сессию, а должен уйти в буфер обмена.
type Reason int

const (
	ReasonNoTerminal Reason = iota // терминалом сессии управлять нельзя
	ReasonBackground               // фоновая сессия: открыть через attach
	ReasonDraft                    // в поле ввода сессии есть текст
	ReasonNoPrompt                 // поле ввода не найдено: открыт диалог или экран другой
	ReasonFailed                   // команда терминала не сработала (Err)
)

// Fallback — текст не вписан, вызывающий копирует его в буфер и говорит почему.
// Вписать не пытались или попытка сорвалась до ввода: дубля не будет.
type Fallback struct {
	Reason Reason
	Err    error // для ReasonFailed
}

func (f *Fallback) Error() string {
	if f.Err != nil {
		return f.Err.Error()
	}
	return "fallback to clipboard"
}

func (f *Fallback) Unwrap() error { return f.Err }

// ErrNotConfirmed — Herdr не ответил вовремя (ждёт черновик человека): текст мог
// уйти позже. В буфер не копируется.
var ErrNotConfirmed = errors.New("herdr did not confirm the send")

// ErrNoEnter — текст вписан в поле ввода, но Enter не нажался: человек нажмёт сам.
// В буфер не копируется (дубль).
var ErrNoEnter = errors.New("typed, but Enter was not pressed")

// defaultHerdrWait — сколько ждать hc send.
const defaultHerdrWait = 10 * time.Second

// pasteSettle — пауза между вставкой и Enter: Claude Code должен принять вставку.
const pasteSettle = 300 * time.Millisecond

// ErrUnsafeText — текст нельзя вписывать в терминал или передавать аргументом:
// управляющие символы (перевод строки, ESC сработали бы как нажатия клавиш) или
// ведущий «-» (программа прочла бы его как флаг).
var ErrUnsafeText = errors.New("command has control characters or starts with '-'")

// CheckText — проверка текста команды до любой отправки или запуска.
func CheckText(text string) error {
	if strings.TrimSpace(text) == "" || strings.HasPrefix(text, "-") {
		return ErrUnsafeText
	}
	for _, r := range text {
		if r < 0x20 || (r >= 0x7f && r <= 0x9f) {
			return ErrUnsafeText
		}
	}
	return nil
}

// Send вписывает text в поле ввода сессии и отправляет Enter. Ошибки: *Fallback —
// скопировать в буфер; ErrNotConfirmed — неизвестно, дошло ли; ErrUnsafeText —
// текст не отправляется никуда.
func (s *Service) Send(ctx context.Context, sess Session, text string) error {
	if err := CheckText(text); err != nil {
		return err
	}
	switch sess.Route.Kind {
	case Tmux:
		return s.sendTmux(ctx, sess.Route, text)
	case Herdr:
		return s.sendHerdr(ctx, sess.Route, text)
	case ITerm:
		return s.sendITerm(ctx, sess.Route, text)
	case Background:
		return &Fallback{Reason: ReasonBackground}
	}
	return &Fallback{Reason: ReasonNoTerminal}
}

func (s *Service) sendTmux(ctx context.Context, r Route, text string) error {
	tmux := func(args ...string) ([]byte, error) {
		if r.Socket != "" {
			args = append([]string{"-S", r.Socket}, args...)
		}
		return s.run(ctx, Command{Name: "tmux", Args: args, Env: s.baseEnv()})
	}
	screen, err := tmux("capture-pane", "-p", "-e", "-t", r.Target)
	if err != nil {
		return &Fallback{Reason: ReasonFailed, Err: err}
	}
	if fb := checkPrompt(string(screen), true); fb != nil {
		return fb
	}
	// Вставкой (bracketed paste), а не набором: текст приходит целиком.
	if _, err := tmux("set-buffer", "-b", "bdv-send", "--", text); err != nil {
		return &Fallback{Reason: ReasonFailed, Err: err}
	}
	if _, err := tmux("paste-buffer", "-p", "-d", "-b", "bdv-send", "-t", r.Target); err != nil {
		return &Fallback{Reason: ReasonFailed, Err: err}
	}
	s.sleep(pasteSettle)
	// Текст уже в поле: ошибка Enter — не повод копировать (человек нажмёт сам).
	if _, err := tmux("send-keys", "-t", r.Target, "Enter"); err != nil {
		return ErrNoEnter
	}
	return nil
}

func (s *Service) sendHerdr(ctx context.Context, r Route, text string) error {
	wait := s.HerdrWait
	if wait <= 0 {
		wait = defaultHerdrWait
	}
	hctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	// Без адреса своего терминала: изнутри Herdr hc send подписывает текст
	// (<hc from="t1x">…</hc>), и слэш-команда доходит до Claude сообщением, а не
	// командой. Без подписи текст вписывается как есть (проверено вживую).
	env := dropEnv(s.baseEnv(), "HC_TERMINAL_ID", "HC_SCOPE")
	if r.Socket != "" {
		env = setEnv(env, "HC_TERMINAL_SOCKET", r.Socket)
	}
	_, err := s.run(hctx, Command{Name: "hc", Args: []string{"send", r.Target, text}, Env: env})
	switch {
	case err == nil:
		return nil
	case errors.Is(hctx.Err(), context.DeadlineExceeded) && ctx.Err() == nil:
		return ErrNotConfirmed
	case ctx.Err() != nil:
		return ctx.Err()
	}
	return &Fallback{Reason: ReasonFailed, Err: err}
}

// itermScript — read: видимый текст сессии с unique id; write: вписать текст без
// перевода строки; enter: нажать Enter. Аргументы: режим, id, текст. Ввод и Enter —
// разные вызовы: ошибка после ввода не должна уводить в буфер (дубль).
const itermScript = `on run argv
	set mode to item 1 of argv
	set sid to item 2 of argv
	tell application "iTerm2"
		repeat with w in windows
			repeat with t in tabs of w
				repeat with s in sessions of t
					if unique id of s is sid then
						if mode is "read" then return contents of s
						if mode is "write" then tell s to write text (item 3 of argv) newline no
						if mode is "enter" then tell s to write text ""
						return "ok"
					end if
				end repeat
			end repeat
		end repeat
	end tell
	error "iTerm2 session not found: " & sid
end run`

func (s *Service) sendITerm(ctx context.Context, r Route, text string) error {
	osa := func(args ...string) ([]byte, error) {
		return s.run(ctx, Command{Name: "osascript", Args: append([]string{"-e", itermScript}, args...), Env: s.baseEnv()})
	}
	screen, err := osa("read", r.Target)
	if err != nil {
		return &Fallback{Reason: ReasonFailed, Err: err}
	}
	if fb := checkPrompt(string(screen), false); fb != nil {
		return fb
	}
	if _, err := osa("write", r.Target, text); err != nil {
		return &Fallback{Reason: ReasonFailed, Err: err}
	}
	s.sleep(pasteSettle)
	if _, err := osa("enter", r.Target); err != nil {
		return ErrNoEnter
	}
	return nil
}

func setEnv(env []string, k, v string) []string {
	return append(dropEnv(env, k), k+"="+v)
}

// dropEnv — env без переменных keys.
func dropEnv(env []string, keys ...string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		if !slices.Contains(keys, k) {
			out = append(out, kv)
		}
	}
	return out
}

// promptMark — знак строки ввода Claude Code.
const promptMark = "❯"

// checkPrompt ищет поле ввода Claude Code на экране: строка с ❯ сразу под линией
// «──…» и строки под ней до следующей линии. nil — поле пустое. styled — экран с
// ANSI-стилями (tmux): приглушённый текст — подсказка, не черновик; без стилей
// (iTerm2) любой текст считается черновиком.
func checkPrompt(screen string, styled bool) *Fallback {
	lines := strings.Split(strings.TrimRight(screen, "\n"), "\n")
	plain := make([]string, len(lines))
	for i, l := range lines {
		plain[i] = strings.TrimSpace(visible(l, false))
	}
	start := -1
	for i := len(lines) - 1; i > 0; i-- {
		if strings.HasPrefix(plain[i], promptMark) && isRule(plain[i-1]) {
			start = i
			break
		}
	}
	if start < 0 {
		return &Fallback{Reason: ReasonNoPrompt}
	}
	end := -1
	for i := start + 1; i < len(lines); i++ {
		if isRule(plain[i]) {
			end = i
			break
		}
	}
	if end < 0 {
		return &Fallback{Reason: ReasonNoPrompt}
	}
	for i := start; i < end; i++ {
		text := visible(lines[i], styled)
		if i == start {
			_, text, _ = strings.Cut(text, promptMark)
		}
		if strings.TrimSpace(text) != "" {
			return &Fallback{Reason: ReasonDraft}
		}
	}
	return nil
}

// isRule — линия рамки поля ввода; в верхнюю Claude Code может вписать имя сессии.
func isRule(s string) bool { return strings.HasPrefix(s, "──") }

// visible — текст строки без ANSI-последовательностей; dropFaint выбрасывает
// приглушённые (SGR 2) куски.
func visible(s string, dropFaint bool) string {
	var b strings.Builder
	faint := false
	for i := 0; i < len(s); {
		c := s[i]
		if c != 0x1b {
			// Многобайтовые руны копируются побайтно.
			if !faint || !dropFaint {
				b.WriteByte(c)
			}
			i++
			continue
		}
		if i+1 >= len(s) {
			break
		}
		switch s[i+1] {
		case '[':
			j := i + 2
			for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
				j++
			}
			if j < len(s) && s[j] == 'm' {
				faint = sgrFaint(s[i+2:j], faint)
			}
			i = j + 1
		case ']':
			// OSC до BEL или ESC \.
			j := i + 2
			for j < len(s) && s[j] != 0x07 && !(s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\') {
				j++
			}
			if j < len(s) && s[j] == 0x1b {
				j++
			}
			i = j + 1
		default:
			i += 2
		}
	}
	return b.String()
}

// sgrFaint — состояние «приглушено» после SGR с параметрами params.
func sgrFaint(params string, faint bool) bool {
	ps := strings.Split(params, ";")
	for i := 0; i < len(ps); i++ {
		switch ps[i] {
		case "", "0", "22":
			faint = false
		case "2":
			faint = true
		case "38", "48", "58":
			// Расширенный цвет: 5;n или 2;r;g;b — не трогают яркость.
			if i+1 < len(ps) && ps[i+1] == "5" {
				i += 2
			} else if i+1 < len(ps) && ps[i+1] == "2" {
				i += 4
			}
		}
	}
	return faint
}
