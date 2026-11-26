package agent

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// ErrDesktop — сессию Claude Desktop bdv не останавливает: её ведёт Desktop.
var ErrDesktop = errors.New("Claude Desktop session")

// ErrUnknownTerminal — неизвестно, где работает сессия (окружение процесса не
// прочиталось): это может быть Claude Desktop, поэтому bdv её не трогает.
var ErrUnknownTerminal = errors.New("unknown terminal")

// ErrGone — сессии с этим процессом уже нет: сигнал ушёл бы чужому процессу.
var ErrGone = errors.New("session is no longer running")

// Stop останавливает сессию: фоновую — claude stop и claude rm от её аккаунта (rm — и
// если stop не прошёл: сессия могла уже остановиться), в терминале — SIGTERM её процессу
// (переписка сохраняется: claude --resume её поднимет). Перед сигналом PID проверяется
// заново по claude agents: список мог устареть, и PID — достаться другому процессу.
// Сессию Claude Desktop (ErrDesktop) и сессию в неизвестном месте (ErrUnknownTerminal)
// — нет.
func (s *Service) Stop(ctx context.Context, sess Session) error {
	switch {
	case sess.Route.Kind == Background:
		env := sess.Account.Env(s.baseEnv())
		_, stopErr := s.run(ctx, Command{Name: "claude", Args: []string{"stop", sess.ID}, Env: env})
		if _, err := s.run(ctx, Command{Name: "claude", Args: []string{"rm", sess.ID}, Env: env}); err != nil {
			return cmp.Or(stopErr, err)
		}
		return nil
	case sess.Route.App == "Desktop":
		return ErrDesktop
	case !sess.Route.Kind.Typeable() && sess.Route.App == "":
		return ErrUnknownTerminal
	case sess.PID <= 0:
		return ErrGone
	}
	out, err := s.run(ctx, Command{Name: "claude", Args: []string{"agents", "--json"}, Env: sess.Account.Env(s.baseEnv())})
	if err != nil {
		return err
	}
	var items []agentJSON
	if err := json.Unmarshal(out, &items); err != nil {
		return fmt.Errorf("claude agents --json: %w", err)
	}
	if !slices.ContainsFunc(items, func(it agentJSON) bool { return it.PID == sess.PID && it.SessionID == sess.SessionID }) {
		return ErrGone
	}
	sig := s.Signal
	if sig == nil {
		sig = terminate
	}
	return sig(sess.PID)
}

// ResumeCommand — команда, чтобы открыть сессию в отдельном окне терминала: фоновую —
// claude attach, остальные — claude --resume в её папке; не основной аккаунт — через
// CLAUDE_CONFIG_DIR.
func ResumeCommand(sess Session) string {
	acc := ""
	if !sess.Account.Main && sess.Account.Dir != "" {
		acc = "CLAUDE_CONFIG_DIR=" + shellQuote(sess.Account.Dir) + " "
	}
	if sess.Route.Kind == Background {
		return acc + "claude attach " + safeArg(sess.ID)
	}
	cmd := acc + "claude --resume " + safeArg(sess.SessionID)
	if sess.Cwd != "" {
		cmd = "cd " + shellQuote(sess.Cwd) + " && " + cmd
	}
	return cmd
}

// safeArg — id как есть, если в нём только буквы, цифры и «-»; иначе в кавычках: id
// приходят из JSON и файла записей, а команду вставляют в терминал.
func safeArg(id string) string {
	for _, r := range id {
		if !(r == '-' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
			return shellQuote(id)
		}
	}
	return id
}

// shellQuote — строка в одинарных кавычках для sh.
func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
