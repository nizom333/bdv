package app

import (
	"reflect"

	tea "github.com/charmbracelet/bubbletea"
	"strings"
	"testing"

	"github.com/nizom333/bdv/internal/testbd"
)

// fixtureGroups — задачи в своей группе rel (метка group:rel): a закрыта, b ждёт a,
// c — вне группы; эпик sp — спека.
const fixtureGroups = `[
{"id":"a","title":"Схема","status":"closed","priority":1,"issue_type":"task","labels":["group:rel"],
 "created_at":"2026-11-01T10:00:00Z","updated_at":"2026-11-01T10:00:00Z","closed_at":"2026-11-02T10:00:00Z"},
{"id":"b","title":"API","status":"open","priority":1,"issue_type":"task","labels":["group:rel"],
 "dependencies":[{"issue_id":"b","depends_on_id":"a","type":"blocks"}],
 "created_at":"2026-11-02T10:00:00Z","updated_at":"2026-11-02T10:00:00Z"},
{"id":"c","title":"Экран","status":"open","priority":2,"issue_type":"task",
 "created_at":"2026-11-03T10:00:00Z","updated_at":"2026-11-03T10:00:00Z"},
{"id":"sp","title":"Спека","status":"open","priority":2,"issue_type":"epic",
 "created_at":"2026-11-04T10:00:00Z","updated_at":"2026-11-04T10:00:00Z"}
]`

// labelCalls — вызовы bd label: аргументы после «label».
func labelCalls(h *harness) [][]string {
	var out [][]string
	for _, c := range h.fake.Calls() {
		if strings.HasPrefix(testbd.Subcommand(c), "label-") {
			for i, a := range c {
				if a == "label" {
					out = append(out, c[i+1:])
				}
			}
		}
	}
	return out
}

// selectID ставит курсор на задачу id клавишами j.
func selectID(h *harness, id string) {
	h.t.Helper()
	for range h.m.VisibleIDs() {
		if h.m.SelectedID() == id {
			return
		}
		h.keys("j")
	}
	h.t.Fatalf("%s not in %v", id, h.m.VisibleIDs())
}

// v отмечает задачу и идёт вниз; отметка видна знаком в строке и числом в статусе;
// Esc снимает отметки.
func TestMarkTasks(t *testing.T) {
	h := newHarness(t, fixtureGroups)
	selectID(h, "b")
	h.keys("v")
	h.wantStatus("1 marked", "t add to group")
	h.wantSelected("c") // v идёт к следующей задаче, мимо заголовка «P2»
	if !strings.Contains(strings.Join(h.treeLines(), "\n"), markGlyph) {
		t.Fatalf("no mark in tree:\n%s", strings.Join(h.treeLines(), "\n"))
	}
	selectID(h, "c")
	h.send(tea.KeyMsg{Type: tea.KeyShiftUp})
	h.wantStatus("2 marked")
	h.keys("esc")
	h.wantNoStatus("marked")
}

// t с отметками: строка имени группы, Enter — один вызов bd label add со всеми задачами;
// отметки снимаются, тост, список перечитывается.
func TestAddMarkedToGroup(t *testing.T) {
	h := newHarness(t, fixtureGroups)
	selectID(h, "b")
	h.keys("v")
	selectID(h, "c")
	h.keys("v", "t")
	h.wantStatus("Add 2 to group ▸", "rel")
	lists := h.fake.Count("list")
	h.keys("u", "i", "enter")
	got := labelCalls(h)
	if len(got) != 1 || got[0][0] != "add" || got[0][len(got[0])-1] != "group:ui" || len(got[0]) != 4 {
		t.Fatalf("label calls = %q", got)
	}
	h.wantStatus("✓ added to group ui: 2")
	h.wantNoStatus("marked")
	if h.fake.Count("list") <= lists {
		t.Fatal("list not reloaded")
	}
}

// Без отметок t берёт выбранную задачу; Tab дополняет имя существующей группы;
// неверное имя — ошибка в строке, bd не вызывается; Esc закрывает строку.
func TestGroupPromptCompleteAndValidate(t *testing.T) {
	h := newHarness(t, fixtureGroups)
	selectID(h, "c")
	h.keys("t", "tab")
	h.wantStatus("Add 1 to group ▸ rel")
	h.keys("backspace", "backspace", "backspace", "a", " ", "b", "enter")
	h.wantStatus("group name")
	if n := len(labelCalls(h)); n != 0 {
		t.Fatalf("bd label called %d times", n)
	}
	h.keys("esc")
	h.wantNoStatus("to group")
	// Клавиши снова идут в дерево.
	h.keys("k")
	if h.m.SelectedID() == "c" {
		t.Fatal("tree keys still go to the prompt")
	}
}

// T у задачи в одной группе подставляет её имя: Enter — bd label remove.
func TestRemoveFromGroup(t *testing.T) {
	h := newHarness(t, fixtureGroups)
	selectID(h, "b")
	h.keys("T")
	h.wantStatus("Remove 1 from group ▸ rel")
	h.keys("enter")
	if got := labelCalls(h); !reflect.DeepEqual(got, [][]string{{"remove", "b", "group:rel"}}) {
		t.Fatalf("label calls = %q", got)
	}
	selectID(h, "c")
	h.keys("T")
	h.wantStatus("the task is in no group")
}

// Во вкладке «Спеки» группа — перед эпиками, с прогрессом; карточка — задачи деревом
// по порядку выполнения и подсказка, как пополнять группу.
func TestGroupInSpecsTab(t *testing.T) {
	h := newHarness(t, fixtureGroups)
	h.keys("]")
	h.wantTab("specs")
	if got := h.m.VisibleIDs(); len(got) != 2 || got[0] != "group:rel" || got[1] != "sp" {
		t.Fatalf("rows = %v", got)
	}
	h.wantView("# rel", "1/2")
	if got := h.cardTitle(); got != "# rel" {
		t.Fatalf("card title = %q", got)
	}
	h.wantCard("[group]", "Tickets", "API", "▶ ready", "t — add to group")
	h.wantView("Specs 2")
}

// Русская раскладка: «м» отмечает, «е» открывает строку группы.
func TestMarkRussianLayout(t *testing.T) {
	h := newHarness(t, fixtureGroups)
	selectID(h, "c")
	h.keys("м")
	h.wantStatus("1 marked")
	h.keys("е")
	h.wantStatus("Add 1 to group ▸")
}
