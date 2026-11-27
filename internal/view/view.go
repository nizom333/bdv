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
	"slices"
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

// ErrBroken — файл вида прочитан, но это не вид: его можно заменить.
var ErrBroken = errors.New("view: broken file")

// Load читает вид. Нет файла — ошибка с fs.ErrNotExist, битый файл — ErrBroken: в обоих
// случаях вида нет, и файл можно писать заново. Другая ошибка — файл есть, но не
// прочитался (нет доступа, занят другим bdv): затирать его нельзя.
func Load(path string) (State, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return State{}, err
	}
	var s State
	if json.Unmarshal(b, &s) != nil {
		return State{}, ErrBroken
	}
	return s, nil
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

// staleAfter — сколько ждёт вид проекта, чья папка пропала так, что это может быть
// отключённый диск, и вид, который не читается: дольше их уже не ждут. Отсчёт — от
// последнего открытия проекта (Touch) или смены вида.
const staleAfter = 90 * 24 * time.Hour

// Prune удаляет в dir битые файлы вида и файлы проектов, которых больше нет. Остальные
// файлы папки не трогает, кроме забытых временных файлов Save. Ошибки не важны:
// в худшем случае файл удалится в другой раз.
func Prune(dir string) { pruneWith(dir, defaultMounts) }

// pruneWith — Prune с каталогами томов m (тестам — свои).
func pruneWith(dir string, m mounts) {
	paths, _ := filepath.Glob(filepath.Join(dir, "*"+ext))
	for _, p := range paths {
		s, err := Load(p)
		switch {
		case errors.Is(err, ErrBroken), err == nil && s.Project == "":
			os.Remove(p)
		case err != nil:
			// Не прочитался (нет доступа, занят другим bdv) — временная помеха; если так
			// дольше staleAfter, это уже мусор.
			if stale(p) {
				os.Remove(p)
			}
		case projectGone(s.Project, p, m):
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

// stale — файл p не менялся и не открывался (Touch) дольше staleAfter.
func stale(p string) bool {
	st, err := os.Lstat(p)
	return err == nil && time.Since(st.ModTime()) > staleAfter
}

// projectGone — папки проекта точно нет. Сразу — если удалили её саму: родитель на
// месте, не пуст и не каталог томов. Иначе это может быть отключённый диск (в том числе
// за ссылкой на проект), и вид ждёт staleAfter с последнего открытия (время файла вида
// p). Другая ошибка stat (нет доступа) — не повод удалять.
func projectGone(project, p string, m mounts) bool {
	fi, err := os.Lstat(project)
	if err == nil {
		if fi.Mode()&fs.ModeSymlink == 0 {
			return false
		}
		// Ссылка на месте, а цели нет — диск за ней отключён или пропал.
		if _, err := os.Stat(project); !errors.Is(err, fs.ErrNotExist) {
			return false
		}
		return stale(p)
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if parent := filepath.Dir(project); !m.isMountDir(parent) && nonEmptyDir(parent) {
		return true
	}
	return stale(p)
}

// mounts — каталоги подключённых томов: roots — от корня (проект прямо в них — корень
// диска), userRoots — те, где тома лежат в <каталог>/<user>.
type mounts struct{ roots, userRoots []string }

// defaultMounts — каталоги томов macOS и Linux; корни дисков Windows (D:\) ловит
// isMountDir как корень.
var defaultMounts = mounts{
	roots:     []string{"/Volumes", "/mnt", "/media", "/run/media"},
	userRoots: []string{"/media", "/run/media"},
}

// isMountDir — в dir лежат тома: корень диска, каталог томов или его <user>.
func (m mounts) isMountDir(dir string) bool {
	return filepath.Dir(dir) == dir || slices.Contains(m.roots, filepath.ToSlash(dir)) ||
		slices.Contains(m.userRoots, filepath.ToSlash(filepath.Dir(dir)))
}

// nonEmptyDir — папка dir есть и в ней что-то лежит. Пустая может быть точкой
// монтирования без диска.
func nonEmptyDir(dir string) bool {
	entries, err := os.ReadDir(dir)
	return err == nil && len(entries) > 0
}

// Touch отмечает файл вида path как открытый сейчас: staleAfter для проекта на
// отключённом диске считается от последнего открытия. Нет файла — ничего.
func Touch(path string) {
	now := time.Now()
	_ = os.Chtimes(path, now, now)
}
