package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/nizom333/bdv/internal/bd"
	"github.com/nizom333/bdv/internal/card"
	"github.com/nizom333/bdv/internal/i18n"
	"github.com/nizom333/bdv/internal/tree"
)

// bdv group — свои группы задач из командной строки (для себя и для агентов):
//
//	bdv group [list]                  группы и прогресс
//	bdv group show <имя|эпик>         задачи по порядку выполнения
//	bdv group next <имя|эпик>         первая задача, которую можно брать
//	bdv group add <имя> <id>...       добавить задачи (id через пробел или запятую, --ids a,b)
//	bdv group remove <имя> <id>...    убрать задачи из группы
//	bdv group delete <имя>            распустить группу (метка снимается со всех задач)
//
// --json — вывод для программ. Группа — метка bd group:<имя> (tree.GroupLabel).

// groupSource — то, что нужно bdv group от bd.
type groupSource interface {
	List(ctx context.Context) ([]bd.Issue, error)
	AddLabel(ctx context.Context, ids []string, label string) error
	RemoveLabel(ctx context.Context, ids []string, label string) error
}

// groupTimeout — сколько ждать bd: список и запись меток обычно меньше секунды.
const groupTimeout = 30 * time.Second

// groupArgs — разобранные аргументы bdv group: подкоманда, позиционные, --json, --ids.
type groupArgs struct {
	cmd  string
	pos  []string
	ids  []string
	json bool
}

func parseGroupArgs(args []string) (groupArgs, error) {
	var g groupArgs
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-h" || a == "--help":
			g.cmd, g.pos = "help", nil
			return g, nil
		case a == "--json":
			g.json = true
		case a == "--ids":
			if i+1 >= len(args) {
				return g, errors.New("--ids")
			}
			i++
			g.ids = append(g.ids, splitIDs(args[i])...)
		case strings.HasPrefix(a, "--ids="):
			g.ids = append(g.ids, splitIDs(strings.TrimPrefix(a, "--ids="))...)
		case strings.HasPrefix(a, "-") && a != "-":
			return g, errors.New(a)
		case g.cmd == "":
			g.cmd = a
		default:
			g.pos = append(g.pos, a)
		}
	}
	if g.cmd == "" {
		g.cmd = "list"
	}
	return g, nil
}

// splitIDs — ID через запятую: «a,b, c» → [a b c], пустые пропускаются.
func splitIDs(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// runGroup выполняет bdv group; код выхода: 0 — успех, 1 — ошибка (и «нет готовых» у next),
// 2 — неверные аргументы.
func runGroup(args []string, src groupSource, stdout, stderr io.Writer, t *i18n.Catalog) int {
	g, err := parseGroupArgs(args)
	if err != nil {
		fmt.Fprintf(stderr, "bdv group: %s\n%s\n", t.ErrUnknownFlag(err.Error()), t.GroupUsage)
		return 2
	}
	usage := func() int {
		fmt.Fprintf(stderr, "%s\n", t.GroupUsage)
		return 2
	}
	fail := func(err error) int {
		var be *bd.Error
		if errors.As(err, &be) {
			fmt.Fprintf(stderr, "bdv group: %s\n", be.FirstLine())
		} else {
			fmt.Fprintf(stderr, "bdv group: %v\n", err)
		}
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), groupTimeout)
	defer cancel()
	load := func() (*tree.Forest, error) {
		issues, err := src.List(ctx)
		if err != nil {
			return nil, err
		}
		return tree.Build(issues), nil
	}
	switch g.cmd {
	case "help":
		fmt.Fprintln(stdout, t.GroupUsage)
		return 0
	case "list", "ls":
		if len(g.pos) > 0 {
			return usage()
		}
		f, err := load()
		if err != nil {
			return fail(err)
		}
		return groupList(f, g.json, stdout, t)
	case "show", "next":
		if len(g.pos) != 1 {
			return usage()
		}
		f, err := load()
		if err != nil {
			return fail(err)
		}
		kind, rows, ok := groupTree(f, g.pos[0])
		if !ok {
			return fail(errors.New(t.GroupNotFound(g.pos[0])))
		}
		if g.cmd == "next" {
			return groupNext(rows, g.pos[0], g.json, stdout, stderr, t)
		}
		return groupShow(f, g.pos[0], kind, rows, g.json, stdout, t)
	case "add", "remove", "rm":
		if len(g.pos) == 0 {
			return usage()
		}
		name := g.pos[0]
		if err := tree.CheckGroupName(name); err != nil {
			return fail(errors.New(t.GroupBadName))
		}
		var raw []string
		for _, p := range g.pos[1:] {
			raw = append(raw, splitIDs(p)...)
		}
		raw = append(raw, g.ids...)
		if len(raw) == 0 {
			return usage()
		}
		f, err := load()
		if err != nil {
			return fail(err)
		}
		ids, err := resolveIDs(f, raw, t)
		if err != nil {
			return fail(err)
		}
		if g.cmd == "add" {
			if err := src.AddLabel(ctx, ids, tree.GroupLabel(name)); err != nil {
				return fail(err)
			}
			fmt.Fprintln(stdout, t.GroupAdded(len(ids), name))
			return 0
		}
		if err := src.RemoveLabel(ctx, ids, tree.GroupLabel(name)); err != nil {
			return fail(err)
		}
		fmt.Fprintln(stdout, t.GroupRemoved(len(ids), name))
		return 0
	case "delete":
		if len(g.pos) != 1 {
			return usage()
		}
		f, err := load()
		if err != nil {
			return fail(err)
		}
		var ids []string
		for _, is := range f.LabelGroupTickets(g.pos[0]) {
			ids = append(ids, is.ID)
		}
		if len(ids) == 0 {
			return fail(errors.New(t.GroupNotFound(g.pos[0])))
		}
		if err := src.RemoveLabel(ctx, ids, tree.GroupLabel(g.pos[0])); err != nil {
			return fail(err)
		}
		fmt.Fprintln(stdout, t.GroupDeleted(g.pos[0], len(ids)))
		return 0
	}
	fmt.Fprintf(stderr, "bdv group: %s\n%s\n", t.GroupUnknownCmd(g.cmd), t.GroupUsage)
	return 2
}

// resolveIDs — полные ID по введённым: точное совпадение, иначе единственная задача,
// чей ID кончается на «-<id>» (короткий ID без префикса проекта, как в дереве bdv).
// Повторы убираются.
func resolveIDs(f *tree.Forest, raw []string, t *i18n.Catalog) ([]string, error) {
	var out []string
	var all []string
	for _, id := range raw {
		full := ""
		if _, ok := f.Issue(id); ok {
			full = id
		} else {
			if all == nil {
				all = f.IDs()
			}
			var hits []string
			for _, cand := range all {
				if strings.HasSuffix(cand, "-"+id) {
					hits = append(hits, cand)
				}
			}
			switch len(hits) {
			case 0:
				return nil, errors.New(t.GroupUnknownID(id))
			case 1:
				full = hits[0]
			default:
				return nil, errors.New(t.GroupAmbiguousID(id, strings.Join(hits, ", ")))
			}
		}
		if !slices.Contains(out, full) {
			out = append(out, full)
		}
	}
	return out, nil
}

// groupTree — задачи по порядку выполнения: name — ID эпика (тикеты спеки) или имя
// группы. ok=false — ни того, ни другого.
func groupTree(f *tree.Forest, name string) (kind string, rows []tree.TicketRow, ok bool) {
	if is, found := f.Issue(name); found && is.IssueType == "epic" {
		return "epic", f.TicketTree(name), true
	}
	if slices.Contains(f.LabelGroups(), name) {
		return "group", f.LabelGroupTree(name), true
	}
	return "", nil, false
}

// groupJSON — группа в выводе bdv group list --json.
type groupJSON struct {
	Name  string   `json:"name"`
	Done  int      `json:"done"`
	Total int      `json:"total"`
	IDs   []string `json:"ids"`
}

func groupList(f *tree.Forest, asJSON bool, w io.Writer, t *i18n.Catalog) int {
	names := f.LabelGroups()
	if asJSON {
		out := []groupJSON{}
		for _, n := range names {
			g := groupJSON{Name: n}
			for _, is := range f.LabelGroupTickets(n) {
				g.IDs = append(g.IDs, is.ID)
			}
			g.Done, g.Total = f.LabelGroupProgress(n)
			out = append(out, g)
		}
		return writeJSON(w, out)
	}
	if len(names) == 0 {
		fmt.Fprintln(w, t.GroupNone)
		return 0
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, n := range names {
		done, total := f.LabelGroupProgress(n)
		next := ""
		if is := tree.NextReady(f.LabelGroupTree(n)); is != nil {
			next = "▶ " + card.CleanLine(is.ID)
		}
		fmt.Fprintf(tw, "%s\t%d/%d\t%s\n", n, done, total, next)
	}
	_ = tw.Flush()
	return 0
}

// ticketJSON — задача в выводе bdv group show --json.
type ticketJSON struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Status   string   `json:"status"`
	Priority int      `json:"priority"`
	Ready    bool     `json:"ready"`
	Waits    []string `json:"waits,omitempty"`
	// Prefix — линии дерева порядка выполнения: «└→ » — после задачи строкой выше.
	Prefix string `json:"prefix,omitempty"`
}

func ticketOf(r tree.TicketRow) ticketJSON {
	return ticketJSON{ID: r.Issue.ID, Title: r.Issue.Title, Status: r.Issue.Status,
		Priority: r.Issue.Priority, Ready: r.Ready, Waits: r.Waits, Prefix: r.Prefix}
}

func groupShow(f *tree.Forest, name, kind string, rows []tree.TicketRow, asJSON bool, w io.Writer, t *i18n.Catalog) int {
	done := 0
	for _, r := range rows {
		if r.Issue.Status == "closed" {
			done++
		}
	}
	if asJSON {
		out := struct {
			Name    string       `json:"name"`
			Kind    string       `json:"kind"`
			Done    int          `json:"done"`
			Total   int          `json:"total"`
			Tickets []ticketJSON `json:"tickets"`
		}{Name: name, Kind: kind, Done: done, Total: len(rows), Tickets: []ticketJSON{}}
		for _, r := range rows {
			out.Tickets = append(out.Tickets, ticketOf(r))
		}
		return writeJSON(w, out)
	}
	title := card.CleanLine(name)
	if is, ok := f.Issue(name); ok && kind == "epic" {
		title += "  " + card.CleanLine(is.Title)
	}
	fmt.Fprintf(w, "%s  %d/%d\n", title, done, len(rows))
	for _, r := range rows {
		line := fmt.Sprintf("%s%s P%d %s  %s", r.Prefix, card.StatusIcon(r.Issue.Status), r.Issue.Priority,
			card.CleanLine(r.Issue.ID), card.CleanLine(r.Issue.Title))
		switch {
		case len(r.Waits) > 0:
			line += "  " + card.BlockedMark + " " + card.CleanLine(t.TicketWaits(strings.Join(r.Waits, ", ")))
		case r.Ready:
			line += "  ▶ " + t.TicketReady
		}
		fmt.Fprintln(w, line)
	}
	return 0
}

func groupNext(rows []tree.TicketRow, name string, asJSON bool, w, errw io.Writer, t *i18n.Catalog) int {
	for _, r := range rows {
		if !r.Ready {
			continue
		}
		if asJSON {
			return writeJSON(w, ticketOf(r))
		}
		fmt.Fprintln(w, card.CleanLine(r.Issue.ID))
		return 0
	}
	if asJSON {
		fmt.Fprintln(w, "null")
	}
	fmt.Fprintln(errw, t.GroupNoReady(name))
	return 1
}

func writeJSON(w io.Writer, v any) int {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return 1
	}
	return 0
}
