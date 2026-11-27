package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Очередь живёт в файле проекта рядом с записями отправок: записать, прочитать, удалить.
func TestQueueFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	env := map[string]string{"XDG_STATE_HOME": dir, "XDG_CONFIG_HOME": dir}
	h := NewHub(func(k string) string { return env[k] }, dir)
	if q, err := h.Queue("/p/app"); q != nil || err != nil {
		t.Fatalf("empty: %v %v", q, err)
	}
	q := &Queue{Project: "/p/app", Kind: "group", Target: "rel", State: QueueRunning, Current: "a",
		Started: time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC), Done: []string{"x"}}
	if err := h.SaveQueue(q); err != nil {
		t.Fatal(err)
	}
	got, err := h.Queue("/p/app")
	if err != nil || got.Target != "rel" || got.Current != "a" || len(got.Done) != 1 {
		t.Fatalf("got %+v %v", got, err)
	}
	p := QueueFile(filepath.Join(dir, "bdv", "projects"), "/p/app")
	if !strings.HasSuffix(p, ".queue.json") || p == DispatchFile(filepath.Join(dir, "bdv", "projects"), "/p/app") {
		t.Fatalf("path %s", p)
	}
	if err := h.ClearQueue("/p/app"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("file left: %v", err)
	}
	if err := h.ClearQueue("/p/app"); err != nil {
		t.Fatalf("second clear: %v", err)
	}
}

// Шаблон очереди по умолчанию просит закрыть задачу: иначе очередь не пойдёт дальше.
func TestQueueTemplateDefault(t *testing.T) {
	if got := (Config{}).QueueTemplate(); !strings.Contains(got, "bd close {id}") {
		t.Fatalf("default %q", got)
	}
	if got := (Config{QueueCommand: "/go {id}"}).QueueTemplate(); got != "/go {id}" {
		t.Fatalf("custom %q", got)
	}
}

// Фоновая сессия в state blocked ждёт человека.
func TestListBlocked(t *testing.T) {
	f := newFakeRun()
	f.out["claude agents --json"] = `[{"pid":0,"cwd":"/p","kind":"background","id":"q1","name":"n","state":"blocked"}]`
	l := newService(f).List(t.Context(), []Account{mainAcc})
	if len(l.Sessions) != 1 || !l.Sessions[0].Blocked || l.Sessions[0].Busy {
		t.Fatalf("sessions = %+v", l.Sessions)
	}
}

func TestAliveSelf(t *testing.T) {
	if !Alive(os.Getpid()) || Alive(0) {
		t.Fatal("alive")
	}
}
