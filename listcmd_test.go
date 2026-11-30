package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/nizom333/bdv/internal/bd"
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

// Тикет ждущего эпика ждёт вместе с ним, как в bd: ready=false, waits — эпик; --ready
// его не показывает, bdv group next эпика — тоже (код 1: готовых нет).
func TestListWaitingEpicChild(t *testing.T) {
	f := groupFake()
	f.issues[3].Dependencies = []bd.Dep{{IssueID: "bdv-10", DependsOnID: "bdv-3", Type: "blocks"}}
	_, out, _ := runL(f, "--json")
	var got []listJSON
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("json %v: %s", err, out)
	}
	for _, g := range got {
		if g.ID == "bdv-11" && (g.Ready || strings.Join(g.Waits, ",") != "bdv-10") {
			t.Fatalf("bdv-11 %+v", g)
		}
	}
	_, out, _ = runL(f, "--ready", "--json")
	if ids := strings.Join(listIDs(t, out), " "); ids != "bdv-2 bdv-3" {
		t.Fatalf("--ready ids = %s", ids)
	}
	if code, out, _ := runG(f, "next", "bdv-10"); code != 1 {
		t.Fatalf("group next bdv-10: code %d out %q", code, out)
	}
	// group show говорит то же, что list: тикет ждёт эпика.
	_, out, _ = runG(f, "show", "bdv-10", "--json")
	var show struct{ Tickets []ticketJSON }
	if err := json.Unmarshal([]byte(out), &show); err != nil || len(show.Tickets) != 1 {
		t.Fatalf("group show %v: %s", err, out)
	}
	if tk := show.Tickets[0]; tk.ID != "bdv-11" || tk.Ready || strings.Join(tk.Waits, ",") != "bdv-10" {
		t.Fatalf("group show ticket %+v", tk)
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

// Ошибки аргументов — код 2 с понятным текстом, до вывода списка: флаг без значения
// (и когда следом идёт другой флаг), пустое значение, неизвестный статус, --epic не
// на эпике или на неизвестной задаче.
func TestListArgErrors(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"--group"}, "--group needs a value"},
		{[]string{"--group", "--no-group"}, "--group needs a value"},
		{[]string{"--group="}, "--group needs a value"},
		{[]string{"--epic="}, "--epic needs a value"},
		{[]string{"--epic", "3"}, "bdv-3 is not an epic"},
		{[]string{"--epic", "99"}, "no issue 99"},
		{[]string{"--group", "a", "--no-group"}, "don't go together"},
	}
	for _, c := range cases {
		code, out, errs := runL(groupFake(), c.args...)
		if code != 2 || !strings.Contains(errs, c.want) || out != "" {
			t.Errorf("%v: code %d out %q err %q", c.args, code, out, errs)
		}
	}
}

// Статус, который есть у задач проекта, но не встроен в bd, годится.
func TestListCustomStatus(t *testing.T) {
	f := groupFake()
	f.issues[2].Status = "review"
	_, out, _ := runL(f, "--status", "review", "--json")
	if ids := strings.Join(listIDs(t, out), " "); ids != "bdv-3" {
		t.Fatalf("ids = %s", ids)
	}
}

// waits и parent есть у каждой задачи (пустые — [] и ""); у закрытой задачи блокеров нет.
func TestListJSONStableKeys(t *testing.T) {
	f := groupFake()
	f.issues[0].Dependencies = []bd.Dep{bdDep("bdv-1", "bdv-3")} // закрытая bdv-1 «ждёт» открытую bdv-3
	_, out, _ := runL(f, "--all", "--json")
	var raw []map[string]any
	if err := json.Unmarshal([]byte(out), &raw); err != nil {
		t.Fatal(err)
	}
	for _, r := range raw {
		if _, ok := r["waits"]; !ok {
			t.Errorf("%v: нет waits", r["id"])
		}
		if _, ok := r["parent"]; !ok {
			t.Errorf("%v: нет parent", r["id"])
		}
		if r["id"] == "bdv-1" && len(r["waits"].([]any)) != 0 {
			t.Errorf("закрытая bdv-1 ждёт: %v", r["waits"])
		}
	}
}

func bdDep(id, on string) bd.Dep { return bd.Dep{IssueID: id, DependsOnID: on, Type: "blocks"} }

// Значение с дефисом в начале (-q -fix) — это значение, а не флаг; флаг на месте
// значения — ошибка.
func TestListDashValue(t *testing.T) {
	f := groupFake()
	f.issues[3].Title = "-fix спеки"
	_, out, errs := runL(f, "-q", "-fix", "--json")
	if ids := strings.Join(listIDs(t, out), " "); ids != "bdv-10" {
		t.Fatalf("ids = %s err %q", ids, errs)
	}
	if code, _, errs := runL(f, "-q", "-h"); code != 2 || !strings.Contains(errs, "-q needs a value") {
		t.Fatalf("-q -h: code %d err %q", code, errs)
	}
}

// Неизвестный статус — предупреждение в stderr, но не ошибка: свой статус может
// появиться у задач позже, а агент получает пустой список с кодом 0.
func TestListUnknownStatusWarns(t *testing.T) {
	code, out, errs := runL(groupFake(), "--status", "foo", "--json")
	if code != 0 || strings.TrimSpace(out) != "[]" || !strings.Contains(errs, "unknown status foo") {
		t.Fatalf("code %d out %q err %q", code, out, errs)
	}
}
