package tree

import (
	"slices"
	"testing"

	"github.com/nizom333/bdv/internal/bd"
)

// setsForest — эпик ep (тикеты t1, затем t2 — ждёт t1), задача-не-эпик «rel» и группа
// rel (a закрыта, b ждёт a).
func setsForest() *Forest {
	ep := iss("ep", "", "open", "epic", 1, "01")
	ep.Title = "Релиз"
	rel := iss("rel", "", "open", "task", 1, "02") // ID совпадает с именем группы
	return Build([]bd.Issue{
		ep,
		iss("t1", "ep", "open", "task", 1, "03"),
		blocked(iss("t2", "ep", "open", "task", 1, "04"), "t1"),
		rel,
		labeled(iss("a", "", "closed", "task", 1, "05"), "group:rel"),
		blocked(labeled(iss("b", "", "open", "task", 1, "06"), "group:rel"), "a"),
	})
}

func setIDs(s Set) []string {
	var out []string
	for _, r := range s.Rows {
		out = append(out, r.Issue.ID)
	}
	return out
}

// Набор известного вида: тикеты эпика или своя группа по порядку выполнения; цели
// нет или лес не загружен — ok=false.
func TestForestSet(t *testing.T) {
	f := setsForest()
	ep, ok := f.Set(EpicSet, "ep")
	if !ok || ep.Kind != EpicSet || ep.Name != "ep" || ep.Title != "Релиз" || !slices.Equal(setIDs(ep), []string{"t1", "t2"}) {
		t.Fatalf("epic set = %+v %v", ep, ok)
	}
	g, ok := f.Set(GroupSet, "rel")
	if !ok || g.Kind != GroupSet || g.Title != "" || !slices.Equal(setIDs(g), []string{"a", "b"}) {
		t.Fatalf("group set = %+v %v", g, ok)
	}
	if _, ok := f.Set(GroupSet, "nope"); ok {
		t.Fatal("missing group found")
	}
	if _, ok := f.Set(EpicSet, "nope"); ok {
		t.Fatal("missing epic found")
	}
	var none *Forest
	if _, ok := none.Set(GroupSet, "rel"); ok {
		t.Fatal("nil forest: found")
	}
}

// По одному имени (bdv group show/next): ID эпика — его тикеты; иначе своя группа.
// Задача-не-эпик с таким ID группу не заслоняет.
func TestFindSet(t *testing.T) {
	f := setsForest()
	if s, ok := f.FindSet("ep"); !ok || s.Kind != EpicSet {
		t.Fatalf("ep = %+v %v", s, ok)
	}
	if s, ok := f.FindSet("rel"); !ok || s.Kind != GroupSet || !slices.Equal(setIDs(s), []string{"a", "b"}) {
		t.Fatalf("rel = %+v %v", s, ok)
	}
	if _, ok := f.FindSet("t1"); ok {
		t.Fatal("plain task found as a set")
	}
}

// Прогресс — закрытые из всех; следующая — первая готовая по порядку, nil — нет.
func TestSetProgressAndNext(t *testing.T) {
	f := setsForest()
	g, _ := f.Set(GroupSet, "rel")
	if done, total := g.Progress(); done != 1 || total != 2 {
		t.Fatalf("progress = %d/%d", done, total)
	}
	if n := g.Next(); n == nil || n.ID != "b" {
		t.Fatalf("next = %v", n)
	}
	ep, _ := f.Set(EpicSet, "ep")
	if n := ep.Next(); n == nil || n.ID != "t1" {
		t.Fatalf("epic next = %v", n)
	}
	if done, total := (Set{}).Progress(); done != 0 || total != 0 || (Set{}).Next() != nil {
		t.Fatal("empty set")
	}
}
