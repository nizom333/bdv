package tree

import (
	"slices"

	"github.com/nizom333/bdv/internal/bd"
)

// Набор работ — тикеты эпика или своя группа (метка group:<имя>) по порядку выполнения
// (TicketRow): его показывает bdv group show/next, по нему идёт очередь, у него
// прогресс и следующая готовая задача.

// SetKind — вид набора; строкой он же в файле очереди и в bdv group show --json.
type SetKind string

const (
	EpicSet  SetKind = "epic"  // тикеты эпика
	GroupSet SetKind = "group" // своя группа
)

// Set — набор работ. Нулевой (набора нет) — 0 из 0 и Next nil: вызывающему, которому
// нужен только прогресс, ok можно не смотреть.
type Set struct {
	Kind  SetKind
	Name  string // ID эпика или имя группы
	Title string // заголовок эпика; у группы ""
	Rows  []TicketRow
}

// Set — набор вида kind с именем name; ok=false — его нет (или лес не загружен: f nil).
// Эпик — любая задача с таким ID: тикеты — её дети; вид не EpicSet — своя группа.
func (f *Forest) Set(kind SetKind, name string) (Set, bool) {
	if f == nil {
		return Set{}, false
	}
	if kind == EpicSet {
		is, ok := f.Issue(name)
		if !ok {
			return Set{}, false
		}
		return Set{Kind: EpicSet, Name: name, Title: is.Title, Rows: f.TicketTree(name)}, true
	}
	if !slices.Contains(f.LabelGroups(), name) {
		return Set{}, false
	}
	return Set{Kind: GroupSet, Name: name, Rows: f.LabelGroupTree(name)}, true
}

// FindSet — набор по одному имени (bdv group show/next): ID эпика (issue_type epic) —
// его тикеты, иначе своя группа; ok=false — ни того, ни другого.
func (f *Forest) FindSet(name string) (Set, bool) {
	if f == nil {
		return Set{}, false
	}
	if is, ok := f.Issue(name); ok && is.IssueType == "epic" {
		return f.Set(EpicSet, name)
	}
	return f.Set(GroupSet, name)
}

// Progress — сколько задач набора закрыто и сколько всего.
func (s Set) Progress() (done, total int) {
	for _, r := range s.Rows {
		total++
		if r.Issue.Status == "closed" {
			done++
		}
	}
	return done, total
}

// Next — первая задача набора, которую можно брать, по порядку выполнения; nil — нет.
func (s Set) Next() *bd.Issue { return NextReady(s.Rows) }
