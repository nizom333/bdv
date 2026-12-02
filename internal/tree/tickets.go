package tree

import (
	"cmp"
	"slices"

	"github.com/nizom333/bdv/internal/bd"
)

// TicketRow — тикет спеки в дереве порядка выполнения.
type TicketRow struct {
	Issue *bd.Issue
	// Prefix — линии дерева перед тикетом: «├→ », «│  └→ »…; "" — верхний уровень.
	Prefix string
	// Waits — чего ждёт тикет (Forest.Waits: открытые блокеры и ждущий эпик), кроме
	// блокера, под которым он стоит.
	Waits []string
	// Ready — тикет ещё не начат и не ждёт (Forest.Ready): его можно брать.
	Ready bool
}

// later — блокер a выполнится позже b: открытый позже закрытого (закрытый уже сделан,
// как бы глубоко он ни был), затем глубже в цепочке, затем менее продвинут (не начат
// позже, чем в работе), затем по id.
func later(a, b *bd.Issue, depthOf func(*bd.Issue) int) bool {
	open := func(t *bd.Issue) int {
		if t.Status == "closed" {
			return 0
		}
		return 1
	}
	stage := func(t *bd.Issue) int {
		switch t.Status {
		case "closed":
			return 0
		case "in_progress":
			return 1
		}
		return 2
	}
	return cmp.Or(cmp.Compare(open(a), open(b)), cmp.Compare(depthOf(a), depthOf(b)),
		cmp.Compare(stage(a), stage(b)), cmp.Compare(a.ID, b.ID)) > 0
}

// TicketTree — тикеты спеки id по порядку выполнения. Тикет стоит под тем блокером
// из тикетов спеки, что выполнится последним (самым глубоким), остальные открытые
// блокеры — в Waits. Внутри уровня — по приоритету, затем по дате создания и id.
// Круг зависимостей не зацикливает: тикет выводится один раз.
func (f *Forest) TicketTree(id string) []TicketRow { return f.ticketTreeOf(f.Tickets(id)) }

// BlocksTree — задачи, которые ждут id по связи blocks прямо или по цепочке, деревом по
// порядку выполнения (как TicketTree): задача стоит под блокером из дерева, что
// закончится последним, а те, кого из дерева держит только id, — верхним уровнем. В
// Waits — чего задача ждёт ещё, кроме него и id. Сама id в дерево не входит: круг через
// неё разрывается на ней. nil — её нет в лесу или её никто не ждёт.
func (f *Forest) BlocksTree(id string) []TicketRow {
	if _, ok := f.byID[id]; !ok {
		return nil
	}
	// waiters — кто ждёт задачу (обратные связи blocks).
	waiters := map[string][]*bd.Issue{}
	for _, is := range f.byID {
		for _, d := range is.Dependencies {
			if d.Type == "blocks" && d.IssueID == is.ID && d.DependsOnID != is.ID {
				waiters[d.DependsOnID] = append(waiters[d.DependsOnID], is)
			}
		}
	}
	var set []*bd.Issue
	seen := map[string]bool{id: true}
	for next := []string{id}; len(next) > 0; next = next[1:] {
		for _, w := range waiters[next[0]] {
			if !seen[w.ID] {
				seen[w.ID] = true
				set = append(set, w)
				next = append(next, w.ID)
			}
		}
	}
	if len(set) == 0 {
		return nil
	}
	sortIssues(set)
	// id вне набора: её ждёт всё дерево, в waits она не пишется.
	rows := f.ticketTreeOf(set)
	for i := range rows {
		rows[i].Waits = slices.DeleteFunc(rows[i].Waits, func(w string) bool { return w == id })
	}
	return rows
}

// ticketTreeOf — TicketTree по набору тикетов tickets: блокеры и корни ищутся среди них.
func (f *Forest) ticketTreeOf(tickets []*bd.Issue) []TicketRow {
	in := map[string]*bd.Issue{}
	for _, t := range tickets {
		in[t.ID] = t
	}
	// blockers — блокеры тикета среди тикетов спеки (открытые и закрытые).
	blockers := func(t *bd.Issue) []string {
		var out []string
		for _, d := range t.Dependencies {
			if d.Type == "blocks" && d.IssueID == t.ID && in[d.DependsOnID] != nil && !slices.Contains(out, d.DependsOnID) {
				out = append(out, d.DependsOnID)
			}
		}
		return out
	}
	// depth — длина самой длинной цепочки блокеров; в круге — обрывается.
	depth := map[string]int{}
	visiting := map[string]bool{}
	var depthOf func(t *bd.Issue) int
	depthOf = func(t *bd.Issue) int {
		if d, ok := depth[t.ID]; ok {
			return d
		}
		if visiting[t.ID] {
			return 0
		}
		visiting[t.ID] = true
		d := 0
		for _, b := range blockers(t) {
			d = max(d, depthOf(in[b])+1)
		}
		visiting[t.ID] = false
		depth[t.ID] = d
		return d
	}
	parent := map[string]string{}
	kids := map[string][]*bd.Issue{}
	var roots []*bd.Issue
	for _, t := range tickets {
		best := ""
		for _, b := range blockers(t) {
			if depthOf(in[b]) >= depthOf(t) {
				continue // круг: такой блокер не «до» тикета
			}
			if best == "" || later(in[b], in[best], depthOf) {
				best = b
			}
		}
		if best == "" {
			roots = append(roots, t)
			continue
		}
		parent[t.ID] = best
		kids[best] = append(kids[best], t)
	}
	order := func(a, b *bd.Issue) int {
		return cmp.Or(cmp.Compare(a.Priority, b.Priority), a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.ID, b.ID))
	}
	slices.SortStableFunc(roots, order)
	for _, ks := range kids {
		slices.SortStableFunc(ks, order)
	}
	var rows []TicketRow
	done := map[string]bool{}
	var walk func(t *bd.Issue, lead, branch string)
	walk = func(t *bd.Issue, lead, branch string) {
		if done[t.ID] {
			return
		}
		done[t.ID] = true
		r := TicketRow{Issue: t, Prefix: lead + branch}
		if t.Status != "closed" {
			// Чего ждёт тикет (Waits: блокеры и ждущий эпик), кроме блокера, под которым он
			// стоит: так у тикета ждущего эпика ⊘, а не пустое место.
			for _, b := range f.Waits(t.ID) {
				if b != parent[t.ID] {
					r.Waits = append(r.Waits, b)
				}
			}
			r.Ready = f.Ready(t.ID)
		}
		rows = append(rows, r)
		next := lead
		switch branch {
		case "├→ ":
			next += "│  "
		case "└→ ":
			next += "   "
		}
		for i, k := range kids[t.ID] {
			b := "├→ "
			if i == len(kids[t.ID])-1 {
				b = "└→ "
			}
			walk(k, next, b)
		}
	}
	for _, t := range roots {
		walk(t, "", "")
	}
	for _, t := range tickets { // тикеты из круга без корня
		walk(t, "", "")
	}
	return rows
}
