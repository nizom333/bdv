package app

import (
	"slices"
	"testing"
)

// Свои клавиши из настроек: действие откликается на новую клавишу, прежняя молчит;
// справка и подсказки показывают новые клавиши.
func TestCustomKeys(t *testing.T) {
	h := newHarness(t, fixtureMain, func(o *Options) {
		o.InitialID = "ep.1"
		o.Keys = map[string]string{"copy_command": "K", "toggle_closed": "C", "search": "F"}
	})
	h.keys("K")
	if !slices.Equal(h.copied, []string{"/implement ep.1"}) {
		t.Fatalf("K: copied %q", h.copied)
	}
	before := h.m.opts.ShowClosed
	h.keys("c") // прежняя клавиша закрытых — ничего
	if h.m.opts.ShowClosed != before {
		t.Fatal("c всё ещё переключает закрытые")
	}
	h.keys("C")
	if h.m.opts.ShowClosed == before {
		t.Fatal("C не переключил закрытые")
	}
	h.wantStatus("F search")
	h.wantNoStatus("/ search")
	h.keys("?")
	h.wantHelpEntry("K", "agent command")
	h.wantHelpEntry("C / e", "closed / events")
}

// Неверные записи в разделе keys пропускаются, bdv говорит о них в строке статуса.
func TestCustomKeysBad(t *testing.T) {
	h := newHarness(t, fixtureMain, func(o *Options) {
		o.Keys = map[string]string{"copy_id": "j"}
	})
	h.wantStatus("copy_id=j")
	h.keys("y")
	if len(h.copied) != 1 {
		t.Fatalf("y по умолчанию не копирует: %q", h.copied)
	}
}

// Справка из окна агента отмечает раздел окна, даже когда a и A переназначены.
func TestCustomKeysAgentHelpSection(t *testing.T) {
	h := newHarness(t, fixtureMain, func(o *Options) { o.Keys = map[string]string{"agent": "K"} })
	if got := h.m.t.HelpLeft[agentHelpSection(h.m.t)].Title; got != "Agent window · K, A" {
		t.Fatalf("раздел %q", got)
	}
}
