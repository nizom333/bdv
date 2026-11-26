package agent

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// desktopFile пишет метаданные сессии Claude Desktop: local — её id в Desktop, cli — id
// сессии Claude Code, parent — local родителя ("" — без родителя).
func desktopFile(t *testing.T, dir, local, cli, parent string) {
	t.Helper()
	p := filepath.Join(dir, "claude-code-sessions", "acc", "org", "local_"+local+".json")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	spawned := ""
	if parent != "" {
		spawned = `,"spawnedFrom":{"sessionId":"local_` + parent + `","title":"x"}`
	}
	body := `{"sessionId":"local_` + local + `","cliSessionId":"` + cli + `","enabledMcpTools":{"a":true}` + spawned + `}`
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Дочерние сессии Claude Desktop: родитель — по spawnedFrom в метаданных Desktop
// (в claude agents этой связи нет).
func TestListDesktopParents(t *testing.T) {
	dir := t.TempDir()
	desktopFile(t, dir, "p", "cli-parent", "")
	desktopFile(t, dir, "c1", "cli-child", "p")
	desktopFile(t, dir, "c2", "cli-orphan", "gone") // родителя нет — без связи
	f := newFakeRun()
	f.out["claude agents --json"] = `[
 {"pid":101,"cwd":"/p","kind":"interactive","sessionId":"cli-parent","name":"orchestrator","status":"idle"},
 {"pid":102,"cwd":"/p","kind":"interactive","sessionId":"cli-child","name":"security","status":"busy"},
 {"pid":103,"cwd":"/p","kind":"interactive","sessionId":"cli-orphan","name":"orphan","status":"idle"}]`
	s := newService(f)
	s.DesktopDir = dir
	got := map[string]string{}
	for _, x := range s.List(context.Background(), []Account{mainAcc}).Sessions {
		got[x.Name] = x.Parent
	}
	if got["security"] != "cli-parent" || got["orchestrator"] != "" || got["orphan"] != "" {
		t.Fatalf("parents = %v", got)
	}
}

// Метаданные читаются заново, только когда файл изменился.
func TestDesktopLinksCachedByModTime(t *testing.T) {
	dir := t.TempDir()
	desktopFile(t, dir, "p", "cli-parent", "")
	desktopFile(t, dir, "c1", "cli-child", "p")
	var d desktopCache
	if l := d.links(dir); l["cli-child"] != "cli-parent" {
		t.Fatalf("links = %v", l)
	}
	if d.reads != 2 {
		t.Fatalf("reads = %d", d.reads)
	}
	d.links(dir)
	if d.reads != 2 {
		t.Fatalf("unchanged files re-read: %d", d.reads)
	}
	desktopFile(t, dir, "c1", "cli-child", "")
	p := filepath.Join(dir, "claude-code-sessions", "acc", "org", "local_c1.json")
	future := time.Now().Add(time.Minute)
	if err := os.Chtimes(p, future, future); err != nil {
		t.Fatal(err)
	}
	if l := d.links(dir); l["cli-child"] != "" || d.reads != 3 {
		t.Fatalf("after change: links = %v, reads = %d", l, d.reads)
	}
}
