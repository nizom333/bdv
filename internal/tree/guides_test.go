package tree

import (
	"strings"
	"testing"
)

// guideText — линии строк: «[» и «]» вокруг горящих символов.
func guideText(gs [][]Guide) string {
	var out []string
	for _, cells := range gs {
		var sb strings.Builder
		for _, c := range cells {
			for i, r := range []rune(c.Text) {
				lit := c.Vert && i == 0 || c.Tail && i == 1
				if lit {
					sb.WriteString("[" + string(r) + "]")
				} else {
					sb.WriteRune(r)
				}
			}
		}
		out = append(out, sb.String())
	}
	return strings.Join(out, "\n")
}

func rowsOf(depths ...int) []Row {
	var rs []Row
	for _, d := range depths {
		rs = append(rs, Row{Depth: d})
	}
	return rs
}

// Линии по уровням: связка «├─» у строки, за которой у родителя есть ещё дети, «└─»
// у последней; вертикаль «│ » тянется под предком, пока у него есть следующие дети.
// Корни и заголовки групп — без линий. Выбора нет (cur -1) — ничего не горит.
func TestGuides(t *testing.T) {
	rows := rowsOf(0, 1, 2, 2, 1, 0, 1)
	rows = append([]Row{{IsGroup: true}}, rows...)
	got := guideText(Guides(rows, -1))
	want := strings.Join([]string{
		"",     // заголовок группы
		"",     // a
		"├─",   // a.1
		"│ ├─", // a.1.1
		"│ └─", // a.1.2
		"└─",   // a.2
		"",     // b
		"└─",   // b.1
	}, "\n")
	if got != want {
		t.Fatalf("guides:\n%s\nwant:\n%s", got, want)
	}
}

// Путь к выбранной строке горит: вертикаль под каждым предком от него до следующего
// предка на пути, связки предков на пути и самой строки — целиком; у соседей выше на
// пути горит только вертикальная черта их связки. Ниже выбранной — не горит.
func TestGuidesActivePath(t *testing.T) {
	rows := rowsOf(0, 1, 2, 2, 2, 1, 1)
	// 0 a, 1 a.1, 2 a.1.1, 3 a.1.2 (выбрана), 4 a.1.3, 5 a.2, 6 a.3
	got := guideText(Guides(rows, 3))
	want := strings.Join([]string{
		"",
		"[├][─]",   // a.1 — предок на пути: путь сворачивает в него
		"│ [├]─",   // a.1.1 — сосед выше на пути; вертикаль a дальше a.1 не горит
		"│ [├][─]", // выбранная a.1.2
		"│ └─",       // ниже выбранной
		"├─",
		"└─",
	}, "\n")
	if got != want {
		t.Fatalf("guides:\n%s\nwant:\n%s", got, want)
	}
}

// Строка глубже, чем есть предков (дерево без промежуточных строк): недостающие клетки
// пустые, без паники.
func TestGuidesMissingAncestor(t *testing.T) {
	got := guideText(Guides(rowsOf(0, 2), 1))
	if got != "\n  [└][─]" && got != "\n  └─" {
		t.Fatalf("guides: %q", got)
	}
}

// В режиме групп корни — глубины 1 под заголовком группы: у них линий нет, как у
// корней без групп; у их детей линии те же, со сдвигом на уровень.
func TestGuidesGrouped(t *testing.T) {
	g := Row{IsGroup: true}
	rows := []Row{g, {Depth: 1}, g, {Depth: 1}, {Depth: 2}, {Depth: 3}, {Depth: 3}, {Depth: 2}, g, {Depth: 1}}
	got := guideText(Guides(rows, 6))
	want := strings.Join([]string{
		"", "  ", "", "  ",
		"  [├][─]",
		"  │ [├]─",
		"  │ [└][─]",
		"  └─",
		"", "  ",
	}, "\n")
	if got != want {
		t.Fatalf("guides:\n%s\nwant:\n%s", got, want)
	}
}
