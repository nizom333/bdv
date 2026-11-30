package agent

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/nizom333/bdv/internal/files"
)

// DefaultCommand — шаблон команды по умолчанию.
const DefaultCommand = "/implement {id}"

// DefaultSpecCommand — шаблон для эпика: эпик — спека (to-spec кладёт её в описание,
// to-tickets — тикеты его детьми), её делает /implement-spec.
const DefaultSpecCommand = "/implement-spec {id}"

// Config — настройки отправки агенту: раздел "agent" файла настроек bdv.
type Config struct {
	// Command — шаблон команды: {id}, {short}, {title}; "" — DefaultCommand.
	Command string `json:"command,omitempty"`
	// SpecCommand — шаблон для эпика; "" — DefaultSpecCommand.
	SpecCommand string `json:"spec_command,omitempty"`
	// QueueCommand — шаблон задачи очереди; "" — DefaultQueueCommand (queue.go).
	QueueCommand string `json:"queue_command,omitempty"`
	// NoProgress — не давать новой сессии задачи правило прогресса (ProgressPrompt);
	// по умолчанию правило даётся.
	NoProgress bool `json:"no_progress,omitempty"`
	// LastAccount — папка аккаунта последней новой сессии (клавиша A).
	LastAccount string        `json:"last_account,omitempty"`
	Accounts    []AccountConf `json:"accounts,omitempty"`
}

// AccountConf — аккаунт в настройках: переименование, скрытие или папка вне ~/.claude-*.
type AccountConf struct {
	Name   string `json:"name,omitempty"`
	Dir    string `json:"dir"`
	Hidden bool   `json:"hidden,omitempty"`
}

// Template — шаблон команды с умолчанием.
func (c Config) Template() string {
	if strings.TrimSpace(c.Command) == "" {
		return DefaultTemplate(false)
	}
	return c.Command
}

// SpecTemplate — шаблон для эпика с умолчанием.
func (c Config) SpecTemplate() string {
	if strings.TrimSpace(c.SpecCommand) == "" {
		return DefaultTemplate(true)
	}
	return c.SpecCommand
}

// DefaultTemplate — шаблон bdv по умолчанию: для эпика (spec) — DefaultSpecCommand.
func DefaultTemplate(spec bool) string {
	if spec {
		return DefaultSpecCommand
	}
	return DefaultCommand
}

// Expand подставляет в шаблон полный id, короткий id и заголовок задачи.
func (c Config) Expand(id, short, title string) string {
	return strings.NewReplacer("{id}", id, "{short}", short, "{title}", title).Replace(c.Template())
}

// LoadConfig читает раздел "agent" файла настроек bdv (files.ConfigPath); нет файла —
// пустые настройки без ошибки.
func LoadConfig(path string) (Config, error) {
	var c Config
	if err := files.LoadSection(path, "agent", &c); err != nil {
		return Config{}, err
	}
	return c, nil
}

// SaveConfig записывает раздел "agent", сохраняя остальные разделы файла.
func SaveConfig(path string, c Config) error { return files.SaveSection(path, "agent", c) }

// SetAccount — настройки с именем и скрытием аккаунта папки dir. Запись этой папки
// (в том числе через ~) обновляется, иначе добавляется. Пустое имя — имя по папке.
func (c Config) SetAccount(home, dir, name string, hidden bool) Config {
	accs := slices.Clone(c.Accounts)
	for i, a := range accs {
		if expand(a.Dir, home) == filepath.Clean(dir) {
			accs[i].Name, accs[i].Hidden = name, hidden
			c.Accounts = accs
			return c
		}
	}
	c.Accounts = append(accs, AccountConf{Name: name, Dir: dir, Hidden: hidden})
	return c
}
