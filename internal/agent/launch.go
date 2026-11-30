package agent

import (
	"context"
	"encoding/json"
	"os/exec"
	"regexp"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Launched — запущенная фоновая сессия.
type Launched struct {
	ID   string // для claude attach; "" — не удалось узнать
	Name string
}

// unsafeName — символы, недопустимые в имени сессии: имя идёт аргументом -n.
var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// SessionName — имя сессии из id задачи: только A-Z a-z 0-9 . _ -, без «-» по краям.
func SessionName(id string) string {
	n := strings.Trim(unsafeName.ReplaceAllString(id, "-"), "-")
	if n == "" {
		return "bdv-task"
	}
	return n
}

// bgRe — строка claude --bg: «backgrounded · <id> · <name>».
var bgRe = regexp.MustCompile(`backgrounded\s*·\s*(\S+)\s*·\s*(.+)`)

// Launch запускает фоновую сессию аккаунта acc в папке dir с именем name и начальным
// промптом text (слэш-команда в нём выполняется как команда). system — правило сессии
// (ProgressPrompt): уходит в конец её системного промпта, а text остаётся как есть;
// "" — без правила.
func (s *Service) Launch(ctx context.Context, acc Account, dir, name, text, system string) (Launched, error) {
	if err := CheckText(text); err != nil {
		return Launched{}, err
	}
	name = SessionName(name)
	args := []string{"--bg", "-n", name}
	if system != "" {
		if err := CheckText(system); err != nil {
			return Launched{}, err
		}
		args = append(args, "--append-system-prompt", system)
	}
	out, err := s.run(ctx, Command{
		Name: "claude", Args: append(args, text),
		Env: acc.Env(s.baseEnv()), Dir: dir,
	})
	if err != nil {
		return Launched{}, err
	}
	if m := bgRe.FindStringSubmatch(ansi.Strip(string(out))); m != nil {
		return Launched{ID: m[1], Name: firstLine(m[2])}, nil
	}
	// Формат вывода поменялся: ищем фоновую сессию с этим именем. Имя — id задачи,
	// и прошлый запуск той же задачи мог оставить сессию с тем же именем: берём
	// самую новую, иначе o откроет старую.
	l := Launched{Name: name}
	if b, err := s.run(ctx, Command{Name: "claude", Args: []string{"agents", "--json"}, Env: acc.Env(s.baseEnv())}); err == nil {
		var items []agentJSON
		if json.Unmarshal(b, &items) == nil {
			var newest int64 = -1
			for _, it := range items {
				if it.Kind == "background" && it.Name == name && it.StartedAt > newest {
					l.ID, newest = it.ID, it.StartedAt
				}
			}
		}
	}
	return l, nil
}

// OpenCmd — команда, открывающая сессию в этом терминале; nil — так не открыть.
// Фоновая — claude attach (выход: ← или Ctrl+Z); в терминале Herdr — hc attach
// (выход: Ctrl+\). Сессии tmux и iTerm2 живут в чужом окне: их не открыть отсюда.
func (s *Service) OpenCmd(sess Session) *exec.Cmd {
	switch sess.Route.Kind {
	case Background:
		c := exec.Command("claude", "attach", sess.ID)
		c.Env = sess.Account.Env(s.baseEnv())
		return c
	case Herdr:
		c := exec.Command("hc", "attach", sess.Route.Target)
		c.Env = dropEnv(s.baseEnv(), "HC_TERMINAL_ID", "HC_SCOPE")
		if sess.Route.Socket != "" {
			c.Env = setEnv(c.Env, "HC_TERMINAL_SOCKET", sess.Route.Socket)
		}
		return c
	}
	return nil
}

// Available — claude есть в PATH.
func Available() bool {
	_, err := exec.LookPath("claude")
	return err == nil
}
