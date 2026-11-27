package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/nizom333/bdv/internal/bd"
	"github.com/nizom333/bdv/internal/card"
	"github.com/nizom333/bdv/internal/i18n"
	"github.com/nizom333/bdv/internal/tree"
)

// bdv list — все задачи проекта с фильтрами, для себя и для агентов:
//
//	bdv list                          незакрытые задачи в порядке дерева
//	bdv list --group rel,ui           задачи этих групп (любой из них)
//	bdv list --no-group               задачи вне групп
//	bdv list --epic <id>              тикеты эпика
//	bdv list --status s,… | --all     по статусу | вместе с закрытыми
//	bdv list --ready                  открытые без открытых блокеров
//	bdv list --type t, -q текст       по типу | ID или заголовок содержит текст
//
// --json — вывод для программ: с группами, готовностью и блокерами каждой задачи.

// listSource — то, что нужно bdv list от bd.
type listSource interface {
	List(ctx context.Context) ([]bd.Issue, error)
}

// listArgs — разобранные флаги bdv list.
type listArgs struct {
	help, json, all, ready, noGroup bool
	groups, statuses, types         []string
	epic, query                     string
}

// listValueFlags — флаги со значением: --flag v, --flag=v; у -g и -s — короткие имена.
var listValueFlags = map[string]string{
	"--group": "group", "-g": "group", "--status": "status", "-s": "status",
	"--type": "type", "--epic": "epic", "--query": "query", "-q": "query",
}

// errListConflict — --group и --no-group вместе.
var errListConflict = errors.New("--group --no-group")

func parseListArgs(args []string) (listArgs, error) {
	var l listArgs
	set := func(key, v string) {
		switch key {
		case "group":
			l.groups = append(l.groups, splitIDs(v)...)
		case "status":
			l.statuses = append(l.statuses, splitIDs(v)...)
		case "type":
			l.types = append(l.types, splitIDs(v)...)
		case "epic":
			l.epic = v
		case "query":
			l.query = v
		}
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, val, hasVal := strings.Cut(a, "=")
		if key, ok := listValueFlags[name]; ok {
			if !hasVal {
				if i+1 >= len(args) {
					return l, errors.New(a)
				}
				i++
				val = args[i]
			}
			set(key, val)
			continue
		}
		switch a {
		case "-h", "--help":
			l.help = true
		case "--json":
			l.json = true
		case "-a", "--all":
			l.all = true
		case "--ready":
			l.ready = true
		case "--no-group":
			l.noGroup = true
		default:
			return l, errors.New(a) // лишнее слово или неизвестный флаг
		}
	}
	if l.noGroup && len(l.groups) > 0 {
		return l, errListConflict
	}
	return l, nil
}

// listJSON — задача в выводе bdv list --json.
type listJSON struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Status   string   `json:"status"`
	Priority int      `json:"priority"`
	Type     string   `json:"type"`
	Parent   string   `json:"parent,omitempty"`
	Groups   []string `json:"groups"`
	// Ready — задача открыта и открытых блокеров нет: её можно брать.
	Ready bool `json:"ready"`
	// Waits — открытые блокеры (Forest.BlockedBy).
	Waits []string `json:"waits,omitempty"`
}

// runList выполняет bdv list; код выхода: 0 — успех (и пустой список), 1 — ошибка bd,
// 2 — неверные аргументы.
func runList(args []string, src listSource, stdout, stderr io.Writer, t *i18n.Catalog) int {
	l, err := parseListArgs(args)
	if err != nil {
		msg := t.ErrUnknownFlag(err.Error())
		if errors.Is(err, errListConflict) {
			msg = t.ListConflict
		}
		fmt.Fprintf(stderr, "bdv list: %s\n%s\n", msg, t.ListUsage)
		return 2
	}
	if l.help {
		fmt.Fprintln(stdout, t.ListUsage)
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), groupTimeout)
	defer cancel()
	issues, err := src.List(ctx)
	if err != nil {
		return cliFail(stderr, "list", err)
	}
	f := tree.Build(issues)
	var inEpic map[string]bool
	if l.epic != "" {
		ids, err := resolveIDs(f, []string{l.epic}, t)
		if err != nil {
			return cliFail(stderr, "list", err)
		}
		inEpic = map[string]bool{}
		for _, is := range f.Tickets(ids[0]) {
			inEpic[is.ID] = true
		}
	}
	// Закрытые — с --all или если их статус запрошен явно; служебные события — по --type.
	o := tree.Options{ShowClosed: l.all || slices.Contains(l.statuses, "closed"),
		ShowEvents: slices.Contains(l.types, "event"), Query: l.query}
	keep := func(is *bd.Issue) bool {
		groups := tree.LabelGroupsOf(is)
		switch {
		case inEpic != nil && !inEpic[is.ID],
			len(l.statuses) > 0 && !slices.Contains(l.statuses, is.Status),
			len(l.types) > 0 && !slices.Contains(l.types, is.IssueType),
			l.noGroup && len(groups) > 0,
			len(l.groups) > 0 && !slices.ContainsFunc(groups, func(g string) bool { return slices.Contains(l.groups, g) }),
			l.ready && !ready(f, is):
			return false
		}
		return true
	}
	rows := tree.Flat(f, o, keep)
	if l.json {
		out := []listJSON{}
		for _, r := range rows {
			is := r.Issue
			groups := tree.LabelGroupsOf(is)
			if groups == nil {
				groups = []string{}
			}
			out = append(out, listJSON{ID: is.ID, Title: is.Title, Status: is.Status, Priority: is.Priority,
				Type: is.IssueType, Parent: f.ParentID(is.ID), Groups: groups, Ready: ready(f, is),
				Waits: f.BlockedBy(is.ID)})
		}
		return writeJSON(stdout, out)
	}
	if len(rows) == 0 {
		fmt.Fprintln(stdout, t.ListNoTasks)
		return 0
	}
	tw := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	for _, r := range rows {
		is := r.Issue
		extra := ""
		if g := tree.LabelGroupsOf(is); len(g) > 0 {
			extra = "# " + strings.Join(g, ", ")
		}
		if w := f.BlockedBy(is.ID); len(w) > 0 && is.Status != "closed" {
			extra = strings.TrimSpace(extra + "  " + card.BlockedMark + " " + card.CleanLine(strings.Join(w, ", ")))
		}
		fmt.Fprintf(tw, "%s P%d\t%s\t%s\t%s\n", card.StatusIcon(is.Status), is.Priority,
			card.CleanLine(is.ID), card.CleanLine(is.Title), extra)
	}
	_ = tw.Flush()
	return 0
}

// ready — задачу можно брать: открыта и открытых блокеров нет (как Ready у тикетов).
func ready(f *tree.Forest, is *bd.Issue) bool {
	return is.Status == "open" && !f.Waiting(is.ID)
}

// cliFail — ошибка подкоманды cmd в stderr: у ошибки bd — первая строка; код 1.
func cliFail(w io.Writer, cmd string, err error) int {
	var be *bd.Error
	if errors.As(err, &be) {
		fmt.Fprintf(w, "bdv %s: %s\n", cmd, be.FirstLine())
	} else {
		fmt.Fprintf(w, "bdv %s: %v\n", cmd, err)
	}
	return 1
}
