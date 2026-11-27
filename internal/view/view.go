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

// staleAfter — сколько ждёт вид проекта, чья папка пропала так, что это может быть
// отключённый диск: дольше его уже не ждут. Отсчёт — от последнего открытия проекта
// (Touch) или смены вида.
const staleAfter = 90 * 24 * time.Hour

// Prune удаляет в dir битые файлы вида и файлы проектов, которых больше нет. Остальные
// файлы папки не трогает, кроме забытых временных файлов Save. Ошибки не важны:
// в худшем случае файл удалится в другой раз.
func Prune(dir string) {
	paths, _ := filepath.Glob(filepath.Join(dir, "*"+ext))
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			// Нет доступа или файл занят (Windows, другой bdv пишет): не повод удалять.
			continue
		}
		var s State
		if json.Unmarshal(b, &s) != nil || s.Project == "" || projectGone(s.Project, p) {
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

// projectGone — папки проекта точно нет. Сразу — если удалили её саму: родитель на
// месте, не пуст и не каталог томов. Иначе это может быть отключённый диск, и вид ждёт
// staleAfter с последнего открытия (время файла вида p). Другая ошибка stat (нет
// доступа) — не повод удалять.
func projectGone(project, p string) bool {
	// Lstat: ссылка на проект на отключённом диске — сама на месте, проект не удалён.
	if _, err := os.Lstat(project); !errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if parentHolds(filepath.Dir(project)) {
		return true
	}
	st, err := os.Stat(p)
	return err == nil && time.Since(st.ModTime()) > staleAfter
}

// mountRoots — каталоги подключённых томов от корня: проект прямо в них — корень
// диска. userMountRoots — то же, но тома лежат в <каталог>/<user>. Переменные — для тестов.
var (
	mountRoots     = []string{"/Volumes", "/mnt", "/media", "/run/media"}
	userMountRoots = []string{"/media", "/run/media"}
)

// parentHolds — папка parent есть, в ней что-то лежит, и она не каталог томов
// (mountRoots, /media/<user>, /run/media/<user>) и не корень диска: значит, проект
// из неё удалили, а не отключили. Пустая папка — может быть точкой монтирования без
// диска.
func parentHolds(parent string) bool {
	if filepath.Dir(parent) == parent || slices.Contains(mountRoots, parent) ||
		slices.Contains(userMountRoots, filepath.Dir(parent)) {
		return false
	}
	entries, err := os.ReadDir(parent)
	return err == nil && len(entries) > 0
}

// Touch отмечает файл вида path как открытый сейчас: staleAfter для проекта на
// отключённом диске считается от последнего открытия. Нет файла — ничего.
func Touch(path string) {
	now := time.Now()
	_ = os.Chtimes(path, now, now)
}
