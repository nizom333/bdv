// Package view — вид bdv в проекте между запусками: фильтры и активная вкладка.
//
// Это состояние, а не настройка: файл свой у каждого проекта и лежит рядом с записями
// отправок (agent.DispatchDir), вне репозитория. bdv разных проектов не пишут один файл,
// а файлы проектов, которых больше нет на диске, убирает Prune.
package view

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/nizom333/bdv/internal/agent"
)

// State — вид проекта Project. Поиск не хранится: он на один раз.
type State struct {
	Project string `json:"project"`
	// Tab — активная вкладка (app.Model.Tab): "tasks", "specs", …
	Tab string `json:"tab,omitempty"`
	// Hidden — скрытые статусы (окно f); closed скрывает ShowClosed.
	Hidden          []string `json:"hidden_statuses,omitempty"`
	ShowClosed      bool     `json:"show_closed"`
	ShowEvents      bool     `json:"show_events"`
	GroupByPriority bool     `json:"group_by_priority"`
	ReadyOnly       bool     `json:"ready_only"`
}

// ext — окончание имени файла вида: по нему Prune отличает свои файлы от чужих.
const ext = ".view.json"

// File — файл вида проекта project в папке dir (agent.ProjectFile).
func File(dir, project string) string {
	return agent.ProjectFile(dir, project, ext)
}

// Load читает вид; нет файла или он битый — ok=false: bdv откроется с видом по умолчанию.
func Load(path string) (State, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return State{}, false
	}
	var s State
	if json.Unmarshal(b, &s) != nil {
		return State{}, false
	}
	return s, true
}

// Save записывает вид через свой временный файл: два bdv одного проекта не пишут
// в один временный файл, а файл не бывает записан наполовину.
func Save(path string, s State) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".view-*.json")
	if err != nil {
		return err
	}
	_, werr := f.Write(append(b, '\n'))
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Rename(f.Name(), path)
	}
	if werr != nil {
		os.Remove(f.Name())
	}
	return werr
}

// staleAfter — сколько ждёт вид проекта, чья папка пропала вместе с родителем
// (отключённый диск или удалённое дерево): дольше его уже не ждут.
const staleAfter = 90 * 24 * time.Hour

// Prune удаляет в dir битые файлы вида и файлы проектов, которых больше нет. Остальные
// файлы папки не трогает, кроме забытых временных файлов Save. Ошибки не важны:
// в худшем случае файл удалится в другой раз.
func Prune(dir string) {
	paths, _ := filepath.Glob(filepath.Join(dir, "*"+ext))
	for _, p := range paths {
		if s, ok := Load(p); !ok || s.Project == "" || projectGone(s.Project, p) {
			os.Remove(p)
		}
	}
	// Временные файлы Save, оставшиеся после падения bdv посреди записи: свежий может
	// писать другой bdv прямо сейчас.
	tmps, _ := filepath.Glob(filepath.Join(dir, ".view-*.json"))
	for _, p := range tmps {
		if st, err := os.Stat(p); err == nil && time.Since(st.ModTime()) > time.Hour {
			os.Remove(p)
		}
	}
}

// projectGone — папки проекта точно нет: удалили её саму (родитель на месте) или её
// нет вместе с родителем дольше staleAfter (файл вида p с тех пор не менялся). Пока
// родителя нет недавно, это может быть отключённый диск: вид остаётся. Другая ошибка
// stat (нет доступа) — не повод удалять.
func projectGone(project, p string) bool {
	if _, err := os.Stat(project); !errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if _, err := os.Stat(filepath.Dir(project)); err == nil {
		return true
	}
	st, err := os.Stat(p)
	return err == nil && time.Since(st.ModTime()) > staleAfter
}
