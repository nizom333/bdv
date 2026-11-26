package agent

import (
	"path/filepath"
	"testing"
	"time"
)

func TestDispatchPath(t *testing.T) {
	env := map[string]string{"XDG_STATE_HOME": "/x/state"}
	if got := DispatchPath(func(k string) string { return env[k] }, "/h"); got != "/x/state/bdv/dispatch.json" {
		t.Fatalf("xdg: %s", got)
	}
	if got := DispatchPath(func(string) string { return "" }, "/h"); got != "/h/.local/state/bdv/dispatch.json" {
		t.Fatalf("default: %s", got)
	}
}

// Запись на задачу одна (последняя отправка); задачи других проектов не трогаются.
func TestDispatchRecordReplacesPerIssue(t *testing.T) {
	p := filepath.Join(t.TempDir(), "bdv", "dispatch.json")
	at := time.Date(2026, 11, 26, 19, 0, 0, 0, time.UTC)
	for _, d := range []Dispatch{
		{Project: "/p/a", Issue: "a-1", Account: "/h/.claude", SessionID: "s1", Name: "one", At: at},
		{Project: "/p/b", Issue: "a-1", Account: "/h/.claude", SessionID: "s9", Name: "other", At: at},
		{Project: "/p/a", Issue: "a-1", Account: "/h/.claude-r", ID: "d85d", Name: "two", At: at.Add(time.Minute)},
	} {
		if err := SaveDispatch(p, d); err != nil {
			t.Fatal(err)
		}
	}
	ds, err := LoadDispatches(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 2 {
		t.Fatalf("records = %+v", ds)
	}
	d, ok := FindDispatch(ds, "/p/a", "a-1")
	if !ok || d.Name != "two" || d.ID != "d85d" || d.SessionID != "" {
		t.Fatalf("found = %+v, %v", d, ok)
	}
	if _, ok := FindDispatch(ds, "/p/a", "a-2"); ok {
		t.Fatal("found a record that was never made")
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
	if _, ok := FindDispatch(ds, "/p", "x-aa"); ok {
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
