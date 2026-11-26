package agent

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDispatchFile(t *testing.T) {
	env := map[string]string{"XDG_STATE_HOME": "/x/state"}
	dir := DispatchDir(func(k string) string { return env[k] }, "/h")
	if dir != "/x/state/bdv/projects" {
		t.Fatalf("xdg: %s", dir)
	}
	if got := DispatchDir(func(string) string { return "" }, "/h"); got != "/h/.local/state/bdv/projects" {
		t.Fatalf("default: %s", got)
	}
	// Файл на проект: имя папки и хеш пути — у «a-b» и «a/b» разные файлы.
	a, b := DispatchFile(dir, "/p/a-b"), DispatchFile(dir, "/p/a/b")
	if a == b || filepath.Dir(a) != dir || !strings.HasPrefix(filepath.Base(a), "a-b-") || !strings.HasSuffix(a, ".json") {
		t.Fatalf("files: %s %s", a, b)
	}
	if c := DispatchFile(dir, "/p/проект"); strings.ContainsAny(filepath.Base(c), "/ проект") {
		t.Fatalf("unsafe file name: %s", c)
	}
}

// Задача — последняя отправка (запись на пару «задача — сессия»); проекты — в разных
// файлах.
func TestDispatchRecordPerProject(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "projects")
	at := time.Date(2026, 11, 26, 19, 0, 0, 0, time.UTC)
	for _, d := range []Dispatch{
		{Project: "/p/a", Issue: "a-1", Account: "/h/.claude", SessionID: "s1", Name: "one", At: at},
		{Project: "/p/b", Issue: "a-1", Account: "/h/.claude", SessionID: "s9", Name: "other", At: at},
		{Project: "/p/a", Issue: "a-1", Account: "/h/.claude-r", ID: "d85d", Name: "two", At: at.Add(time.Minute)},
	} {
		if err := SaveDispatch(DispatchFile(dir, d.Project), d); err != nil {
			t.Fatal(err)
		}
	}
	ds, err := LoadDispatches(DispatchFile(dir, "/p/a"))
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 2 {
		t.Fatalf("records = %+v", ds)
	}
	d, ok := FindDispatch(ds, "a-1")
	if !ok || d.Name != "two" || d.ID != "d85d" || d.SessionID != "" {
		t.Fatalf("found = %+v, %v", d, ok)
	}
	if _, ok := FindDispatch(ds, "a-2"); ok {
		t.Fatal("found a record that was never made")
	}
	other, _ := LoadDispatches(DispatchFile(dir, "/p/b"))
	if len(other) != 1 || other[0].Name != "other" {
		t.Fatalf("other project = %+v", other)
	}
}

// Последняя запись сессии: какую задачу в неё отправляли последней.
func TestDispatchLatestFor(t *testing.T) {
	at := time.Date(2026, 11, 26, 19, 0, 0, 0, time.UTC)
	acc := Account{Dir: "/h/.claude"}
	ds := []Dispatch{
		{Issue: "a-1", Account: acc.Dir, SessionID: "s1", At: at},
		{Issue: "a-2", Account: acc.Dir, SessionID: "s1", At: at.Add(time.Minute)},
		{Issue: "a-3", Account: acc.Dir, SessionID: "s2", At: at.Add(2 * time.Minute)},
	}
	d, ok := LatestFor(ds, Session{Account: acc, SessionID: "s1"})
	if !ok || d.Issue != "a-2" {
		t.Fatalf("latest = %+v, %v", d, ok)
	}
	if _, ok := LatestFor(ds, Session{Account: acc, SessionID: "s9"}); ok {
		t.Fatal("no record for s9")
	}
}

func TestDispatchMissingFile(t *testing.T) {
	ds, err := LoadDispatches(filepath.Join(t.TempDir(), "nope.json"))
	if err != nil || len(ds) != 0 {
		t.Fatalf("ds = %v, err = %v", ds, err)
	}
}

// Записей не больше dispatchKeep: старые уходят.
func TestDispatchKeepsNewest(t *testing.T) {
	p := filepath.Join(t.TempDir(), "dispatch.json")
	at := time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)
	for i := range dispatchKeep + 5 {
		d := Dispatch{Project: "/p", Issue: "x-" + string(rune('a'+i%26)) + string(rune('a'+i/26)), At: at.Add(time.Duration(i) * time.Minute)}
		if err := SaveDispatch(p, d); err != nil {
			t.Fatal(err)
		}
	}
	ds, _ := LoadDispatches(p)
	if len(ds) != dispatchKeep {
		t.Fatalf("records = %d", len(ds))
	}
	if _, ok := FindDispatch(ds, "x-aa"); ok {
		t.Fatal("the oldest record must be dropped")
	}
}

// Сессия записи: тот же аккаунт и тот же sessionId (интерактивная) или id (фоновая).
func TestDispatchMatches(t *testing.T) {
	acc := Account{Dir: "/h/.claude"}
	d := Dispatch{Account: "/h/.claude", SessionID: "s1"}
	if !d.Matches(Session{Account: acc, SessionID: "s1"}) {
		t.Fatal("same session")
	}
	if d.Matches(Session{Account: Account{Dir: "/h/.claude-r"}, SessionID: "s1"}) {
		t.Fatal("other account")
	}
	bg := Dispatch{Account: "/h/.claude", ID: "d85d"}
	if !bg.Matches(Session{Account: acc, ID: "d85d", SessionID: "long"}) || bg.Matches(Session{Account: acc, SessionID: "s1"}) {
		t.Fatal("background match")
	}
}

// Задача сессии — последняя, что в неё отправляли, даже если её потом отправили и
// в другую сессию: A→S1, B→S1, B→S2 — у S1 задача B, у задачи B — сессия S2.
func TestDispatchSessionAndIssueBothLatest(t *testing.T) {
	p := filepath.Join(t.TempDir(), "p.json")
	at := time.Date(2026, 11, 26, 19, 0, 0, 0, time.UTC)
	acc := Account{Dir: "/h/.claude"}
	for i, d := range []Dispatch{
		{Issue: "A", Account: acc.Dir, SessionID: "S1"},
		{Issue: "B", Account: acc.Dir, SessionID: "S1"},
		{Issue: "B", Account: acc.Dir, SessionID: "S2"},
	} {
		d.At = at.Add(time.Duration(i) * time.Minute)
		if err := SaveDispatch(p, d); err != nil {
			t.Fatal(err)
		}
	}
	ds, _ := LoadDispatches(p)
	if d, _ := LatestFor(ds, Session{Account: acc, SessionID: "S1"}); d.Issue != "B" {
		t.Fatalf("S1 task = %q", d.Issue)
	}
	if d, _ := FindDispatch(ds, "B"); d.SessionID != "S2" {
		t.Fatalf("B session = %q", d.SessionID)
	}
}
