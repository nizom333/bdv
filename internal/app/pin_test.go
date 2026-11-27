package app

import (
	"slices"
	"strconv"
	"testing"

	"github.com/nizom333/bdv/internal/view"
)

// linkTo — клавиша 1–9 ссылки карточки на задачу id.
func (h *harness) linkTo(id string) string {
	h.t.Helper()
	i := slices.Index(h.m.links, id)
	if i < 0 || i > 8 {
		h.t.Fatalf("в карточке нет ссылки на %s: %v", id, h.m.links)
	}
	return strconv.Itoa(i + 1)
}

// Переход по ссылке 1–9 на задачу, скрытую фильтрами (закрытую, скрытого статуса),
// показывает её, не меняя фильтров: c, окно статусов и сохранённый вид — как были.
func TestLinkJumpKeepsFilters(t *testing.T) {
	var saved []view.State
	h := viewHarness(t, fixtureSpecs, &view.State{Tab: "specs", Hidden: []string{"open"}, GroupByPriority: true}, &saved)
	h.wantSelected("sp")
	h.keys(h.linkTo("sp.3")) // закрытый тикет
	h.wantTab("tasks")
	h.wantSelected("sp.3")
	if h.m.opts.ShowClosed {
		t.Fatal("переход включил закрытые")
	}
	h.keys("]")              // назад в Specs
	h.keys(h.linkTo("sp.1")) // тикет скрытого статуса open
	h.wantSelected("sp.1")
	if !h.m.opts.Hidden["open"] {
		t.Fatalf("переход снял скрытие open: %v", h.m.opts.Hidden)
	}
	for _, s := range saved {
		if s.ShowClosed || !slices.Contains(s.Hidden, "open") {
			t.Fatalf("переход записал фильтры в вид: %+v", s)
		}
	}
}

// bdv <id> на закрытой задаче: задача видна, но закрытые не включены.
func TestInitialIDKeepsFilters(t *testing.T) {
	h := newHarness(t, fixtureMain, func(o *Options) { o.InitialID = "ep.2" })
	h.wantSelected("ep.2")
	if h.m.opts.ShowClosed {
		t.Fatal("bdv <id> включил закрытые")
	}
}
