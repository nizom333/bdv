package tree

import (
	"fmt"
	"strings"
	"testing"

	"github.com/nizom333/bdv/internal/bd"
)

// blocked — задача, ждущая блокеров bs.
func blocked(is bd.Issue, bs ...string) bd.Issue {
	for _, b := range bs {
		is.Dependencies = append(is.Dependencies, bd.Dep{IssueID: is.ID, DependsOnID: b, Type: "blocks"})
	}
	return is
}

func ticketText(rows []TicketRow) string {
	var out []string
	for _, r := range rows {
		s := r.Prefix + r.Issue.ID
		if len(r.Waits) > 0 {
			s += " waits " + strings.Join(r.Waits, ",")
		}
		if r.Ready {
			s += " ready"
		}
		out = append(out, s)
	}
	return strings.Join(out, "\n")
}

// Тикеты спеки по порядку выполнения: тикет под блокером, что выполнится последним;
// прочие открытые блокеры — Waits; не начатый без открытых блокеров — Ready.
func TestTicketTree(t *testing.T) {
	f := Build([]bd.Issue{
		iss("s", "", "open", "epic", 1, "01"),
		iss("s.1", "s", "closed", "task", 1, "02"),                      // схема
		blocked(iss("s.2", "s", "in_progress", "task", 1, "03"), "s.1"), // API
		blocked(iss("s.3", "s", "open", "task", 2, "04"), "s.1"),        // миграция
		blocked(iss("s.4", "s", "open", "task", 1, "05"), "s.2", "s.3"), // экран: ждёт обоих
		iss("s.5", "s", "open", "task", 3, "06"),                        // независимая
		iss("s.6", "s", "closed", "event", 3, "07"),                     // события не тикеты
	})
	got := ticketText(f.TicketTree("s"))
	want := strings.Join([]string{
		"s.1",
		"├→ s.2",
		"└→ s.3 ready",
		"   └→ s.4 waits s.2", // под s.3: не начата, закончится позже s.2 в работе
		"s.5 ready",
	}, "\n")
	if got != want {
		t.Fatalf("tree:\n%s\nwant:\n%s", got, want)
	}
}

// Круг зависимостей не зацикливает: каждый тикет ровно один раз.
func TestTicketTreeCycle(t *testing.T) {
	f := Build([]bd.Issue{
		iss("s", "", "open", "epic", 1, "01"),
		blocked(iss("s.1", "s", "open", "task", 1, "02"), "s.2"),
		blocked(iss("s.2", "s", "open", "task", 1, "03"), "s.1"),
	})
	rows := f.TicketTree("s")
	if len(rows) != 2 {
		t.Fatalf("rows = %s", fmt.Sprint(ticketText(rows)))
	}
}

// Тикет ждёт открытого блокера, а закрытый глубже в цепочке уже сделан: тикет — под
// открытым (он и закончится последним), закрытый в waits не попадает.
func TestTicketTreePrefersOpenBlocker(t *testing.T) {
	f := Build([]bd.Issue{
		iss("s", "", "open", "epic", 1, "01"),
		iss("s.1", "s", "closed", "task", 1, "02"),
		blocked(iss("s.2", "s", "closed", "task", 1, "03"), "s.1"),
		iss("s.3", "s", "open", "task", 1, "04"),
		blocked(iss("s.4", "s", "open", "task", 1, "05"), "s.2", "s.3"),
	})
	got := ticketText(f.TicketTree("s"))
	want := strings.Join([]string{
		"s.1",
		"└→ s.2",
		"s.3 ready",
		"└→ s.4",
	}, "\n")
	if got != want {
		t.Fatalf("tree:\n%s\nwant:\n%s", got, want)
	}
}

// BlocksTree — задачи, которые ждут a прямо или по цепочке, деревом по порядку
// выполнения: прямые — верхним уровнем, дальше — под блокером, который закончится
// последним; справа — чего задача ждёт ещё, кроме него. Сама a, посторонние и связь
// parent-child в дерево не попадают.
func TestBlocksTree(t *testing.T) {
	f := Build([]bd.Issue{
		iss("a", "", "open", "task", 1, "01"),
		iss("x", "", "open", "task", 2, "02"),                    // блокер вне дерева
		blocked(iss("b", "", "open", "task", 3, "03"), "a"),      // ждёт только a
		blocked(iss("c", "", "open", "task", 3, "04"), "a", "x"), // ждёт a и x
		blocked(iss("d", "", "open", "task", 2, "05"), "b", "c"), // ждёт b и c
		blocked(iss("e", "", "closed", "task", 2, "06"), "a"),    // закрытая — с ✓, без waits
		iss("k", "a", "open", "task", 1, "07"),                   // ребёнок a — не Blocks
		iss("z", "", "open", "task", 1, "08"),                    // посторонняя
	})
	got := ticketText(f.BlocksTree("a"))
	// Внутри уровня — по приоритету (e — P2), затем по дате; a в waits не пишется: всё
	// дерево и так её ждёт.
	want := strings.Join([]string{
		"e",
		"b",
		"c waits x",
		"└→ d waits b",
	}, "\n")
	if got != want {
		t.Fatalf("tree:\n%s\nwant:\n%s", got, want)
	}
}

// Круг через саму задачу разрывается на ней: её нет в дереве, а те, кого из дерева
// держит только она, — верхним уровнем, даже если она сама их ждёт.
func TestBlocksTreeCycle(t *testing.T) {
	f := Build([]bd.Issue{
		blocked(iss("a", "", "open", "task", 1, "01"), "b1", "b2"),
		blocked(iss("b1", "", "open", "task", 1, "02"), "a"),
		blocked(iss("b2", "", "open", "task", 1, "03"), "a"),
		blocked(iss("d", "", "open", "task", 1, "04"), "b2"),
	})
	got := ticketText(f.BlocksTree("a"))
	want := strings.Join([]string{
		"b1",
		"b2",
		"└→ d",
	}, "\n")
	if got != want {
		t.Fatalf("tree:\n%s\nwant:\n%s", got, want)
	}
	if got := f.BlocksTree("nope"); got != nil {
		t.Fatalf("неизвестная задача: %v", got)
	}
	if got := f.BlocksTree("d"); got != nil {
		t.Fatalf("d никто не ждёт: %v", got)
	}
}

// Круг через id, после которого идут другие ветки: каждая задача — под своим блокером.
func TestBlocksTreeCycleBranches(t *testing.T) {
	f := Build([]bd.Issue{
		blocked(iss("a", "", "open", "task", 1, "01"), "b", "c"),
		blocked(iss("b", "", "open", "task", 1, "02"), "a"),
		blocked(iss("c", "", "open", "task", 1, "03"), "a"),
		blocked(iss("d", "", "open", "task", 1, "04"), "c"),
		blocked(iss("e", "", "open", "task", 1, "05"), "b"),
	})
	got := ticketText(f.BlocksTree("a"))
	want := strings.Join([]string{"b", "└→ e", "c", "└→ d"}, "\n")
	if got != want {
		t.Fatalf("tree:\n%s\nwant:\n%s", got, want)
	}
}
