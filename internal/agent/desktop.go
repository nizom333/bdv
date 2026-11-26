package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

// --- Дочерние сессии Claude Desktop ---
//
// Desktop запускает из сессии дочерние (side sessions) и показывает их деревом. В
// claude agents --json этой связи нет: она только в метаданных Desktop —
// <DesktopDir>/claude-code-sessions/<аккаунт>/<организация>/local_<id>.json, где
// cliSessionId — id сессии Claude Code, а spawnedFrom.sessionId — local-id родителя.
// Формат внутренний: не прочитали — список просто плоский.

// DesktopDir — папка данных Claude Desktop; "" — Desktop на этой системе нет.
func DesktopDir(getenv func(string) string, home string) string {
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "Claude")
	case "windows":
		if a := getenv("APPDATA"); a != "" {
			return filepath.Join(a, "Claude")
		}
	}
	return ""
}

// deskMeta — нужное из метаданных одной сессии Desktop.
type deskMeta struct {
	mod         time.Time
	size        int64
	local, cli  string
	parentLocal string
}

// desktopCache — метаданные по файлам: файл читается заново, только если изменился
// (файлы по 300 КБ, а окно собирает список при каждом открытии).
type desktopCache struct {
	mu    sync.Mutex
	files map[string]deskMeta
	reads int // сколько файлов прочитано (для теста)
}

// links — cliSessionId дочерней → cliSessionId родителя.
func (d *desktopCache) links(dir string) map[string]string {
	if dir == "" {
		return nil
	}
	paths, _ := filepath.Glob(filepath.Join(dir, "claude-code-sessions", "*", "*", "local_*.json"))
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.files == nil {
		d.files = map[string]deskMeta{}
	}
	seen := map[string]bool{}
	for _, p := range paths {
		seen[p] = true
		st, err := os.Stat(p)
		if err != nil {
			continue
		}
		if m, ok := d.files[p]; ok && m.mod.Equal(st.ModTime()) && m.size == st.Size() {
			continue
		}
		d.reads++
		m, ok := readDeskMeta(p)
		if !ok {
			delete(d.files, p)
			continue
		}
		m.mod, m.size = st.ModTime(), st.Size()
		d.files[p] = m
	}
	for p := range d.files {
		if !seen[p] {
			delete(d.files, p) // сессию удалили из Desktop
		}
	}
	cliOf := map[string]string{}
	for _, m := range d.files {
		cliOf[m.local] = m.cli
	}
	out := map[string]string{}
	for _, m := range d.files {
		if parent := cliOf[m.parentLocal]; m.parentLocal != "" && parent != "" && m.cli != "" {
			out[m.cli] = parent
		}
	}
	return out
}

func readDeskMeta(p string) (deskMeta, bool) {
	b, err := os.ReadFile(p)
	if err != nil {
		return deskMeta{}, false
	}
	var v struct {
		SessionID   string `json:"sessionId"`
		CLI         string `json:"cliSessionId"`
		SpawnedFrom *struct {
			SessionID string `json:"sessionId"`
		} `json:"spawnedFrom"`
	}
	if json.Unmarshal(b, &v) != nil || v.SessionID == "" {
		return deskMeta{}, false
	}
	m := deskMeta{local: v.SessionID, cli: v.CLI}
	if v.SpawnedFrom != nil {
		m.parentLocal = v.SpawnedFrom.SessionID
	}
	return m, true
}
