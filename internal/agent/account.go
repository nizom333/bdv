// Пакет agent — сессии Claude Code для отправки задачи из bdv: аккаунты (папки
// конфигурации), список сессий, доставка текста в терминал сессии и запуск новой.
// Основа — сам Claude Code (claude agents --json, claude --bg); Herdr, tmux и iTerm2 —
// только способы вписать текст в уже открытую сессию.
package agent

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// configEnv — переменная Claude Code с папкой конфигурации аккаунта.
const configEnv = "CLAUDE_CONFIG_DIR"

// Account — аккаунт Claude Code: папка его конфигурации.
type Account struct {
	// Name — имя для экрана; у основного без имени из настроек — "" (bdv подставит
	// своё слово на языке интерфейса).
	Name string
	Dir  string // абсолютный путь
	// Main — основной аккаунт (~/.claude): запускается без CLAUDE_CONFIG_DIR.
	Main bool
	// Hidden — скрыт в настройках: в окне агента его нет (только в AllAccounts).
	Hidden bool
}

// Env — окружение base для команд claude этого аккаунта. У основного переменная
// CLAUDE_CONFIG_DIR убирается, а не ставится в ~/.claude: с ней Claude Code ищет
// глобальный конфиг (~/.claude.json) в другом месте.
func (a Account) Env(base []string) []string {
	out := make([]string, 0, len(base)+1)
	for _, kv := range base {
		if !strings.HasPrefix(kv, configEnv+"=") {
			out = append(out, kv)
		}
	}
	if !a.Main {
		out = append(out, configEnv+"="+a.Dir)
	}
	return out
}

// Accounts — видимые аккаунты (AllAccounts без скрытых).
func Accounts(cfg Config, home string) []Account {
	var out []Account
	for _, a := range AllAccounts(cfg, home) {
		if !a.Hidden {
			out = append(out, a)
		}
	}
	return out
}

// AllAccounts — все аккаунты по порядку: основной (~/.claude), затем из настроек в их
// порядке, затем найденные папки ~/.claude-* с подпапкой sessions/ по алфавиту.
// Настройки переименовывают и скрывают (Hidden) найденные.
func AllAccounts(cfg Config, home string) []Account {
	mainDir := filepath.Join(home, ".claude")
	conf := map[string]AccountConf{}
	var order []string
	for _, c := range cfg.Accounts {
		d := expand(c.Dir, home)
		if d == "" {
			continue
		}
		if _, dup := conf[d]; !dup {
			order = append(order, d)
		}
		conf[d] = c
	}
	dirs := []string{mainDir}
	for _, d := range order {
		if d != mainDir {
			dirs = append(dirs, d)
		}
	}
	found, _ := filepath.Glob(filepath.Join(home, ".claude-*"))
	slices.Sort(found)
	for _, d := range found {
		if st, err := os.Stat(filepath.Join(d, "sessions")); err != nil || !st.IsDir() {
			continue
		}
		if !slices.Contains(dirs, d) {
			dirs = append(dirs, d)
		}
	}
	out := make([]Account, 0, len(dirs))
	for _, d := range dirs {
		c := conf[d]
		a := Account{Dir: d, Main: d == mainDir, Name: c.Name, Hidden: c.Hidden}
		if a.Name == "" && !a.Main {
			a.Name = FolderName(d)
		}
		out = append(out, a)
	}
	return out
}

// expand раскрывает ~ и делает путь абсолютным и чистым; пустой — "".
func expand(p, home string) string {
	p = strings.TrimSpace(p)
	switch {
	case p == "":
		return ""
	case p == "~":
		p = home
	case strings.HasPrefix(p, "~/"):
		p = filepath.Join(home, p[2:])
	case !filepath.IsAbs(p):
		p = filepath.Join(home, p)
	}
	return filepath.Clean(p)
}

// FolderName — имя аккаунта по папке: суффикс ~/.claude-<имя>.
func FolderName(dir string) string { return strings.TrimPrefix(filepath.Base(dir), ".claude-") }
