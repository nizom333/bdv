package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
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

// ConfigPath — файл настроек bdv: $XDG_CONFIG_HOME/bdv/config.json, иначе
// ~/.config/bdv/config.json (и на macOS: так привычнее для консольных программ).
func ConfigPath(getenv func(string) string, home string) string {
	base := getenv("XDG_CONFIG_HOME")
	if base == "" {
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "bdv", "config.json")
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

// LoadConfig читает раздел "agent"; нет файла — пустые настройки без ошибки.
func LoadConfig(path string) (Config, error) {
	var c Config
	if err := LoadSection(path, "agent", &c); err != nil {
		return Config{}, err
	}
	return c, nil
}

// SaveConfig записывает раздел "agent", сохраняя остальные разделы файла.
func SaveConfig(path string, c Config) error { return SaveSection(path, "agent", c) }

// LoadSection читает раздел name файла настроек bdv (config.json: "agent", "keys") в v;
// нет файла или раздела — v не меняется, без ошибки.
func LoadSection(path, name string, v any) error {
	top, err := readTop(path)
	if err != nil {
		return err
	}
	if raw, ok := top[name]; ok {
		if err := json.Unmarshal(raw, v); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	}
	return nil
}

// SaveSection записывает раздел name, сохраняя остальные разделы файла. Битый файл
// не перезаписывается: ошибка чтения возвращается как есть.
func SaveSection(path, name string, v any) error {
	top, err := readTop(path)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	top[name] = raw
	b, err := json.MarshalIndent(top, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	// Через временный файл: прерванная запись не оставит полфайла.
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// readTop читает файл как объект разделов; нет файла — пустой объект.
func readTop(path string) (map[string]json.RawMessage, error) {
	top := map[string]json.RawMessage{}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return top, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &top); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return top, nil
}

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
