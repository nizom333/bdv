package app

import (
	"strings"
	"testing"
)

// fixtureBlocks — a ждут b и c, c ждёт ещё внешнюю x, d ждёт b и c. У a P1, у
// зависимых P3 и P2: приоритет по blocks не передаётся, в дереве они всё равно под a.
const fixtureBlocks = `[
{"id":"a","title":"Заявка","status":"open","priority":1,"issue_type":"task","created_at":"2026-11-01T10:00:00Z"},
{"id":"x","title":"Внешняя","status":"open","priority":2,"issue_type":"task","created_at":"2026-11-02T10:00:00Z"},
{"id":"b","title":"Авторизация","status":"open","priority":3,"issue_type":"task","created_at":"2026-11-03T10:00:00Z",
 "dependencies":[{"issue_id":"b","depends_on_id":"a","type":"blocks"}]},
{"id":"c","title":"Расширение","status":"open","priority":3,"issue_type":"task","created_at":"2026-11-04T10:00:00Z",
 "dependencies":[{"issue_id":"c","depends_on_id":"a","type":"blocks"},{"issue_id":"c","depends_on_id":"x","type":"blocks"}]},
{"id":"d","title":"Релиз","status":"open","priority":2,"issue_type":"task","created_at":"2026-11-05T10:00:00Z",
 "dependencies":[{"issue_id":"d","depends_on_id":"b","type":"blocks"},{"issue_id":"d","depends_on_id":"c","type":"blocks"}]}
]`

// Карточка задачи показывает в Blocks всех, кто её ждёт, деревом: прямые — сверху,
// дальше по цепочке со стрелкой и тем, чего задача ждёт ещё.
func TestCardBlocksTree(t *testing.T) {
	h := newFlatHarness(t, fixtureBlocks)
	selectID(h, "a")
	var got []string
	in := false
	for _, l := range h.cardLines() {
		switch {
		case strings.HasPrefix(l, "Blocks "):
			in = true
		case in && strings.TrimSpace(l) == "":
			in = false
		case in:
			got = append(got, strings.TrimSpace(l))
		}
	}
	want := []string{
		"[1] ○ P3 b  Авторизация",
		"[2] ○ P3 c  Расширение  ⊘ waits x",
		"[3] └→ ○ P2 d  Релиз  ⊘ waits b",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("Blocks:\n%s\nwant:\n%s\ncard:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"), strings.Join(h.cardLines(), "\n"))
	}
}
