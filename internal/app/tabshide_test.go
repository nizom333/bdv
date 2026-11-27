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

// Вкладка Решений видна, только если в ней есть строки при нынешних фильтрах: одни
// закрытые решения без c — вкладки нет, c показывает её.
func TestDecisionsTabFollowsFilters(t *testing.T) {
	h := newHarness(t, `[{"id":"d1","title":"Выбрали SQLite","status":"closed","priority":2,"issue_type":"decision",
 "created_at":"2026-11-01T10:00:00Z","updated_at":"2026-11-01T10:00:00Z"},
 {"id":"t1","title":"Задача","status":"open","priority":2,"issue_type":"task",
 "created_at":"2026-11-01T10:00:00Z","updated_at":"2026-11-01T10:00:00Z"}]`)
	if bar := h.tabBar(); strings.Contains(bar, "Decisions") {
		t.Fatalf("закрытые решения без c: вкладка видна: %q", bar)
	}
	h.keys("c")
	if bar := h.tabBar(); !strings.Contains(bar, "Decisions 1") {
		t.Fatalf("c: нет вкладки решений: %q", bar)
	}
}

// Память или Шаблоны не прочитались — вкладка видна, и в ней ошибка: иначе сбой
// никто бы не заметил.
func TestFailedExtraTabShown(t *testing.T) {
	h := prepareHarness(t, fixtureMain)
	h.fake.Fail("memories", "memories: boom", 1)
	h.start()
	if bar := h.tabBar(); !strings.Contains(bar, "Memory") {
		t.Fatalf("упавшая Память скрыта: %q", bar)
	}
	h.keys("]", "]")
	h.wantTab("memory")
	h.wantView("memories not loaded")
}
