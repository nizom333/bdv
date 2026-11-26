package agent

import (
	"context"
	"errors"
	"os"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

// routeKeys — переменные окружения, по которым определяется терминал сессии.
var routeKeys = []string{"TMUX", "TMUX_PANE", "HC_TERMINAL_ID", "HC_TERMINAL_SOCKET", "ITERM_SESSION_ID",
	"CLAUDE_CODE_ENTRYPOINT", "TERM_PROGRAM"}

// psEnvRe — переменная из routeKeys в выводе ps -E: окружение идёт после командной
// строки через пробел; значения адресов пробелов не содержат.
var psEnvRe = regexp.MustCompile(`(?:^|\s)(` + strings.Join(routeKeys, "|") + `)=(\S*)`)

// processEnv — переменные routeKeys процесса pid: на macOS из ps -E (своим процессам
// разрешено), на Linux из /proc/<pid>/environ. Иначе — ошибка: доставка через буфер.
func processEnv(ctx context.Context, s *Service, pid int) (map[string]string, error) {
	switch runtime.GOOS {
	case "darwin":
		out, err := s.run(ctx, Command{Name: "ps", Args: []string{"-E", "-ww", "-o", "command=", "-p", strconv.Itoa(pid)}, Env: s.baseEnv()})
		if err != nil {
			return nil, err
		}
		return parsePsEnv(string(out)), nil
	case "linux":
		b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/environ")
		if err != nil {
			return nil, err
		}
		env := map[string]string{}
		for kv := range strings.SplitSeq(string(b), "\x00") {
			if k, v, ok := strings.Cut(kv, "="); ok && slices.Contains(routeKeys, k) {
				env[k] = v
			}
		}
		return env, nil
	}
	return nil, errors.New("process environment is not available on " + runtime.GOOS)
}

func parsePsEnv(out string) map[string]string {
	env := map[string]string{}
	for _, m := range psEnvRe.FindAllStringSubmatch(out, -1) {
		env[m[1]] = m[2]
	}
	return env
}
