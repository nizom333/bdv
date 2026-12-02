package card

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/nizom333/bdv/internal/i18n"
)

// Подпись приоритета в каждом виде: короткая — для строк списков, полная — для
// заголовка группы и поля карточки. Вид по умолчанию ("") — код со словом.
func TestPrioText(t *testing.T) {
	en, ru := i18n.For(i18n.EN), i18n.For(i18n.RU)
	for _, c := range []struct {
		p           int
		f           string
		t           *i18n.Catalog
		short, long string
	}{
		{1, PrioCodeWord, en, "P1", "P1 · high"},
		{0, PrioCodeWord, ru, "P0", "P0 · критичный"},
		{1, PrioWords, ru, "высок", "высокий"},
		{3, PrioWords, ru, "низк ", "низкий"},
		{4, PrioWords, en, "later", "backlog"},
		{0, PrioBars, en, "▮▮▮▮", "▮▮▮▮ critical"},
		{3, PrioBars, en, "▮▯▯▯", "▮▯▯▯ low"},
		{4, PrioBars, ru, "▯▯▯▯", "▯▯▯▯ бэклог"},
		{2, PrioCode, en, "P2", "P2"},
		// Вне 0–4 — код в любом виде; короткий — добит до ширины подписей вида.
		{7, PrioWords, en, "P7   ", "P7"},
		{-1, PrioBars, en, "P-1 ", "P-1"},
		{9, PrioCodeWord, en, "P9", "P9"},
	} {
		if got := PrioText(c.p, c.f, c.t, true); got != c.short {
			t.Errorf("short %d %q = %q, want %q", c.p, c.f, got, c.short)
		}
		if got := PrioText(c.p, c.f, c.t, false); got != c.long {
			t.Errorf("long %d %q = %q, want %q", c.p, c.f, got, c.long)
		}
	}
}

// Короткие подписи одного вида — одной ширины: колонка в списке не прыгает.
func TestPrioShortSameWidth(t *testing.T) {
	for _, cat := range []*i18n.Catalog{i18n.For(i18n.EN), i18n.For(i18n.RU)} {
		for _, f := range []string{PrioCodeWord, PrioWords, PrioBars, PrioCode} {
			w := ansi.StringWidth(PrioText(0, f, cat, true))
			for _, p := range []int{1, 2, 3, 4, 7} {
				if got := ansi.StringWidth(PrioText(p, f, cat, true)); got != w {
					t.Errorf("%q P%d: width %d, want %d", f, p, got, w)
				}
			}
		}
	}
}

// Карточка: поле Priority — полной подписью, связи — короткой; вид из Input.
func TestCardPrioFormat(t *testing.T) {
	is := base()
	is.Priority = 1
	out, _ := render(Input{Issue: is, Blocks: []TicketLine{{Issue: iss("d-1")}}, PrioFormat: PrioWords})
	for _, s := range []string{"high", "○ med   d-1"} {
		if !contains(ansi.Strip(out), s) {
			t.Errorf("нет %q:\n%s", s, ansi.Strip(out))
		}
	}
}

func contains(s, sub string) bool { return strings.Contains(s, sub) }
