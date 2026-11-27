package app

import (
	"slices"
	"testing"
)

// C копирует команду агенту для выбранной задачи — как её отправило бы окно агента:
// /implement <id>, для эпика /implement-spec <id>; без claude — шаблоны по умолчанию.
func TestCopyCommand(t *testing.T) {
	h := newHarness(t, fixtureMain, func(o *Options) { o.InitialID = "ep.1" })
	h.keys("C")
	h.wantStatus("copied: /implement ep.1")
	h.wantNoStatus("copied ID")
	h.keys("k") // эпик ep над ep.1
	h.wantSelected("ep")
	h.keys("C")
	if want := []string{"/implement ep.1", "/implement-spec ep"}; !slices.Equal(h.copied, want) {
		t.Fatalf("copied %q, want %q", h.copied, want)
	}
}

// Не на задаче (запись памяти) копировать нечего — подсказка, буфер не трогается.
func TestCopyCommandNotIssue(t *testing.T) {
	h := filledSpecs(t)
	h.keys("[", "[") // Память
	h.wantTab("memory")
	h.keys("C")
	if len(h.copied) != 0 {
		t.Fatalf("copied %q", h.copied)
	}
	h.wantStatus("nothing to copy")
}
