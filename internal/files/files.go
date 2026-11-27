// Package files — файлы bdv на диске: настройки (~/.config/bdv/config.json по разделам)
// и состояние проектов (~/.local/state/bdv/projects), и как их писать.
//
// Пишут сюда несколько bdv сразу (по одному на проект, а то и два в одном), поэтому:
// запись — целиком через свой временный файл и rename (файл не бывает записан
// наполовину, а два bdv не пишут в один временный файл), а раздел config.json
// меняется под блокировкой (чтение, правка и запись одного bdv не перемешиваются
// с чужими, и раздел, записанный другим bdv, не теряется).
package files

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// ConfigPath — файл настроек bdv: $XDG_CONFIG_HOME/bdv/config.json, иначе
// ~/.config/bdv/config.json (и на macOS: так привычнее для консольных программ).
func ConfigPath(getenv func(string) string, home string) string {
	base := getenv("XDG_CONFIG_HOME")
	if base == "" {
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "bdv", "config.json")
}

// StateDir — папка состояния проектов: $XDG_STATE_HOME/bdv/projects, иначе
// ~/.local/state/bdv/projects. Это состояние, а не настройка, и не часть репозитория:
// в .beads (её коммитят) id сессий и пути этой машины не нужны.
func StateDir(getenv func(string) string, home string) string {
	base := getenv("XDG_STATE_HOME")
	if base == "" {
		base = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(base, "bdv", "projects")
}

// unsafeName — символы, недопустимые в имени файла проекта.
var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// ProjectFile — файл состояния проекта в dir: свой у каждого проекта, поэтому bdv в
// разных проектах не пишут один файл. Имя — папка проекта и хеш пути (у «a-b» и «a/b»
// разные), затем ext — своё у каждого вида файла: ".json" — записи отправок,
// ".queue.json" — очередь, ".view.json" — вид (internal/view).
func ProjectFile(dir, project, ext string) string {
	sum := sha1.Sum([]byte(filepath.Clean(project)))
	name := strings.Trim(unsafeName.ReplaceAllString(filepath.Base(project), "-"), "-")
	if name == "" {
		name = "project"
	}
	return filepath.Join(dir, name+"-"+hex.EncodeToString(sum[:4])+ext)
}

// WriteAtomic записывает data в path через свой временный файл в той же папке
// (.<имя>-<случайное>.tmp) и rename; папки создаются. При ошибке временный файл
// удаляется; забытые упавшим bdv убирает RemoveStaleTemps. Файл — только владельцу
// (0600, как у os.CreateTemp): в записях отправок id сессий и пути проектов.
func WriteAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+"-*"+tmpExt)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}

// tmpExt — окончание временных файлов WriteAtomic: у настоящих файлов bdv его нет,
// поэтому RemoveStaleTemps не спутает с временным файл проекта с точкой в имени.
const tmpExt = ".tmp"

// staleTemp — временный файл старше этого забыт упавшим bdv: запись длится миллисекунды.
const staleTemp = time.Hour

// RemoveStaleTemps удаляет в dir временные файлы WriteAtomic старше staleTemp; свежие
// может писать другой bdv прямо сейчас. Ошибки не важны: удалится в другой раз.
func RemoveStaleTemps(dir string) {
	paths, _ := filepath.Glob(filepath.Join(dir, ".*-*"+tmpExt))
	for _, p := range paths {
		if st, err := os.Lstat(p); err == nil && st.Mode().IsRegular() && time.Since(st.ModTime()) > staleTemp {
			os.Remove(p)
		}
	}
}

// LoadSection читает раздел name файла настроек path (config.json: "agent", "keys") в v;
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
// не перезаписывается: ошибка чтения возвращается как есть. Файл занят другим bdv
// дольше lockWait — ErrLocked.
func SaveSection(path, name string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	unlock, err := lock(path)
	if err != nil {
		return err
	}
	defer unlock()
	top, err := readTop(path)
	if err != nil {
		return err
	}
	top[name] = raw
	b, err := json.MarshalIndent(top, "", "  ")
	if err != nil {
		return err
	}
	return WriteAtomic(path, append(b, '\n'))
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

// ErrLocked — файл настроек занят другим bdv дольше lockWait.
var ErrLocked = errors.New("files: config is locked by another bdv")

// lockWait — сколько ждать чужую блокировку: запись идёт из обработки клавиши, и
// дольше экран ждать не должен. lockStale — блокировка старше этого осталась от
// упавшего bdv (запись раздела длится миллисекунды) и снимается.
var (
	lockWait  = time.Second
	lockStale = 10 * time.Second
)

// lock берёт блокировку файла path: создаёт path+".lock" с O_EXCL — так работает и на
// Windows, где flock нет. Занята — повтор каждые 10 мс до lockWait.
func lock(path string) (unlock func(), err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	lp := path + ".lock"
	deadline := time.Now().Add(lockWait)
	for {
		f, err := os.OpenFile(lp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			f.Close()
			return func() { os.Remove(lp) }, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
		if st, err := os.Stat(lp); err == nil && time.Since(st.ModTime()) > lockStale {
			// Два bdv, снимающих одну зависшую блокировку, могут разминуться (второй
			// удалит уже новую блокировку первого): для этого нужны и упавший bdv,
			// и два сохранения в одни миллисекунды — терпимо для файла настроек.
			// Не удалилась (нет прав, держит другая программа) — ждём, как занятую.
			if os.Remove(lp) == nil {
				continue
			}
		}
		if time.Now().After(deadline) {
			return nil, ErrLocked
		}
		time.Sleep(10 * time.Millisecond)
	}
}
