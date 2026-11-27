package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/nizom333/bdv/internal/i18n"
)

func runL(f *fakeGroups, args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := runList(args, f, &out, &errb, i18n.For(i18n.EN))
	return code, out.String(), errb.String()
}

// listIDs — ID из вывода bdv list --json.
func listIDs(t *testing.T, out string) []string {
	t.Helper()
	var got []listJSON
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("json: %v\n%s", err, out)
	}
	ids := []string{}
	for _, g := range got {
		ids = append(ids, g.ID)
	}
	return ids
}

// Без флагов — все незакрытые задачи в порядке дерева; --all — и закрытые.
func TestListAllAndClosed(t *testing.T) {
	code, out, errs := runL(groupFake(), "--json")
	if code != 0 {
		t.Fatalf("code %d err %q", code, errs)
	}
	if got := strings.Join(listIDs(t, out), " "); got != "bdv-10 bdv-11 bdv-2 bdv-3" {
		t.Fatalf("ids = %s", got)
	}
	_, out, _ = runL(groupFake(), "--all", "--json")
	if got := strings.Join(listIDs(t, out), " "); got != "bdv-10 bdv-11 bdv-2 bdv-3 bdv-1" {
		t.Fatalf("--all ids = %s", got)
	}
}

// --group — задачи групп (любой из перечисленных), --no-group — задачи без группы.
func TestListGroupFilters(t *testing.T) {
	f := groupFake()
	f.issues[2].Labels = []string{"group:ui"}
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"--group", "rel", "--all"}, "bdv-2 bdv-1"},
		{[]string{"--group=rel,ui"}, "bdv-2 bdv-3"},
		{[]string{"-g", "ui", "-g", "rel"}, "bdv-2 bdv-3"},
		{[]string{"--no-group"}, "bdv-10 bdv-11"},
		{[]string{"--epic", "10"}, "bdv-11"},
		{[]string{"--type", "epic"}, "bdv-10"},
		{[]string{"--status", "closed"}, "bdv-1"},
		{[]string{"-q", "экр"}, "bdv-3"},
	}
	for _, c := range cases {
		code, out, errs := runL(f, append(c.args, "--json")...)
		if code != 0 {
			t.Errorf("%v: code %d err %q", c.args, code, errs)
			continue
		}
		if got := strings.Join(listIDs(t, out), " "); got != c.want {
			t.Errorf("%v: ids = %s, want %s", c.args, got, c.want)
		}
	}
}

// JSON несёт группы, готовность и открытые блокеры — агенту не нужен второй вызов;
// --ready оставляет открытые задачи без открытых блокеров.
func TestListJSONReady(t *testing.T) {
	f := groupFake()
	f.issues[0].Status = "open" // bdv-1 снова открыт: bdv-2 ждёт его
	_, out, _ := runL(f, "--group", "rel", "--json")
	var got []listJSON
	if err := json.Unmarshal([]byte(out), &got); err != nil || len(got) != 2 {
		t.Fatalf("json %v: %s", err, out)
	}
	if g := got[0]; g.ID != "bdv-1" || !g.Ready || g.Type != "task" || strings.Join(g.Groups, ",") != "rel" {
		t.Fatalf("got[0] %+v", g)
	}
	if g := got[1]; g.ID != "bdv-2" || g.Ready || strings.Join(g.Waits, ",") != "bdv-1" {
		t.Fatalf("got[1] %+v", g)
	}
	_, out, _ = runL(f, "--ready", "--json")
	if ids := strings.Join(listIDs(t, out), " "); ids != "bdv-1 bdv-10 bdv-11 bdv-3" {
		t.Fatalf("--ready ids = %s", ids)
	}
}

// Текст: статус, приоритет, ID, заголовок и группы; пусто — подсказка, код 0.
func TestListText(t *testing.T) {
	_, out, _ := runL(groupFake(), "--group", "rel")
	if !strings.Contains(out, "bdv-2") || !strings.Contains(out, "API") || !strings.Contains(out, "# rel") {
		t.Fatalf("out = %q", out)
	}
	code, out, _ := runL(groupFake(), "--group", "нет")
	if code != 0 || !strings.Contains(out, "no tasks") {
		t.Fatalf("code %d out %q", code, out)
	}
}

// Неверные аргументы — код 2 с подсказкой; --help — справка на stdout, код 0.
func TestListUsage(t *testing.T) {
	for _, args := range [][]string{{"x"}, {"--group"}, {"--bogus"}, {"--group", "a", "--no-group"}} {
		if code, _, errs := runL(groupFake(), args...); code != 2 || !strings.Contains(errs, "usage") {
			t.Errorf("%v: code %d err %q", args, code, errs)
		}
	}
	if code, out, _ := runL(groupFake(), "--help"); code != 0 || !strings.Contains(out, "--no-group") {
		t.Fatalf("help: code %d out %q", code, out)
	}
}
