package bd

import (
	"encoding/json"
	"testing"
)

// issueJSON — задача из bd list --json со статусом status и metadata meta.
func issueJSON(t *testing.T, status, meta string) *Issue {
	t.Helper()
	var is Issue
	src := `{"id":"x-1","status":"` + status + `"`
	if meta != "" {
		src += `,"metadata":` + meta
	}
	if err := json.Unmarshal([]byte(src+"}"), &is); err != nil {
		t.Fatal(err)
	}
	return &is
}

// Прогресс — шаги плана агента из metadata: число или строка с числом; done больше
// total — 100%; нет плана, неверный total или закрытая задача — прогресса нет.
func TestIssueProgress(t *testing.T) {
	cases := []struct {
		status, meta string
		ok           bool
		want         Progress
		pct          int
	}{
		{"in_progress", `{"progress_total":5,"progress_done":3,"progress_step":"тесты"}`, true, Progress{3, 5, "тесты"}, 60},
		{"in_progress", `{"progress_total":"4","progress_done":"1"}`, true, Progress{1, 4, ""}, 25},
		{"open", `{"progress_total":3}`, true, Progress{0, 3, ""}, 0},
		{"in_progress", `{"progress_total":2,"progress_done":7}`, true, Progress{2, 2, ""}, 100},
		{"in_progress", `{"progress_total":3,"progress_done":-1}`, true, Progress{0, 3, ""}, 0},
		{"in_progress", `{"progress_total":3,"progress_done":"много"}`, true, Progress{0, 3, ""}, 0},
		{"in_progress", `{"progress_total":0,"progress_done":0}`, false, Progress{}, 0},
		{"in_progress", `{"progress_total":"пять"}`, false, Progress{}, 0},
		{"in_progress", `{"progress_total":2.5}`, false, Progress{}, 0},
		{"in_progress", `{"team":"core"}`, false, Progress{}, 0},
		{"in_progress", ``, false, Progress{}, 0},
		{"closed", `{"progress_total":5,"progress_done":3}`, false, Progress{}, 0},
	}
	for _, c := range cases {
		got, ok := issueJSON(t, c.status, c.meta).Progress()
		if ok != c.ok || got != c.want || got.Percent() != c.pct {
			t.Errorf("%s %s: %+v %v (%d%%), want %+v %v (%d%%)", c.status, c.meta, got, ok, got.Percent(), c.want, c.ok, c.pct)
		}
	}
}

// metadata не объект (строка, массив, null) — список задач разбирается как обычно, у
// такой задачи просто нет прогресса: одно чужое значение не прячет все задачи.
func TestIssueMetadataNotObject(t *testing.T) {
	src := `[{"id":"x-1","status":"open","metadata":"note"},` +
		`{"id":"x-2","status":"open","metadata":[1,2]},` +
		`{"id":"x-3","status":"open","metadata":null},` +
		`{"id":"x-4","status":"open","metadata":{"progress_total":2,"progress_done":1}}]`
	var issues []Issue
	if err := json.Unmarshal([]byte(src), &issues); err != nil {
		t.Fatalf("decode: %v", err)
	}
	for _, is := range issues[:3] {
		if p, ok := is.Progress(); ok {
			t.Errorf("%s: progress %+v", is.ID, p)
		}
	}
	if p, ok := issues[3].Progress(); !ok || p.Percent() != 50 {
		t.Errorf("x-4: %+v %v", p, ok)
	}
}
