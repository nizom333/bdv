package app

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// Верхняя строка — проект и вкладки; счётчики статусов — в заголовке списка «Задачи».
func TestTopLineProjectAndTabs(t *testing.T) {
	h := newHarness(t, fixtureMain, func(o *Options) { o.Project = "demo-app" })
	h.send(tea.WindowSizeMsg{Width: 200, Height: 40}) // рамка списка 60: числа словами
	top := h.viewLines()[0]
	if !strings.HasPrefix(strings.TrimSpace(top), "demo-app") || !strings.Contains(top, "Tasks") ||
		strings.Contains(top, "open") || strings.Index(top, "demo-app") > strings.Index(top, "Tasks") {
		t.Fatalf("верхняя строка %q", top)
	}
	if tt := h.treeTitle(); !strings.Contains(tt, "Tasks (") || !strings.Contains(tt, "◐ 1 in progress · ○ 4 open · ⊘ 1 waiting") {
		t.Fatalf("заголовок списка %q", tt)
	}
	// Вторая строка — уже не вкладки.
	if strings.Contains(h.viewLines()[1], "Specs") {
		t.Fatalf("вкладки всё ещё на второй строке:\n%s", h.view())
	}
}

// Узкая рамка списка — счётчики только значками и числами.
func TestTreeTitleCompactCounts(t *testing.T) {
	h := newHarness(t, fixtureMain)
	h.send(tea.WindowSizeMsg{Width: 80, Height: 24})
	if tt := h.treeTitle(); !strings.Contains(tt, "◐ 1 ○ 4 ⊘ 1") {
		t.Fatalf("заголовок списка в 80 колонок %q", tt)
	}
}

// Не влезают все слова — первые пункты словами, остальные значками, сколько поместится.
func TestTreeTitlePartialWords(t *testing.T) {
	h := newHarness(t, fixtureMain)
	if tt := h.treeTitle(); !strings.Contains(tt, "◐ 1 in progress") || !strings.Contains(tt, "⊘ 1") {
		t.Fatalf("заголовок в 120 колонок %q", tt)
	}
}

// В справке — легенда значков статусов.
func TestHelpStatusLegend(t *testing.T) {
	h := newHarness(t, fixtureMain)
	h.keys("?")
	h.wantView("◐ in progress", "○ open", "● blocked", "❄ deferred", "✓ closed", "⊘ waiting")
}
