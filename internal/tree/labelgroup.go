package tree

import (
	"errors"
	"slices"
	"strings"
	"unicode"

	"github.com/nizom333/bdv/internal/bd"
)

// Своя группа задач — метка bd «group:<имя>» (не путать с группами по приоритету
// GroupKey): её видят и bd, и агенты (bd list --label group:<имя>), задача может
// быть в нескольких группах. Во вкладке Specs группы идут перед эпиками.

// GroupLabelPrefix — префикс метки своей группы; он же — префикс ключа строки группы
// во вкладке Specs (LabelGroupKey): ID задач bd двоеточия не содержат.
const GroupLabelPrefix = "group:"

// GroupLabel — метка группы name.
func GroupLabel(name string) string { return GroupLabelPrefix + name }

// LabelGroupKey — ключ строки группы name во вкладке Specs.
func LabelGroupKey(name string) string { return GroupLabelPrefix + name }

// ParseLabelGroupKey — имя группы из ключа строки (или метки); ok=false — не группа.
func ParseLabelGroupKey(key string) (string, bool) {
	name, ok := strings.CutPrefix(key, GroupLabelPrefix)
	return name, ok && name != ""
}

// ErrGroupName — недопустимое имя группы.
var ErrGroupName = errors.New("group name: letters, digits and - _ . / only")

// CheckGroupName — имя годится для метки: непустое, из букв, цифр и «- _ . /»,
// не начинается с «-» (иначе bd примет его за флаг).
func CheckGroupName(name string) error {
	if name == "" || strings.HasPrefix(name, "-") {
		return ErrGroupName
	}
	for _, r := range name {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("-_./", r) {
			return ErrGroupName
		}
	}
	return nil
}

// LabelGroupsOf — имена групп задачи, по алфавиту. Метка с недопустимым именем
// (CheckGroupName: пробелы, управляющие символы) группой не считается: имя выводится
// в терминал как есть.
func LabelGroupsOf(is *bd.Issue) []string {
	var out []string
	for _, l := range is.Labels {
		if name, ok := ParseLabelGroupKey(l); ok && CheckGroupName(name) == nil && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// LabelGroups — имена всех групп леса, по алфавиту.
func (f *Forest) LabelGroups() []string {
	seen := map[string]bool{}
	var out []string
	for _, is := range f.byID {
		for _, name := range LabelGroupsOf(is) {
			if !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
		}
	}
	slices.Sort(out)
	return out
}

// LabelGroupTickets — задачи группы name в порядке соседей дерева (статус, приоритет,
// created_at, ID). Закрытые входят: по ним считается прогресс.
func (f *Forest) LabelGroupTickets(name string) []*bd.Issue {
	label := GroupLabel(name)
	var out []*bd.Issue
	for _, is := range f.byID {
		if slices.Contains(is.Labels, label) {
			out = append(out, is)
		}
	}
	sortIssues(out)
	return out
}

// LabelGroupProgress — сколько задач группы закрыто и сколько всего.
func (f *Forest) LabelGroupProgress(name string) (done, total int) {
	return progressOf(f.LabelGroupTickets(name))
}

func progressOf(tickets []*bd.Issue) (done, total int) {
	for _, t := range tickets {
		total++
		if t.Status == "closed" {
			done++
		}
	}
	return done, total
}

// groupStatus — статус группы для иконки строки: в работе, если что-то в работе;
// закрыта, если закрыто всё; иначе открыта.
func groupStatus(tickets []*bd.Issue) string {
	st := "closed"
	for _, t := range tickets {
		switch t.Status {
		case "in_progress":
			return "in_progress"
		case "closed":
		default:
			st = "open"
		}
	}
	return st
}

// LabelGroupRows — строки групп для вкладки Specs: задача-пустышка с ключом
// LabelGroupKey, именем в Title и статусом группы. Закрытая группа (всё сделано)
// видна только с c (o.ShowClosed); запрос ищет по имени.
func LabelGroupRows(f *Forest, o Options) []Row {
	q := normQuery(o)
	var rows []Row
	for _, name := range f.LabelGroups() {
		st := groupStatus(f.LabelGroupTickets(name))
		if st == "closed" && !o.ShowClosed {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(name), q) {
			continue
		}
		rows = append(rows, Row{Issue: &bd.Issue{ID: LabelGroupKey(name), Title: name, Status: st}})
	}
	return rows
}

// LabelGroupTree — задачи группы name по порядку выполнения, как тикеты спеки (TicketTree).
func (f *Forest) LabelGroupTree(name string) []TicketRow {
	return f.ticketTreeOf(f.LabelGroupTickets(name))
}

// NextReady — первая задача, которую можно брать (Ready), в порядке дерева; nil — нет.
func NextReady(rows []TicketRow) *bd.Issue {
	for _, r := range rows {
		if r.Ready {
			return r.Issue
		}
	}
	return nil
}
