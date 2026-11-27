package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nizom333/bdv/internal/tree"
)

// Очередь — задачи группы или эпика по одной, каждая в новой фоновой сессии: следующая
// запускается, когда bd закрыл предыдущую и её сессия больше не работает. Решает, что
// делать, движок internal/queue, ведёт её bdv (app/queue.go); здесь — её состояние в
// файле проекта рядом с записями отправок, чтобы перезапуск bdv мог её продолжить.

// DefaultQueueCommand — шаблон команды задачи очереди: сессия сама делает ревью и
// закрывает задачу, иначе очередь не пойдёт дальше.
const DefaultQueueCommand = "/implement {id} — when done: code review, commit, then bd close {id}"

// QueueTemplate — шаблон очереди с умолчанием.
func (c Config) QueueTemplate() string {
	if strings.TrimSpace(c.QueueCommand) == "" {
		return DefaultQueueCommand
	}
	return c.QueueCommand
}

// Состояния очереди.
const (
	QueueRunning = "running"
	QueuePaused  = "paused"
)

// Причины паузы (Queue.Reason).
const (
	PauseUser         = "user"          // пауза по клавише
	PauseBdvClosed    = "bdv_closed"    // bdv закрыли, пока очередь шла
	PauseSessionEnded = "session_ended" // сессия закончила, а задача открыта
	PauseNoReady      = "no_ready"      // открытые задачи есть, но все ждут блокеров
	PauseLaunchFailed = "launch_failed" // claude --bg не запустился: Detail — ошибка
	PauseTargetGone   = "target_gone"   // группы или эпика больше нет
)

// Queue — очередь проекта; одна на проект.
type Queue struct {
	Project string       `json:"project"`
	Kind    tree.SetKind `json:"kind"`
	Target  string       `json:"target"`  // имя группы или ID эпика
	Command string       `json:"command"` // шаблон команды задачи ({id}, {short}, {title})
	Account string       `json:"account"` // папка аккаунта новых сессий
	State   string       `json:"state"`
	Reason  string       `json:"reason,omitempty"`
	Detail  string       `json:"detail,omitempty"`
	// Текущая задача и её фоновая сессия; Since — когда запущена.
	Current string    `json:"current,omitempty"`
	ID      string    `json:"id,omitempty"`
	Name    string    `json:"name,omitempty"`
	Since   time.Time `json:"since,omitzero"`
	Done    []string  `json:"done,omitempty"` // задачи, закрытые за время очереди
	Started time.Time `json:"started"`
	// PID — bdv, который ведёт очередь: другой bdv того же проекта только показывает её.
	PID int `json:"pid,omitempty"`
}

// QueueFile — файл очереди проекта: рядом с файлом записей отправок.
func QueueFile(dir, project string) string {
	return strings.TrimSuffix(DispatchFile(dir, project), ".json") + ".queue.json"
}

// LoadQueue читает очередь; нет файла — nil без ошибки.
func LoadQueue(path string) (*Queue, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var q Queue
	if err := json.Unmarshal(b, &q); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &q, nil
}

// SaveQueue записывает очередь через временный файл.
func SaveQueue(path string, q *Queue) error {
	b, err := json.MarshalIndent(q, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// RemoveQueue удаляет файл очереди; нет файла — не ошибка.
func RemoveQueue(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Queue — очередь проекта project; nil — нет. Читается с диска каждый раз: её ведёт,
// возможно, другой bdv того же проекта.
func (h *Hub) Queue(project string) (*Queue, error) {
	return LoadQueue(QueueFile(h.dispDir, project))
}

// SaveQueue записывает очередь её проекта.
func (h *Hub) SaveQueue(q *Queue) error { return SaveQueue(QueueFile(h.dispDir, q.Project), q) }

// ClearQueue удаляет очередь проекта project.
func (h *Hub) ClearQueue(project string) error { return RemoveQueue(QueueFile(h.dispDir, project)) }

// Alive — процесс pid жив (для Queue.PID); pid ≤ 0 — нет.
func Alive(pid int) bool { return pid > 0 && alive(pid) }
