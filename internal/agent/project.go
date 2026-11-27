package agent

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"
)

// Project — сессии Claude Code и записи отправок одного проекта: какие сессии его,
// куда bdv отправил задачу, что отправлено в сессию, какие сессии закрыты. Окно агента,
// карточка и вкладка «Сессии» спрашивают это здесь, а не сводят записи с claude agents
// сами.
type Project struct {
	root string
	ds   []Dispatch // записи отправок проекта, от старых к новым
	accs []Account  // все аккаунты, со скрытыми
}

// NewProject — проект с корнем root, его записями отправок ds (от старых к новым) и
// всеми аккаунтами accs.
func NewProject(root string, ds []Dispatch, accs []Account) Project {
	return Project{root: root, ds: ds, accs: accs}
}

// Sessions — сессии списка l, работающие в проекте: в корне или подпапке (worktree,
// вложенные пакеты), по пути корня или настоящему, без символьных ссылок (cwd сессий
// claude agents — настоящие пути). Порядок списка сохраняется.
func (p Project) Sessions(l Listing) []Session {
	realRoot := ""
	if r, err := filepath.EvalSymlinks(p.root); err == nil {
		realRoot = r
	}
	var out []Session
	for _, s := range l.Sessions {
		if inDir(s.Cwd, p.root) || inDir(s.Cwd, realRoot) {
			out = append(out, s)
		}
	}
	return out
}

// TaskDispatch — последняя отправка задачи issue: куда bdv её отправил (или где
// запустил для неё сессию); ok=false — не отправлял.
func (p Project) TaskDispatch(issue string) (Dispatch, bool) {
	if issue == "" {
		return Dispatch{}, false
	}
	return FindDispatch(p.ds, issue)
}

// LastTask — последняя отправка в сессию s: какую задачу bdv отправил в неё последней.
func (p Project) LastTask(s Session) (Dispatch, bool) { return LatestFor(p.ds, s) }

// Tasks — задачи, которые bdv отправлял в сессию s, без повторов, новые выше.
func (p Project) Tasks(s Session) []string {
	ds := slices.Clone(p.ds)
	slices.SortStableFunc(ds, func(a, b Dispatch) int { return b.At.Compare(a.At) })
	var out []string
	for _, d := range ds {
		if d.Matches(s) && !slices.Contains(out, d.Issue) {
			out = append(out, d.Issue)
		}
	}
	return out
}

// ClosedSession — закрытая сессия: её больше нет в claude agents, а запись bdv о ней есть.
type ClosedSession struct {
	Session Session  // сессия из записи: аккаунт, id, имя, папка; фоновая без sessionId — Route по id
	Last    Dispatch // её последняя запись
}

// Closed — сессии из записей bdv, которых нет среди живых списка l: последняя запись
// на каждую, новые выше. asked — аккаунты, которые опрашивались для l; аккаунт, который
// не опрашивался (скрыт) или не ответил, — его сессии могут быть живы: закрытыми не
// считаются.
func (p Project) Closed(l Listing, asked []Account) []ClosedSession {
	ok := map[string]bool{}
	for _, a := range asked {
		ok[a.Dir] = true
	}
	for _, e := range l.Errors {
		ok[e.Account.Dir] = false
	}
	latest := map[string]Dispatch{}
	var order []string
	for _, d := range p.ds {
		if !ok[d.Account] || slices.ContainsFunc(l.Sessions, d.Matches) {
			continue
		}
		k := d.Account + "|" + d.SessionID + "|" + d.ID
		prev, seen := latest[k]
		if !seen {
			order = append(order, k)
		}
		if !seen || !d.At.Before(prev.At) {
			latest[k] = d
		}
	}
	slices.SortStableFunc(order, func(a, b string) int { return latest[b].At.Compare(latest[a].At) })
	var out []ClosedSession
	for _, k := range order {
		d := latest[k]
		acc, ok := p.Account(d.Account)
		if !ok {
			acc = Account{Dir: d.Account, Name: FolderName(d.Account)}
		}
		s := Session{Account: acc, SessionID: d.SessionID, ID: d.ID, Name: d.Name, Cwd: cmp.Or(d.Cwd, p.root)}
		if d.SessionID == "" && d.ID != "" {
			// Фоновая без sessionId: поднять её можно только по id.
			s.Route = Route{Kind: Background, Target: d.ID}
		}
		out = append(out, ClosedSession{Session: s, Last: d})
	}
	return out
}

// Account — аккаунт с папкой dir (и скрытый); ok=false — его больше нет.
func (p Project) Account(dir string) (Account, bool) {
	for _, a := range p.accs {
		if a.Dir == dir {
			return a, true
		}
	}
	return Account{}, false
}

// inDir — папка cwd внутри root (или она сама).
func inDir(cwd, root string) bool {
	if root == "" || cwd == "" {
		return false
	}
	cwd, root = filepath.Clean(cwd), filepath.Clean(root)
	return cwd == root || strings.HasPrefix(cwd, root+string(filepath.Separator))
}
