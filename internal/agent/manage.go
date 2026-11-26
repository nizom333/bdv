package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// ErrDesktop — сессию Claude Desktop bdv не останавливает: её ведёт Desktop.
var ErrDesktop = errors.New("Claude Desktop session: stop it in Claude Desktop")

// Stop останавливает сессию: фоновую — claude stop и claude rm от её аккаунта, в
// терминале — SIGTERM её процессу (переписка сохраняется: claude --resume её поднимет).
// Сессию Claude Desktop — нет (ErrDesktop).
func (s *Service) Stop(ctx context.Context, sess Session) error {
	switch {
	case sess.Route.Kind == Background:
		env := sess.Account.Env(s.baseEnv())
		if _, err := s.run(ctx, Command{Name: "claude", Args: []string{"stop", sess.ID}, Env: env}); err != nil {
			return err
		}
		_, err := s.run(ctx, Command{Name: "claude", Args: []string{"rm", sess.ID}, Env: env})
		return err
	case sess.Route.App == "Desktop":
		return ErrDesktop
	case sess.PID <= 0:
		return fmt.Errorf("no process for session %s", sess.Name)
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
		return acc + "claude attach " + sess.ID
	}
	cmd := acc + "claude --resume " + sess.SessionID
	if sess.Cwd != "" {
		cmd = "cd " + shellQuote(sess.Cwd) + " && " + cmd
	}
	return cmd
}

// shellQuote — строка в одинарных кавычках для sh.
func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
