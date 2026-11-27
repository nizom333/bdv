package app

import (
	"strings"
	"testing"

	"github.com/nizom333/bdv/internal/view"
)

// Пустые Решения, Шаблоны и Память в строке вкладок не видны и в [ ] пропускаются.
func TestEmptyTabsHidden(t *testing.T) {
	h := newHarness(t, fixtureMain) // без решений, памяти и шаблонов
	bar := h.tabBar()
	for _, name := range []string{"Decisions", "Memory", "Templates", "Formulas"} {
		if strings.Contains(bar, name) {
			t.Fatalf("пустая вкладка %s видна: %q", name, bar)
		}
	}
	h.keys("]")
	h.wantTab("specs")
	h.keys("]")
	h.wantTab("tasks")
}

// Вкладка с записями видна сразу после запуска: Память и Шаблоны читаются в фоне,
// не дожидаясь входа во вкладку. Подпись в заголовке панели объясняет, что это.
func TestFilledTabsShown(t *testing.T) {
	h := prepareHarness(t, fixtureSpecs)
	h.fake.SetMemories(fixtureMemories)
	h.fake.SetFormulas(fixtureFormulas)
	h.fake.SetTemplates(fixtureTemplates)
	h.start()
	bar := h.tabBar()
	for _, name := range []string{"Decisions 1", "Memory 2", "Templates 3"} {
		if !strings.Contains(bar, name) {
			t.Fatalf("нет %q в строке вкладок: %q", name, bar)
		}
	}
	h.keys("]", "]")
	h.wantTab("decisions")
	if tt := h.treeTitle(); !strings.Contains(tt, "why it was done this way") {
		t.Fatalf("заголовок решений %q", tt)
	}
	h.keys("]", "]")
	h.wantTab("templates")
	if tt := h.treeTitle(); !strings.Contains(tt, "Templates (3)") {
		t.Fatalf("заголовок шаблонов %q", tt)
	}
}

// Активная вкладка видна, даже если опустела: вкладка не пропадает из-под курсора.
func TestActiveEmptyTabStays(t *testing.T) {
	h := newHarness(t, fixtureMain, func(o *Options) { o.View = &viewDecisions })
	h.wantTab("decisions")
	if !strings.Contains(h.tabBar(), "Decisions") {
		t.Fatalf("активная пустая вкладка скрыта: %q", h.tabBar())
	}
	h.keys("[")
	h.wantTab("specs")
	if strings.Contains(h.tabBar(), "Decisions") {
		t.Fatalf("после ухода пустая вкладка видна: %q", h.tabBar())
	}
}

var viewDecisions = view.State{Tab: "decisions", GroupByPriority: true}
