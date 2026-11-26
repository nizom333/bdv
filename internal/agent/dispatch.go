package agent

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// Dispatch — куда bdv отправил задачу (или где запустил для неё сессию). bdv задачу
// в bd не меняет, поэтому помнит это сам: карточка показывает сессию задачи.
type Dispatch struct {
	Project   string    `json:"project"` // корень проекта
	Issue     string    `json:"issue"`
	Account   string    `json:"account"`              // папка аккаунта
	SessionID string    `json:"session_id,omitempty"` // интерактивная сессия
	ID        string    `json:"id,omitempty"`         // фоновая (claude --bg)
	Name      string    `json:"name"`
	At        time.Time `json:"at"`
}

// dispatchKeep — сколько записей хранится: старые уходят.
const dispatchKeep = 300

// DispatchPath — $XDG_STATE_HOME/bdv/dispatch.json, иначе ~/.local/state/bdv/dispatch.json:
// это состояние, а не настройка.
func DispatchPath(getenv func(string) string, home string) string {
	base := getenv("XDG_STATE_HOME")
	if base == "" {
		base = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(base, "bdv", "dispatch.json")
}

// LoadDispatches читает записи; нет файла — пусто без ошибки.
func LoadDispatches(path string) ([]Dispatch, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var ds []Dispatch
	if err := json.Unmarshal(b, &ds); err != nil {
		return nil, err
	}
	return ds, nil
}

// SaveDispatch добавляет запись d вместо прежней записи той же задачи проекта. Битый
// файл заменяется: в нём только память bdv об отправках.
func SaveDispatch(path string, d Dispatch) error {
	ds, _ := LoadDispatches(path)
	ds = slices.DeleteFunc(ds, func(x Dispatch) bool { return x.Project == d.Project && x.Issue == d.Issue })
	ds = append(ds, d)
	slices.SortStableFunc(ds, func(a, b Dispatch) int { return a.At.Compare(b.At) })
	if len(ds) > dispatchKeep {
		ds = ds[len(ds)-dispatchKeep:]
	}
	b, err := json.MarshalIndent(ds, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	// Свой временный файл: два bdv не пишут в один и тот же.
	f, err := os.CreateTemp(filepath.Dir(path), ".dispatch-*.json")
	if err != nil {
		return err
	}
	_, werr := f.Write(append(b, '\n'))
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		os.Remove(f.Name())
		return werr
	}
	if err := os.Rename(f.Name(), path); err != nil {
		os.Remove(f.Name())
		return err
	}
	return nil
}

// FindDispatch — запись задачи issue проекта project.
func FindDispatch(ds []Dispatch, project, issue string) (Dispatch, bool) {
	for i := len(ds) - 1; i >= 0; i-- {
		if ds[i].Project == project && ds[i].Issue == issue {
			return ds[i], true
		}
	}
	return Dispatch{}, false
}

// Matches — s та самая сессия записи: тот же аккаунт и sessionId, у фоновой — id.
func (d Dispatch) Matches(s Session) bool {
	if s.Account.Dir != d.Account {
		return false
	}
	if d.ID != "" {
		return s.ID == d.ID
	}
	return d.SessionID != "" && s.SessionID == d.SessionID
}

// DispatchOf — запись отправки в сессию s задачи issue проекта project.
func DispatchOf(project, issue string, s Session, at time.Time) Dispatch {
	return Dispatch{Project: project, Issue: issue, Account: s.Account.Dir, SessionID: s.SessionID,
		ID: s.ID, Name: s.Name, At: at}
}
