package tree

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/nizom333/bdv/internal/bd"
)

// labeled — задача с метками ls.
func labeled(is bd.Issue, ls ...string) bd.Issue {
	is.Labels = append(is.Labels, ls...)
	return is
}

func groupsForest() *Forest {
	return Build([]bd.Issue{
		labeled(iss("a", "", "closed", "task", 1, "01"), "group:rel", "ui"),
		blocked(labeled(iss("b", "", "open", "task", 2, "02"), "group:rel"), "a"),
		blocked(labeled(iss("c", "", "open", "task", 1, "03"), "group:rel", "group:old"), "x"), // ждёт задачу вне группы
		iss("x", "", "open", "task", 1, "04"),
		labeled(iss("d", "", "closed", "task", 1, "05"), "group:done"),
	})
}

// Группы — по меткам group:<имя>: имена по алфавиту, задачи в порядке дерева, прогресс.
func TestLabelGroups(t *testing.T) {
	f := groupsForest()
	if got := f.LabelGroups(); !reflect.DeepEqual(got, []string{"done", "old", "rel"}) {
		t.Fatalf("groups = %v", got)
	}
	if got := ids(issueRows(f.LabelGroupTickets("rel"))); !reflect.DeepEqual(got, []string{"c", "b", "a"}) {
		t.Fatalf("tickets = %v", got)
	}
	if done, total := f.LabelGroupProgress("rel"); done != 1 || total != 3 {
		t.Fatalf("progress = %d/%d", done, total)
	}
}

// Порядок выполнения группы — как у спеки; задача, ждущая блокера вне группы, не готова.
func TestLabelGroupTreeAndNext(t *testing.T) {
	f := groupsForest()
	rows := f.LabelGroupTree("rel")
	if got := ticketText(rows); got != strings.Join([]string{"a", "└→ b ready", "c waits x"}, "\n") {
		t.Fatalf("tree:\n%s", got)
	}
	if n := NextReady(rows); n == nil || n.ID != "b" {
		t.Fatalf("next = %v", n)
	}
	if NextReady(f.LabelGroupTree("done")) != nil {
		t.Fatal("closed group has a next task")
	}
}

// Строки вкладки Specs: закрытая группа — только с c, запрос — по имени.
func TestLabelGroupRows(t *testing.T) {
	f := groupsForest()
	if got := ids(LabelGroupRows(f, Options{})); !reflect.DeepEqual(got, []string{"group:old", "group:rel"}) {
		t.Fatalf("rows = %v", got)
	}
	if got := ids(LabelGroupRows(f, Options{ShowClosed: true, Query: "DO"})); !reflect.DeepEqual(got, []string{"group:done"}) {
		t.Fatalf("query rows = %v", got)
	}
	if name, ok := ParseLabelGroupKey("group:rel"); !ok || name != "rel" {
		t.Fatalf("parse = %q %v", name, ok)
	}
}

func TestCheckGroupName(t *testing.T) {
	for _, ok := range []string{"rel", "релиз-1.3", "q4/ui_fix"} {
		if err := CheckGroupName(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "-x", "a b", "a,b", "a:b"} {
		if err := CheckGroupName(bad); !errors.Is(err, ErrGroupName) {
			t.Errorf("%q accepted", bad)
		}
	}
}

func issueRows(is []*bd.Issue) []Row {
	rows := make([]Row, len(is))
	for i, x := range is {
		rows[i] = Row{Issue: x}
	}
	return rows
}

// Метка с управляющими символами или пробелом — не группа: имя ушло бы в терминал как есть.
func TestLabelGroupSkipsBadNames(t *testing.T) {
	f := Build([]bd.Issue{labeled(iss("a", "", "open", "task", 1, "01"), "group:\x1b[2Jx", "group:a b", "group:ok")})
	if got := f.LabelGroups(); !reflect.DeepEqual(got, []string{"ok"}) {
		t.Fatalf("groups = %q", got)
	}
}
