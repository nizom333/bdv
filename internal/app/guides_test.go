package app

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/nizom333/bdv/internal/tree"
)

// fixtureGuides — эпик e: подзадача e.1 со своими e.1.1 и e.1.2, и e.2; отдельная z.
const fixtureGuides = `[
{"id":"e","title":"Эпик","status":"open","priority":1,"issue_type":"epic","created_at":"2026-11-01T10:00:00Z"},
{"id":"e.1","title":"Форма","status":"open","priority":1,"issue_type":"task","parent":"e","created_at":"2026-11-02T10:00:00Z"},
{"id":"e.1.1","title":"Поля","status":"open","priority":1,"issue_type":"task","parent":"e.1","created_at":"2026-11-03T10:00:00Z"},
{"id":"e.1.2","title":"Кнопка","status":"open","priority":1,"issue_type":"task","parent":"e.1","created_at":"2026-11-04T10:00:00Z"},
{"id":"e.2","title":"Тексты","status":"open","priority":1,"issue_type":"task","parent":"e","created_at":"2026-11-05T10:00:00Z"},
{"id":"z","title":"Отдельная","status":"open","priority":1,"issue_type":"task","created_at":"2026-11-06T10:00:00Z"}
]`

// Дерево задач рисует отступы линиями: связка «├─»/«└─», у листа она продолжается до
// иконки, вертикаль «│» — под предком, пока у него есть дети ниже. Корни — без линий.
func TestTreeGuides(t *testing.T) {
	h := newFlatHarness(t, fixtureGuides)
	var got []string
	for _, l := range h.treeLines() {
		if l = strings.TrimRight(l, " "); l != "" {
			got = append(got, l)
		}
	}
	want := []string{
		" ▾ ○ P1 e Эпик",
		" ├─▾ ○ P1 e.1 Форма",
		" │ ├── ○ P1 e.1.1 Поля",
		" │ └── ○ P1 e.1.2 Кнопка",
		" └── ○ P1 e.2 Тексты",
		"   ○ P1 z Отдельная",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("tree:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// Путь к выбранной строке горит цветом текста, остальные линии — серые (Muted темы).
func TestTreeGuidesActivePath(t *testing.T) {
	lipgloss.SetColorProfile(termenv.ANSI256)
	defer lipgloss.SetColorProfile(termenv.Ascii)
	h := newFlatHarness(t, fixtureGuides)
	selectID(h, "e.1.2")
	gs := tree.Guides(h.m.rows, h.m.cursor)
	line := func(id string) string {
		for i, r := range h.m.rows {
			if !r.IsGroup && r.Issue.ID == id {
				return h.m.treeLine(r, gs[i], i == h.m.cursor, true, 60)
			}
		}
		t.Fatalf("нет строки %s", id)
		return ""
	}
	grey := strings.Join(sgrBefore(t, line("e.2"), "└"), ";")
	if lit := strings.Join(sgrBefore(t, line("e.1.2"), "└"), ";"); lit == grey {
		t.Fatalf("связка выбранной строки серая, как у e.2: %q", lit)
	}
	if lit := strings.Join(sgrBefore(t, line("e.1"), "├"), ";"); lit == grey {
		t.Fatalf("связка предка на пути серая: %q", lit)
	}
	// На выбранной строке и вертикаль не на пути — цветом её текста: серый на фоне
	// выделения в светлых темах не виден.
	if got := sgrBefore(t, line("e.1.2"), "│"); strings.Contains(strings.Join(got, ";"), grey) {
		t.Fatalf("вертикаль на выбранной строке серая: %q", got)
	}
}

// На строке-контексте (родитель, оставленный R или поиском) строка приглушена, но
// горящий путь — нет: он ведёт к выбору и должен быть виден.
func TestTreeGuidesLitOnContextRow(t *testing.T) {
	lipgloss.SetColorProfile(termenv.ANSI256)
	defer lipgloss.SetColorProfile(termenv.Ascii)
	h := newFlatHarness(t, fixtureGuides)
	selectID(h, "e.1.2")
	gs := tree.Guides(h.m.rows, h.m.cursor)
	for i, r := range h.m.rows {
		if r.IsGroup || r.Issue.ID != "e.1" {
			continue
		}
		r.Context = true
		line := h.m.treeLine(r, gs[i], false, true, 60)
		if faintSGR(sgrBefore(t, line, "├")) {
			t.Fatalf("горящая связка приглушена на строке-контексте: %q", line)
		}
		return
	}
	t.Fatal("нет строки e.1")
}
