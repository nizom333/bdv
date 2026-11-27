package main

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/nizom333/bdv/internal/bd"
	"github.com/nizom333/bdv/internal/i18n"
)

// fakeGroups — bd для bdv group: список задач и записанные вызовы меток.
type fakeGroups struct {
	issues []bd.Issue
	calls  []string
}

func (f *fakeGroups) List(context.Context) ([]bd.Issue, error) { return f.issues, nil }
func (f *fakeGroups) AddLabel(_ context.Context, ids []string, label string) error {
	f.calls = append(f.calls, "add "+strings.Join(ids, " ")+" "+label)
	return nil
}
func (f *fakeGroups) RemoveLabel(_ context.Context, ids []string, label string) error {
	f.calls = append(f.calls, "remove "+strings.Join(ids, " ")+" "+label)
	return nil
}

func groupFake() *fakeGroups {
	return &fakeGroups{issues: []bd.Issue{
		{ID: "bdv-1", Title: "Схема", Status: "closed", Priority: 1, IssueType: "task", Labels: []string{"group:rel"}},
		{ID: "bdv-2", Title: "API", Status: "open", Priority: 1, IssueType: "task", Labels: []string{"group:rel"},
			Dependencies: []bd.Dep{{IssueID: "bdv-2", DependsOnID: "bdv-1", Type: "blocks"}}},
		{ID: "bdv-3", Title: "Экран", Status: "open", Priority: 2, IssueType: "task"},
		{ID: "bdv-10", Title: "Спека", Status: "open", Priority: 1, IssueType: "epic"},
		{ID: "bdv-11", Title: "Тикет", Status: "open", Priority: 1, IssueType: "task", Parent: "bdv-10"},
	}}
}

func runG(f *fakeGroups, args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := runGroup(args, f, &out, &errb, i18n.For(i18n.EN))
	return code, out.String(), errb.String()
}

// add — короткие ID (без префикса), через запятую и --ids; повторы убираются; один вызов bd.
func TestGroupAddResolvesShortIDs(t *testing.T) {
	f := groupFake()
	code, out, errs := runG(f, "add", "ui", "2,3", "--ids", "bdv-2")
	if code != 0 || !strings.Contains(out, "added to group ui: 2") {
		t.Fatalf("code %d out %q err %q", code, out, errs)
	}
	if want := []string{"add bdv-2 bdv-3 group:ui"}; !reflect.DeepEqual(f.calls, want) {
		t.Fatalf("calls = %q", f.calls)
	}
}

// Неизвестная задача и плохое имя — ошибка до записи.
func TestGroupAddRejectsBeforeWriting(t *testing.T) {
	f := groupFake()
	if code, _, errs := runG(f, "add", "ui", "nope"); code != 2 || !strings.Contains(errs, "no issue nope") {
		t.Fatalf("unknown id: %d %q", code, errs)
	}
	if code, _, errs := runG(f, "add", "a b", "bdv-3"); code != 2 || !strings.Contains(errs, "group name") {
		t.Fatalf("bad name: %d %q", code, errs)
	}
	if code, _, _ := runG(f, "add", "ui"); code != 2 {
		t.Fatalf("no ids: %d", code)
	}
	if len(f.calls) != 0 {
		t.Fatalf("calls = %q", f.calls)
	}
}

// delete снимает метку со всех задач группы.
func TestGroupDelete(t *testing.T) {
	f := groupFake()
	if code, _, _ := runG(f, "delete", "rel"); code != 0 {
		t.Fatal(code)
	}
	if want := []string{"remove bdv-2 bdv-1 group:rel"}; !reflect.DeepEqual(f.calls, want) {
		t.Fatalf("calls = %q", f.calls)
	}
	if code, _, _ := runG(f, "delete", "nope"); code != 2 {
		t.Fatalf("missing group: %d", code)
	}
}

// list и show — человеку; next — ID первой готовой задачи, у группы и у эпика.
func TestGroupListShowNext(t *testing.T) {
	f := groupFake()
	_, out, _ := runG(f, "list")
	if !strings.Contains(out, "rel  1/2  ▶ bdv-2") {
		t.Fatalf("list:\n%s", out)
	}
	_, out, _ = runG(f, "show", "rel")
	want := "rel  1/2\n✓ P1 bdv-1  Схема\n└→ ○ P1 bdv-2  API  ▶ ready\n"
	if out != want {
		t.Fatalf("show:\n%q\nwant\n%q", out, want)
	}
	if _, out, _ = runG(f, "next", "rel"); out != "bdv-2\n" {
		t.Fatalf("next = %q", out)
	}
	if _, out, _ = runG(f, "next", "bdv-10"); out != "bdv-11\n" {
		t.Fatalf("next epic = %q", out)
	}
	f.issues[1].Status = "closed"
	if code, _, errs := runG(f, "next", "rel"); code != 1 || !strings.Contains(errs, "no tasks ready") {
		t.Fatalf("none ready: %d %q", code, errs)
	}
}

// --json — для агентов: list и show разбираются.
func TestGroupJSON(t *testing.T) {
	f := groupFake()
	_, out, _ := runG(f, "list", "--json")
	var groups []groupJSON
	if err := json.Unmarshal([]byte(out), &groups); err != nil || len(groups) != 1 || groups[0].Total != 2 {
		t.Fatalf("list json %q: %v", out, err)
	}
	_, out, _ = runG(f, "show", "rel", "--json")
	var show struct {
		Kind    string       `json:"kind"`
		Tickets []ticketJSON `json:"tickets"`
	}
	if err := json.Unmarshal([]byte(out), &show); err != nil || show.Kind != "group" || len(show.Tickets) != 2 || !show.Tickets[1].Ready {
		t.Fatalf("show json %q: %v", out, err)
	}
}

// Неизвестная группа у show и next — код 2 (неверный аргумент), а не 1, как «нет готовых»;
// --ids без значения — понятная ошибка.
func TestGroupArgCodes(t *testing.T) {
	for _, args := range [][]string{{"show", "nope"}, {"next", "nope"}} {
		if code, _, errs := runG(groupFake(), args...); code != 2 || !strings.Contains(errs, "nope") {
			t.Errorf("%v: code %d err %q", args, code, errs)
		}
	}
	if code, _, errs := runG(groupFake(), "add", "ui", "--ids", "--json"); code != 2 || !strings.Contains(errs, "--ids needs a value") {
		t.Fatalf("--ids: code %d err %q", code, errs)
	}
}

// show --json: waits есть у каждой задачи ([] — блокеров нет).
func TestGroupShowJSONWaits(t *testing.T) {
	_, out, _ := runG(groupFake(), "show", "rel", "--json")
	var got struct{ Tickets []map[string]any }
	if err := json.Unmarshal([]byte(out), &got); err != nil || len(got.Tickets) == 0 {
		t.Fatalf("json %v: %s", err, out)
	}
	for _, tk := range got.Tickets {
		if _, ok := tk["waits"]; !ok {
			t.Errorf("%v: нет waits", tk["id"])
		}
	}
}
