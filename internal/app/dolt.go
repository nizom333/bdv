package app

import (
	"context"
	"errors"
	"path/filepath"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/nizom333/bdv/internal/bd"
	"github.com/nizom333/bdv/internal/card"
	"github.com/nizom333/bdv/internal/doltdiag"
)

// doltPhase — где bdv в починке остановленного сервера базы.
type doltPhase int

const (
	doltIdle     doltPhase = iota // не чиним: сервер отвечает или ещё не пробовали
	doltStarting                  // идёт bd dolt start
	doltWaiting                   // сервер запущен, bd ещё отказывает: ждём cooldown circuit breaker
	doltFailed                    // не помогло: failLine — почему
)

// doltState — сервер базы Dolt остановлен (doltdiag.ServerDown по stderr bd list).
// bd после серии сбоев (circuit breaker) сам его не поднимает, поэтому bdv один раз за
// сбой запускает bd dolt start; не помогло — причина из лога, d (без дерева) или r (с
// деревом) пробуют снова.
type doltState struct {
	phase    doltPhase
	down     bool            // последний list упал на остановленном сервере
	breaker  bool            // отказ дал circuit breaker bd (doltdiag.Breaker)
	tried    bool            // автозапуск в этом сбое уже был; снимает удачный list
	retries  int             // повторов list в doltWaiting
	pending  bool            // таймер повтора уже стоит
	failLine string          // doltFailed: строка причины, готовая к показу
	out      []string        // вывод неудачного bd dolt start
	report   doltdiag.Report // хвост лога сервера
}

// Ожидание после bd dolt start: повтор list раз в doltRetryEvery, не больше doltRetries раз
// — дольше cooldown circuit breaker bd (5 с в bd 0.59).
const (
	doltRetryEvery = time.Second
	doltRetries    = 10
)

// doltRetryMsg — пора повторить list после bd dolt start.
type doltRetryMsg struct{}

// doltStartMsg — ответ bd dolt start.
type doltStartMsg struct {
	out string
	err error
}

// busy — идёт запуск сервера или ожидание после него: d и r ждут.
func (d doltState) busy() bool { return d.phase == doltStarting || d.phase == doltWaiting }

// clearFailure — сбой кончился или сменился другим: отметки починки снимаются, кроме tried.
func (d *doltState) clearFailure() {
	d.phase, d.down, d.breaker, d.pending = doltIdle, false, false, false
	d.failLine, d.out = "", nil
}

// noteListError — list упал с err. Остановленный сервер: отметка, отчёт лога и шаг
// починки — первый раз за сбой bd dolt start, в ожидании — следующий повтор. Другая
// ошибка снимает починку: о ней говорит обычный экран ошибки или статус.
func (m *Model) noteListError(err error) tea.Cmd {
	var be *bd.Error
	if !errors.As(err, &be) || !doltdiag.ServerDown(be.Stderr) {
		if m.dolt.phase != doltStarting {
			m.dolt.clearFailure()
		}
		return nil
	}
	if !m.dolt.down {
		// Лог читается раз за сбой, а не на каждый повтор list.
		m.dolt.report = doltdiag.Read(m.beadsDir())
	}
	m.dolt.down, m.dolt.breaker = true, doltdiag.Breaker(be.Stderr)
	switch m.dolt.phase {
	case doltWaiting:
		if m.dolt.pending {
			return nil // list опроса: повтор уже назначен
		}
		if m.dolt.retries < doltRetries {
			m.dolt.retries++
			m.dolt.pending = true
			return m.o.After(doltRetryEvery, doltRetryMsg{})
		}
		m.dolt.phase, m.dolt.failLine = doltFailed, m.t.DoltNotSeen
	case doltIdle:
		if !m.dolt.tried {
			return m.startDolt()
		}
	}
	return nil
}

// startDolt запускает bd dolt start; предел — ListTimeout, контекст — корневой.
func (m *Model) startDolt() tea.Cmd {
	if m.dolt.busy() {
		return nil
	}
	m.dolt.tried, m.dolt.phase, m.dolt.retries, m.dolt.pending = true, doltStarting, 0, false
	m.dolt.failLine, m.dolt.out = "", nil
	src, root, d, t := m.o.Source, m.ctx, m.o.ListTimeout, m.t
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(root, d)
		defer cancel()
		out, err := src.DoltStart(ctx)
		return doltStartMsg{out: out, err: timeoutErr(ctx, err, d, t)}
	}
}

// onDoltStart — ответ bd dolt start: удача — тост, сразу list и ожидание; ошибка —
// причина на экране ошибки или в статусе.
func (m *Model) onDoltStart(msg doltStartMsg) tea.Cmd {
	if m.dolt.phase != doltStarting {
		return nil
	}
	if msg.err != nil {
		m.dolt.phase = doltFailed
		m.dolt.failLine = m.t.DoltStartFailed(card.CleanLine(firstLine(msg.err)))
		m.dolt.out = cleanLines(msg.out)
		return nil
	}
	m.dolt.phase = doltWaiting
	return tea.Batch(m.showToast(m.t.DoltStarted, toastFor), m.reloadFresh())
}

// onDoltRetry — повтор list в ожидании после bd dolt start.
func (m *Model) onDoltRetry() tea.Cmd {
	m.dolt.pending = false
	if m.dolt.phase != doltWaiting {
		return nil
	}
	return m.reload()
}

// retryDolt — r с деревом после неудачной починки: автозапуск разрешён снова, и
// следующий упавший list запустит bd dolt start.
func (m *Model) retryDolt() {
	if m.dolt.phase == doltFailed {
		m.dolt.phase, m.dolt.tried = doltIdle, false
	}
}

// doltProgress — строка хода починки для экрана и статуса; failed — это причина неудачи.
func (m Model) doltProgress() (line string, failed bool) {
	switch m.dolt.phase {
	case doltStarting:
		return m.t.DoltStarting, false
	case doltWaiting:
		return m.t.DoltWaiting, false
	case doltFailed:
		return m.dolt.failLine, true
	}
	return "", false
}

// doltStatus — часть статус-строки при дереве; "" — починки нет.
func (m Model) doltStatus() string {
	line, failed := m.doltProgress()
	if failed {
		return errorSt.Render("⚠ " + m.t.DoltDown + " · " + line + " · " + m.t.DoltRetryHint)
	}
	return line
}

// beadsDir — папка .beads проекта; "" — проект не определился.
func (m Model) beadsDir() string {
	if m.o.ProjectDir == "" {
		return ""
	}
	return filepath.Join(m.o.ProjectDir, ".beads")
}

// doltView — экран без дерева при остановленном сервере: что случилось, почему bd не
// поднимает его сам, что сказал лог, ход bd dolt start, stderr bd и клавиши.
func (m Model) doltView() string {
	parts := []part{{lines: []string{m.t.DoltDown}, must: true, wrap: true, st: boldSt}}
	if rs := m.doltReasons(); len(rs) > 0 {
		parts = append(parts, part{lines: rs, must: true, wrap: true})
	}
	if line, failed := m.doltProgress(); failed {
		parts = append(parts,
			part{lines: []string{"⚠ " + line}, must: true, wrap: true, st: errorSt},
			part{lines: m.dolt.out, wrap: true, tail: true, glue: true, prio: 1})
	} else if line != "" {
		parts = append(parts, part{lines: []string{line}, must: true, wrap: true, st: faintSt})
	}
	if m.loadErr != nil {
		parts = append(parts, part{lines: cleanLines(errText(m.loadErr)), wrap: true, prio: 2})
	}
	if !m.dolt.busy() {
		parts = append(parts, part{lines: []string{m.t.DoltHint}, must: true, wrap: true, keys: true, st: faintSt})
	}
	return m.page(parts)
}

// doltReasons — почему сервер не отвечает: bd не поднимает его сам (только при circuit
// breaker), когда он остановился и последняя ошибка лога (если лог есть).
func (m Model) doltReasons() []string {
	const layout = "2006-01-02 15:04"
	var lines []string
	if m.dolt.breaker {
		lines = append(lines, m.t.DoltWhy)
	}
	r := m.dolt.report
	log := r.Log
	if rel, err := filepath.Rel(m.o.ProjectDir, r.Log); err == nil && m.o.ProjectDir != "" {
		log = rel
	}
	if !r.Stopped.IsZero() {
		lines = append(lines, m.t.DoltStopped(r.Stopped.Local().Format(layout), log))
	}
	if r.LastError != "" {
		at := "?"
		if !r.ErrorAt.IsZero() {
			at = r.ErrorAt.Local().Format(layout)
		}
		lines = append(lines, m.t.DoltLastError(at, card.CleanLine(r.LastError)))
	}
	return lines
}
