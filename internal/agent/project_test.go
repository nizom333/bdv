package agent

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// Сессии проекта — в его корне и подпапках (worktree, вложенные пакеты), в том числе
// когда bdv открыт через символьную ссылку, а claude agents пишет настоящий путь.
func TestProjectSessions(t *testing.T) {
	real := t.TempDir()
	link := filepath.Join(t.TempDir(), "proj")
	if err := os.Symlink(real, link); err != nil {
		t.Skip("no symlinks:", err)
	}
	real, _ = filepath.EvalSymlinks(real) // на macOS /var → /private/var
	l := Listing{Sessions: []Session{
		{Name: "root", Cwd: link},
		{Name: "sub", Cwd: filepath.Join(link, "pkg")},
		{Name: "real", Cwd: filepath.Join(real, "wt")},
		{Name: "sibling", Cwd: link + "-other"},
		{Name: "elsewhere", Cwd: "/somewhere/else"},
		{Name: "nocwd"},
	}}
	var got []string
	for _, s := range NewProject(link, nil, nil).Sessions(l) {
		got = append(got, s.Name)
	}
	if want := []string{"root", "sub", "real"}; !slices.Equal(got, want) {
		t.Fatalf("mine = %q, want %q", got, want)
	}
	if mine := NewProject("", nil, nil).Sessions(l); len(mine) != 0 {
		t.Fatalf("no root: %v", mine)
	}
}

var (
	projAt     = time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	projMain   = Account{Dir: "/h/.claude", Main: true}
	projHidden = Account{Dir: "/h/.claude-work", Name: "work", Hidden: true}
)

// disp — запись отправки задачи issue в сессию (аккаунт, sessionId, id) в минуту at.
func disp(issue string, acc Account, sid, id string, at int) Dispatch {
	return Dispatch{Project: "/p", Issue: issue, Account: acc.Dir, SessionID: sid, ID: id,
		Name: issue + "-" + sid + id, At: projAt.Add(time.Duration(at) * time.Minute)}
}

// Задача → её последняя отправка; сессия → задачи, что bdv в неё отправлял.
func TestProjectDispatchJoins(t *testing.T) {
	p := NewProject("/p", []Dispatch{
		disp("a", projMain, "s1", "", 1),
		disp("b", projMain, "s1", "", 2),
		disp("a", projHidden, "", "q1", 3), // a отправлена ещё раз — в фоновую другого аккаунта
		disp("c", projMain, "s2", "", 4),
		disp("a", projMain, "s1", "", 5), // a снова в s1 — она последняя в s1
	}, []Account{projMain, projHidden})
	if d, ok := p.TaskDispatch("a"); !ok || d.SessionID != "s1" || !d.At.Equal(projAt.Add(5*time.Minute)) {
		t.Fatalf("task a: %+v %v", d, ok)
	}
	if _, ok := p.TaskDispatch("zzz"); ok {
		t.Fatal("never sent: found")
	}
	if _, ok := p.TaskDispatch(""); ok {
		t.Fatal("empty id: found")
	}
	s1 := Session{Account: projMain, SessionID: "s1"}
	if d, ok := p.LastTask(s1); !ok || d.Issue != "a" {
		t.Fatalf("last task of s1: %+v %v", d, ok)
	}
	if _, ok := p.LastTask(Session{Account: projHidden, SessionID: "s1"}); ok {
		t.Fatal("same sessionId, other account: matched")
	}
	if got := p.Tasks(s1); !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("tasks of s1 = %q", got)
	}
	if got := p.Tasks(Session{Account: projHidden, ID: "q1"}); !slices.Equal(got, []string{"a"}) {
		t.Fatalf("tasks of q1 = %q", got)
	}
}

// Закрытые сессии — из записей bdv, которых нет среди живых: последняя запись на
// сессию, новые выше. Аккаунт, который не опрашивался (скрыт) или не ответил, —
// его сессии могут быть живы: закрытыми не считаются.
func TestProjectClosed(t *testing.T) {
	projSilent := Account{Dir: "/h/.claude-c", Name: "c"}
	p := NewProject("/p", []Dispatch{
		disp("a", projMain, "s1", "", 1), // s1 жива
		disp("b", projMain, "s2", "", 2),
		disp("c", projMain, "s2", "", 6),   // s2 закрыта, последняя запись — c
		disp("d", projMain, "", "q2", 4),   // фоновая без sessionId
		disp("e", projHidden, "s3", "", 5), // скрытый аккаунт: не опрашивался
		disp("f", projSilent, "s4", "", 7), // аккаунт не ответил
	}, []Account{projMain, projHidden, projSilent})
	l := Listing{
		Sessions: []Session{{Account: projMain, SessionID: "s1"}},
		Errors:   []AccountError{{Account: projSilent}},
	}
	got := p.Closed(l, []Account{projMain, projSilent})
	if len(got) != 2 {
		t.Fatalf("closed = %+v", got)
	}
	s2, q2 := got[0], got[1]
	if s2.Last.Issue != "c" || s2.Session.SessionID != "s2" || s2.Session.Account != projMain || s2.Session.Cwd != "/p" || s2.Session.Name != "c-s2" {
		t.Fatalf("newest closed: %+v", s2)
	}
	if q2.Last.Issue != "d" || q2.Session.ID != "q2" || q2.Session.Route != (Route{Kind: Background, Target: "q2"}) {
		t.Fatalf("background closed: %+v", q2)
	}
	if s2.Session.Route != (Route{}) {
		t.Fatalf("interactive closed has a route: %+v", s2.Session.Route)
	}
}

// Аккаунт по папке — и скрытый; аккаунта больше нет — ok=false.
func TestProjectAccount(t *testing.T) {
	p := NewProject("/p", nil, []Account{projMain, projHidden})
	if a, ok := p.Account(projHidden.Dir); !ok || a != projHidden {
		t.Fatalf("hidden: %+v %v", a, ok)
	}
	if _, ok := p.Account("/h/.claude-gone"); ok {
		t.Fatal("gone: found")
	}
}

// Закрытая сессия аккаунта, которого больше нет, — с именем его папки; своя папка
// записи (подпапка проекта) сохраняется.
func TestProjectClosedGoneAccount(t *testing.T) {
	gone := Account{Dir: "/h/.claude-old"}
	d := disp("a", gone, "s9", "", 1)
	d.Cwd = "/p/wt"
	got := NewProject("/p", []Dispatch{d}, []Account{projMain}).Closed(Listing{}, []Account{gone})
	if len(got) != 1 || got[0].Session.Account != (Account{Dir: gone.Dir, Name: "old"}) || got[0].Session.Cwd != "/p/wt" {
		t.Fatalf("closed = %+v", got)
	}
}
