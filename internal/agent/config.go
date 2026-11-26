package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// DefaultCommand — шаблон команды по умолчанию.
const DefaultCommand = "/implement {id}"

// Config — настройки отправки агенту: раздел "agent" файла настроек bdv.
type Config struct {
	// Command — шаблон команды: {id}, {short}, {title}; "" — DefaultCommand.
	Command string `json:"command,omitempty"`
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
		return DefaultCommand
	}
	return c.Command
}

// Expand подставляет в шаблон полный id, короткий id и заголовок задачи.
func (c Config) Expand(id, short, title string) string {
	return strings.NewReplacer("{id}", id, "{short}", short, "{title}", title).Replace(c.Template())
}

// LoadConfig читает раздел "agent"; нет файла — пустые настройки без ошибки.
func LoadConfig(path string) (Config, error) {
	top, err := readTop(path)
	if err != nil {
		return Config{}, err
	}
	var c Config
	if raw, ok := top["agent"]; ok {
		if err := json.Unmarshal(raw, &c); err != nil {
			return Config{}, fmt.Errorf("%s: %w", path, err)
		}
	}
	return c, nil
}

// SaveConfig записывает раздел "agent", сохраняя остальные разделы файла. Битый файл
// не перезаписывается: ошибка чтения возвращается как есть.
func SaveConfig(path string, c Config) error {
	top, err := readTop(path)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	top["agent"] = raw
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
