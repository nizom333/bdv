package tree

// Guide — клетка линий дерева перед строкой, на месте отступа одного уровня: две
// колонки, «│ », «├─», «└─» или «  ». Vert — горит первая (вертикаль или связка), Tail
// — вторая (хвост «─»): клетка на пути к выбранной строке.
type Guide struct {
	Text       string
	Vert, Tail bool
}

// Guides — линии дерева для строк rows (видимых, по порядку): у строки глубины d —
// d клеток. Клетка уровня L < d — вертикаль «│ » под предком глубины L, если у него
// ниже ещё есть соседи, иначе пусто; клетка уровня d — связка самой строки: «├─» или
// «└─» у последнего ребёнка. Корни (строки без предка-задачи, в режиме групп — глубины
// 1) и заголовки групп — без линий, их колонка пустая. Горит путь к строке
// cur (−1 — выбора нет): вертикаль под каждым её предком от него до следующего предка
// на пути, связки предков на пути и её самой целиком.
func Guides(rows []Row, cur int) [][]Guide {
	n := len(rows)
	// last — у строки нет следующего соседа: ниже до строки мельче, заголовка группы или
	// конца нет строки той же глубины. Проход снизу: later[d] — ниже есть строка глубины d.
	last := make([]bool, n)
	var later []bool
	for i := n - 1; i >= 0; i-- {
		if rows[i].IsGroup {
			later = later[:0]
			continue
		}
		d := rows[i].Depth
		for len(later) <= d {
			later = append(later, false)
		}
		last[i] = !later[d]
		later[d] = true
		clear(later[d+1:])
	}
	// parent — ближайший предок строки (−1 — корень): проход сверху со стеком предков.
	parent := make([]int, n)
	var stack []int
	for i, r := range rows {
		parent[i] = -1
		if r.IsGroup {
			stack = stack[:0]
			continue
		}
		for len(stack) > 0 && rows[stack[len(stack)-1]].Depth >= r.Depth {
			stack = stack[:len(stack)-1]
		}
		if len(stack) > 0 {
			parent[i] = stack[len(stack)-1]
		}
		stack = append(stack, i)
	}
	// path[l] — предок выбранной строки глубины l (path[Depth] — она сама).
	var path []int
	if cur >= 0 && cur < n && !rows[cur].IsGroup {
		path = make([]int, rows[cur].Depth+1)
		for l := range path {
			path[l] = -1
		}
		for j, l := cur, rows[cur].Depth; j >= 0 && l >= 0; j, l = parent[j], l-1 {
			path[l] = j
		}
	}
	out := make([][]Guide, n)
	for i, r := range rows {
		if r.IsGroup || r.Depth == 0 {
			continue
		}
		cells := make([]Guide, r.Depth)
		// Клетки справа налево: своя связка, затем по предкам вверх (a — строка уровня l;
		// −1 — предка в строках нет, клетка пустая).
		for l, a := r.Depth, i; l >= 1; l-- {
			c := &cells[l-1]
			switch {
			case a < 0 || parent[a] < 0:
				c.Text = "  " // колонка корня: корни без линий
			case l < r.Depth && last[a]:
				c.Text = "  "
			case l < r.Depth:
				c.Text = "│ "
			case last[i]:
				c.Text = "└─"
			default:
				c.Text = "├─"
			}
			// Клетка уровня l на пути: между предком пути глубины l−1 и предком глубины l.
			if l < len(path) && path[l-1] >= 0 && path[l-1] < i && i <= path[l] && c.Text != "  " {
				c.Vert = true
				c.Tail = i == path[l]
			}
			if a >= 0 {
				a = parent[a]
			}
		}
		out[i] = cells
	}
	return out
}
