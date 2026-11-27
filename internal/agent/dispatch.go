package agent

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"slices"
	"time"

	"github.com/nizom333/bdv/internal/files"
)

// Dispatch — куда bdv отправил задачу (или где запустил для неё сессию). bdv задачу
// в bd не меняет, поэтому помнит это сам: карточка показывает сессию задачи.
type Dispatch struct {
	Project   string `json:"project"` // корень проекта
	Issue     string `json:"issue"`
	Account   string `json:"account"`              // папка аккаунта
	SessionID string `json:"session_id,omitempty"` // интерактивная сессия
	ID        string `json:"id,omitempty"`         // фоновая (claude --bg)
	Name      string `json:"name"`
	// Cwd — папка сессии: claude --resume ищет сессию по папке, а она бывает подпапкой.
	Cwd string    `json:"cwd,omitempty"`
	At  time.Time `json:"at"`
}

// dispatchKeep — сколько записей хранится: старые уходят.
const dispatchKeep = 300

// DispatchFile — файл записей отправок проекта.
// Папка — files.StateDir.
func DispatchFile(dir, project string) string { return files.ProjectFile(dir, project, ".json") }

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

// SaveDispatch добавляет в файл проекта запись d вместо прежней записи той же пары
// «задача — сессия». Пара, а не задача: у сессии остаётся её последняя задача, даже
// если задачу потом отправили в другую сессию (FindDispatch и LatestFor берут самую
// новую запись). Битый файл заменяется: в нём только память bdv об отправках.
func SaveDispatch(path string, d Dispatch) error {
	ds, _ := LoadDispatches(path)
	ds = slices.DeleteFunc(ds, func(x Dispatch) bool {
		return x.Issue == d.Issue && x.Account == d.Account && x.SessionID == d.SessionID && x.ID == d.ID
	})
	ds = append(ds, d)
	slices.SortStableFunc(ds, func(a, b Dispatch) int { return a.At.Compare(b.At) })
	if len(ds) > dispatchKeep {
		ds = ds[len(ds)-dispatchKeep:]
	}
	return writeDispatches(path, ds)
}

// writeDispatches записывает записи в файл через свой временный файл.
func writeDispatches(path string, ds []Dispatch) error {
	b, err := json.MarshalIndent(ds, "", "  ")
	if err != nil {
		return err
	}
	return files.WriteAtomic(path, append(b, '\n'), ".dispatch-*.json")
}

// FindDispatch — запись задачи issue (записи одного проекта).
func FindDispatch(ds []Dispatch, issue string) (Dispatch, bool) {
	for i := len(ds) - 1; i >= 0; i-- {
		if ds[i].Issue == issue {
			return ds[i], true
		}
	}
	return Dispatch{}, false
}

// LatestFor — последняя запись сессии s: какую задачу в неё отправили последней.
func LatestFor(ds []Dispatch, s Session) (Dispatch, bool) {
	var best Dispatch
	ok := false
	for _, d := range ds {
		if d.Matches(s) && (!ok || !d.At.Before(best.At)) {
			best, ok = d, true
		}
	}
	return best, ok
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
		ID: s.ID, Name: s.Name, Cwd: s.Cwd, At: at}
}
