package agent

import (
	"context"
	"encoding/json"
	"os/exec"
	"regexp"

	"github.com/charmbracelet/x/ansi"
)

// Launched — запущенная фоновая сессия.
type Launched struct {
	ID   string // для claude attach; "" — не удалось узнать
	Name string
}

// bgRe — строка claude --bg: «backgrounded · <id> · <name>».
var bgRe = regexp.MustCompile(`backgrounded\s*·\s*(\S+)\s*·\s*(.+)`)

// Launch запускает фоновую сессию аккаунта acc в папке dir с именем name и начальным
// промптом text (слэш-команда в нём выполняется как команда).
func (s *Service) Launch(ctx context.Context, acc Account, dir, name, text string) (Launched, error) {
	out, err := s.run(ctx, Command{
		Name: "claude", Args: []string{"--bg", "-n", name, text},
		Env: acc.Env(s.baseEnv()), Dir: dir,
	})
	if err != nil {
		return Launched{}, err
	}
	if m := bgRe.FindStringSubmatch(ansi.Strip(string(out))); m != nil {
		return Launched{ID: m[1], Name: firstLine(m[2])}, nil
	}
	// Формат вывода поменялся: ищем фоновую сессию с этим именем.
	l := Launched{Name: name}
	if b, err := s.run(ctx, Command{Name: "claude", Args: []string{"agents", "--json"}, Env: acc.Env(s.baseEnv())}); err == nil {
		var items []agentJSON
		if json.Unmarshal(b, &items) == nil {
			for _, it := range items {
				if it.Kind == "background" && it.Name == name {
					l.ID = it.ID
				}
			}
		}
	}
	return l, nil
}

// AttachCmd — команда, открывающая фоновую сессию в этом терминале.
func (s *Service) AttachCmd(acc Account, id string) *exec.Cmd {
	c := exec.Command("claude", "attach", id)
	c.Env = acc.Env(s.baseEnv())
	return c
}

// Available — claude есть в PATH.
func Available() bool {
	_, err := exec.LookPath("claude")
	return err == nil
}
