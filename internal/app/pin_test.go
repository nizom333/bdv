package app

import (
	"slices"
	"strconv"
	"strings"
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

// Закреплённая ссылкой задача видна, пока на ней выбор: ушёл выбор — она снова под
// фильтрами. В числа заголовка закрепление не входит.
func TestPinReleasedOnMove(t *testing.T) {
	h := newFlatHarness(t, fixtureMain)
	// Children карточки ep: [1] ep.1, [2] ep.2 (закрыта).
	h.keys("2")
	h.wantSelected("ep.2")
	if tt := h.counts(); strings.Contains(tt, "✓") {
		t.Fatalf("закреплённая закрытая в числах: %q", tt)
	}
	h.keys("k")
	if slices.Contains(h.m.VisibleIDs(), "ep.2") {
		t.Fatalf("закрытая осталась после ухода выбора: %v", h.m.VisibleIDs())
	}
}

// Закреплённая задача внутри закрытого родителя (он виден только контекстом): выбор
// ушёл на родителя — закрепление снято, родитель пропал, а курсор и карточка стоят на
// одной и той же видимой строке.
func TestPinReleaseKeepsCursorConsistent(t *testing.T) {
	const fx = `[
{"id":"p","title":"Родитель","status":"closed","priority":2,"issue_type":"epic","created_at":"2026-11-01T10:00:00Z","updated_at":"2026-11-01T10:00:00Z"},
{"id":"p.1","title":"Ребёнок","status":"closed","priority":2,"issue_type":"task","parent":"p","created_at":"2026-11-02T10:00:00Z","updated_at":"2026-11-02T10:00:00Z"},
{"id":"o","title":"Открытая","status":"open","priority":2,"issue_type":"task","created_at":"2026-11-03T10:00:00Z","updated_at":"2026-11-03T10:00:00Z"}
]`
	h := newFlatHarness(t, fx, func(o *Options) { o.InitialID = "p.1" })
	h.wantSelected("p.1")
	h.keys("k")
	ids := h.m.VisibleIDs()
	if !slices.Contains(ids, h.m.SelectedID()) {
		t.Fatalf("выбрана %q, а в списке %v", h.m.SelectedID(), ids)
	}
	if r, ok := h.m.current(); !ok || r.Key() != h.m.SelectedID() {
		t.Fatalf("курсор на %v, выбор %q", r.Key(), h.m.SelectedID())
	}
}
