package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/nizom333/bdv/internal/i18n"
	"github.com/nizom333/bdv/internal/testbd"
)

// breakerErr — stderr bd 0.59: сервер dolt остановлен, circuit breaker не даёт его поднять.
const breakerErr = `2026/12/04 16:06:12 [circuit-breaker] port 14074: open → open (active probe failed, cooldown reset)
Error: failed to open database: dolt circuit breaker is open: server appears down, failing fast (cooldown 5s)`

// subcommands — подкоманды вызовов bd по порядку (testbd.Subcommand).
func subcommands(f *testbd.Fake) []string {
	var out []string
	for _, c := range f.Calls() {
		out = append(out, testbd.Subcommand(c))
	}
	return out
}

// Первая загрузка упала на остановленном сервере: bdv сам запускает bd dolt start,
// повторяет list и открывает дерево; тост — что сервер запущен.
func TestDoltAutoStartOnFirstLoad(t *testing.T) {
	h := prepareHarness(t, fixtureMain)
	h.fake.Fail("list", breakerErr, 1)
	h.fake.HealOnDoltStart()
	h.start()
	if got := subcommands(h.fake); !slices.Equal(got[:min(3, len(got))], []string{"list", "dolt-start", "list"}) {
		t.Fatalf("вызовы bd = %v", got)
	}
	if h.m.forest == nil {
		t.Fatalf("дерево не открылось:\n%s", h.view())
	}
	h.wantStatus("database server started")
}

// Пока идёт bd dolt start — экран говорит, что сервер не отвечает и запускается.
func TestDoltStartingScreen(t *testing.T) {
	h := prepareHarness(t, fixtureMain)
	h.fake.Fail("list", breakerErr, 1)
	h.holdDolt = true
	h.start()
	h.wantView("The Dolt database server is not responding", "starting the server: bd dolt start…")
	h.wantNoView("d — start the server")
	// Клавиши r и d в это время не запускают второй bd.
	h.keys("r", "d")
	if n := h.fake.Count("dolt-start") + h.fake.Count("list"); n != 2 {
		t.Fatalf("вызовы bd = %v", subcommands(h.fake))
	}
}

// bd dolt start не помог: экран ошибки с причиной и выводом, автозапуск — один раз;
// r повторяет только list, d запускает сервер снова.
func TestDoltStartFailedScreen(t *testing.T) {
	h := prepareHarness(t, fixtureMain)
	h.fake.Fail("list", breakerErr, 1)
	h.fake.Fail("dolt-start", "Error: port 14074 already in use", 1)
	h.start()
	h.wantView("The Dolt database server is not responding",
		"bd does not start it again after repeated failures",
		"bd dolt start failed: Error: port 14074 already in use",
		"circuit breaker is open",
		"d — start the server (bd dolt start) · r — retry · q — quit")
	h.wantNoView("bd exited with an error")
	h.keys("r")
	if got := subcommands(h.fake); !slices.Equal(got, []string{"list", "dolt-start", "list"}) {
		t.Fatalf("после r: вызовы bd = %v", got)
	}
	h.fake.Fail("dolt-start", "", 0)
	h.fake.HealOnDoltStart()
	h.keys("d")
	if got := subcommands(h.fake); !slices.Equal(got[:min(5, len(got))], []string{"list", "dolt-start", "list", "dolt-start", "list"}) {
		t.Fatalf("после d: вызовы bd = %v", got)
	}
	if h.m.forest == nil {
		t.Fatalf("дерево не открылось после d:\n%s", h.view())
	}
}

// Причина из лога сервера: когда он остановился и последняя ошибка, путь к логу —
// от папки проекта.
func TestDoltReportFromLog(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".beads"), 0o755); err != nil {
		t.Fatal(err)
	}
	stop := time.Date(2026, 12, 3, 19, 35, 3, 0, time.Local).Format(time.RFC3339)
	fail := time.Date(2026, 12, 3, 19, 30, 0, 0, time.Local).Format(time.RFC3339)
	log := `time="` + fail + `" level=error msg="disk quota exceeded"` + "\n" +
		`time="` + stop + `" level=info msg="Server closing listener. No longer accepting connections."` + "\n"
	if err := os.WriteFile(filepath.Join(dir, ".beads", "dolt-server.log"), []byte(log), 0o600); err != nil {
		t.Fatal(err)
	}
	h := prepareHarness(t, fixtureMain, func(o *Options) { o.ProjectDir = dir })
	h.fake.Fail("list", breakerErr, 1)
	h.fake.Fail("dolt-start", "Error: boom", 1)
	h.start()
	h.wantView("the server stopped 2026-12-03 19:35 (.beads/dolt-server.log)",
		"last error in the log, 2026-12-03 19:30: disk quota exceeded")
}

// Другая ошибка bd — прежний экран, bd dolt start не запускается.
func TestDoltOtherErrorNoStart(t *testing.T) {
	h := prepareHarness(t, fixtureMain)
	h.fake.Fail("list", "Error: dolt down", 1)
	h.start()
	h.wantView("bd exited with an error", "r — retry · q — quit")
	h.keys("d")
	if n := h.fake.Count("dolt-start"); n != 0 {
		t.Fatalf("dolt-start вызван %d раз", n)
	}
}

// Сервер остановился, пока bdv открыт: фоновое обновление само запускает сервер, дерево
// остаётся, ошибка обновления уходит.
func TestDoltAutoStartOnRefresh(t *testing.T) {
	h := newHarness(t, fixtureMain)
	h.fake.Fail("list", breakerErr, 1)
	h.fake.HealOnDoltStart()
	h.keys("r")
	if n := h.fake.Count("dolt-start"); n != 1 {
		t.Fatalf("dolt-start вызван %d раз", n)
	}
	h.wantNoStatus("update failed")
	h.wantStatus("database server started")
}

// Во время работы bd dolt start не помог: в статусе — что сервер не отвечает и почему
// не запустился; опрос сам его больше не запускает (только r, см.
// TestDoltTreeFailedThenRetry) до удачной загрузки.
func TestDoltRefreshStartFailed(t *testing.T) {
	h := newHarness(t, fixtureMain)
	h.fake.Fail("list", breakerErr, 1)
	h.fake.Fail("dolt-start", "Error: boom", 1)
	h.keys("r")
	h.wantStatus("⚠ The Dolt database server is not responding · bd dolt start failed: Error: boom")
	h.send(pollMsg{})
	if n := h.fake.Count("dolt-start"); n != 1 {
		t.Fatalf("dolt-start вызван %d раз", n)
	}
	// Удачная загрузка снимает отметку: следующая остановка снова лечится сама.
	// Через опрос, а не r: r и сам разрешает запуск снова.
	h.fake.Fail("list", "", 0)
	h.send(pollMsg{})
	h.wantNoStatus("not responding")
	h.fake.Fail("list", breakerErr, 1)
	h.fake.Fail("dolt-start", "", 0)
	h.fake.HealOnDoltStart()
	h.send(pollMsg{})
	if n := h.fake.Count("dolt-start"); n != 2 {
		t.Fatalf("после удачной загрузки dolt-start вызван %d раз, want 2", n)
	}
}

// Русский экран.
func TestDoltScreenRU(t *testing.T) {
	h := prepareHarness(t, fixtureMain, func(o *Options) { o.Lang = i18n.RU })
	h.fake.Fail("list", breakerErr, 1)
	h.fake.Fail("dolt-start", "Error: boom", 1)
	h.start()
	h.wantView("Сервер базы Dolt не отвечает", "после серии сбоев bd сам его не запускает",
		"bd dolt start не помог: Error: boom", "d — запустить сервер (bd dolt start) · r — повторить · q — выход")
}

// Сервер запущен, но bd ещё держит circuit breaker (cooldown): list повторяется раз в
// doltRetryEvery, экран говорит, что ждём; как только list удался — дерево.
func TestDoltWaitsForBreakerCooldown(t *testing.T) {
	h := prepareHarness(t, fixtureMain)
	h.fake.Fail("list", breakerErr, 1)
	h.start()
	h.wantView("server started, waiting for bd to see it…")
	h.wantNoView("d — start the server")
	before := h.fake.Count("list")
	h.retry()
	if got := h.fake.Count("list"); got != before+1 {
		t.Fatalf("list после таймера: %d вызовов, want %d", got, before+1)
	}
	if n := h.fake.Count("dolt-start"); n != 1 {
		t.Fatalf("dolt-start вызван %d раз", n)
	}
	h.fake.Fail("list", "", 0)
	h.retry()
	if h.m.forest == nil {
		t.Fatalf("дерево не открылось:\n%s", h.view())
	}
}

// Ожидание не бесконечно: после doltRetries повторов — экран с клавишей d и причиной.
func TestDoltWaitGivesUp(t *testing.T) {
	h := prepareHarness(t, fixtureMain)
	h.fake.Fail("list", breakerErr, 1)
	h.start()
	for range doltRetries {
		h.retry()
	}
	h.wantView("bd still cannot reach the server after bd dolt start",
		"d — start the server (bd dolt start) · r — retry · q — quit")
	h.retry()
	if n := h.fake.Count("list"); n != doltRetries+2 {
		t.Fatalf("list вызван %d раз, want %d", n, doltRetries+2)
	}
}

// retryTimers — сколько таймеров повтора list (doltRetryMsg) ждёт отправки.
func (h *harness) retryTimers() int {
	n := 0
	for _, m := range h.timers {
		if _, ok := m.(doltRetryMsg); ok {
			n++
		}
	}
	return n
}

// В ожидании после bd dolt start list упал по другой причине: ожидание снимается, экран —
// обычная ошибка, r снова повторяет.
func TestDoltWaitOtherErrorUnsticks(t *testing.T) {
	h := prepareHarness(t, fixtureMain)
	h.fake.Fail("list", breakerErr, 1)
	h.start()
	h.wantView("server started, waiting for bd to see it…")
	h.fake.Fail("list", "Error: dolt down", 1)
	h.retry()
	h.wantView("bd exited with an error", "r — retry · q — quit")
	before := h.fake.Count("list")
	h.keys("r")
	if got := h.fake.Count("list"); got != before+1 {
		t.Fatalf("r не повторил list: %d → %d", before, got)
	}
}

// Опрос в ожидании не тратит повторы и не плодит таймеры: таймер повтора — один.
func TestDoltPollDoesNotEatRetries(t *testing.T) {
	h := newHarness(t, fixtureMain)
	h.fake.Fail("list", breakerErr, 1)
	h.keys("r")
	h.wantStatus("server started, waiting for bd to see it…")
	for range doltRetries + 2 {
		h.send(pollMsg{})
	}
	if n := h.retryTimers(); n != 1 {
		t.Fatalf("таймеров повтора %d, want 1", n)
	}
	h.wantStatus("server started, waiting for bd to see it…")
}

// Ожидание вышло: сказано, что bd не видит запущенный сервер, а не что запуск не удался.
func TestDoltGiveUpWording(t *testing.T) {
	h := prepareHarness(t, fixtureMain)
	h.fake.Fail("list", breakerErr, 1)
	h.start()
	for range doltRetries {
		h.retry()
	}
	h.wantView("⚠ bd still cannot reach the server after bd dolt start")
	h.wantNoView("bd dolt start failed")
}

// С деревом: неудачный запуск — в статусе с подсказкой r; другая ошибка его сменяет;
// r после неудачи запускает сервер снова.
func TestDoltTreeFailedThenRetry(t *testing.T) {
	h := newHarness(t, fixtureMain)
	h.fake.Fail("list", breakerErr, 1)
	h.fake.Fail("dolt-start", "Error: boom", 1)
	h.keys("r")
	h.wantStatus("⚠ The Dolt database server is not responding · bd dolt start failed: Error: boom · r — try again")
	h.keys("r")
	if n := h.fake.Count("dolt-start"); n != 2 {
		t.Fatalf("r после неудачи: dolt-start вызван %d раз, want 2", n)
	}
	h.fake.Fail("list", "Error: dolt down", 1)
	h.keys("r")
	h.wantStatus("update failed: Error: dolt down")
	h.wantNoStatus("not responding")
}

// Отказ в соединении без circuit breaker: заголовок есть, объяснения про breaker нет.
func TestDoltNoBreakerNoWhy(t *testing.T) {
	h := prepareHarness(t, fixtureMain)
	h.fake.Fail("list", "Error: failed to open database: dial tcp 127.0.0.1:14074: connect: connection refused", 1)
	h.fake.Fail("dolt-start", "Error: boom", 1)
	h.start()
	h.wantView("The Dolt database server is not responding")
	h.wantNoView("circuit breaker")
}

// q выходит и во время bd dolt start.
func TestDoltQuitWhileStarting(t *testing.T) {
	h := prepareHarness(t, fixtureMain)
	h.fake.Fail("list", breakerErr, 1)
	h.holdDolt = true
	h.start()
	h.keys("q")
	if !h.quit {
		t.Fatal("q не вышел во время bd dolt start")
	}
}
