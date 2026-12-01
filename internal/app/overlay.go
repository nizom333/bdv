package app

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// overlay — что сейчас поверх главного экрана и забирает клавиши и мышь. Открыто одно:
// каждое открывается с главного экрана, а клавиши с открытым идут только ему. Справка
// (m.help) — не здесь: она бывает и поверх окон очереди и агента.
type overlay int

const (
	noOverlay   overlay = iota
	ovComment           // поле комментария (comment.go)
	ovGroup             // строка имени группы t/T (groups.go)
	ovSettings          // экран настроек (settings.go)
	ovQueue             // окно очереди (queue.go)
	ovAgent             // окно отправки агенту (agent.go)
	ovStatusWin         // окно статусов f (statuswin.go)
	ovBlocked           // окно «Сначала — обязательные задачи» (blocked.go)
)

// overlay — открытое поверх экрана. Порядок проверки — на случай, если флаги разошлись:
// тогда клавиши, мышь и вид всё равно берут одно и то же.
func (m Model) overlay() overlay {
	switch {
	case m.commenting:
		return ovComment
	case m.gp.open:
		return ovGroup
	case m.set.open:
		return ovSettings
	case m.qw.open:
		return ovQueue
	case m.ag.open:
		return ovAgent
	case m.statusWin.open:
		return ovStatusWin
	case m.blocked.open:
		return ovBlocked
	}
	return noOverlay
}

// boxOrigin — левый верхний угол рамки box по центру экрана.
func (m Model) boxOrigin(box []string) (x0, y0 int) {
	return max(0, (m.width-ansi.StringWidth(box[0]))/2), max(0, (m.height-len(box))/2)
}

// overMain — главный экран с рамкой box поверх, левым верхним углом в (x0, y0).
func (m Model) overMain(x0, y0 int, box []string) string {
	return overLines(m.mainView(), x0, y0, box)
}

// overLines — экран v с рамкой box поверх, левым верхним углом в (x0, y0); строки
// экрана справа от рамки остаются как были.
func overLines(v string, x0, y0 int, box []string) string {
	lines := strings.Split(v, "\n")
	bw := ansi.StringWidth(box[0])
	for i, bl := range box {
		y := y0 + i
		if y >= len(lines) {
			break
		}
		l := lines[y]
		// Сброс стиля перед рамкой: жирный или фон строки слева на неё не переходят.
		lines[y] = pad(ansi.Cut(l, 0, x0), x0) + "\x1b[m" + bl + ansi.Cut(l, x0+bw, ansi.StringWidth(l))
	}
	return strings.Join(lines, "\n")
}
