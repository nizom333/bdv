package doltdiag

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Сообщение bd 0.59, когда сервер dolt остановлен и сработал circuit breaker.
const breakerStderr = `2026/12/04 16:06:12 [circuit-breaker] port 14074: open → open (active probe failed, cooldown reset)
Error: failed to open database: dolt circuit breaker is open: server appears down, failing fast (cooldown 5s)`

// ServerDown узнаёт остановленный сервер по stderr bd; Breaker — что виноват circuit breaker bd.
func TestServerDown(t *testing.T) {
	for _, c := range []struct {
		stderr string
		want   bool
	}{
		{breakerStderr, true},
		{"Error: failed to open database: dial tcp 127.0.0.1:14074: connect: connection refused", true},
		{"Error: no beads database found", false},
		{"Error: dolt down", false},
		{"", false},
	} {
		if got := ServerDown(c.stderr); got != c.want {
			t.Errorf("ServerDown(%q) = %v, want %v", c.stderr, got, c.want)
		}
	}
}

// writeLog кладёт лог сервера с текстом body во временную папку .beads и возвращает её.
func writeLog(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, LogName), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// Остановка — последняя строка «Server closing listener» с её временем.
func TestReadStopped(t *testing.T) {
	dir := writeLog(t, `time="2026-12-02T10:00:00+05:00" level=info msg="Server closing listener. No longer accepting connections."
time="2026-12-03T19:34:53+05:00" level=info msg=NewConnection connectionID=558 user=root
time="2026-12-03T19:35:03+05:00" level=info msg="Server closing listener. No longer accepting connections."
time="2026-12-03T19:35:03+05:00" level=info msg="stats stopped: context canceled"
`)
	r := Read(dir)
	want := time.Date(2026, 12, 3, 19, 35, 3, 0, time.FixedZone("", 5*3600))
	if !r.Stopped.Equal(want) {
		t.Errorf("Stopped = %v, want %v", r.Stopped, want)
	}
	if r.LastError != "" {
		t.Errorf("LastError = %q, want empty", r.LastError)
	}
	if r.Log != filepath.Join(dir, LogName) {
		t.Errorf("Log = %q", r.Log)
	}
}

// Последняя ошибка лога (error, fatal, panic) — текст msg без кавычек, с временем.
func TestReadLastError(t *testing.T) {
	dir := writeLog(t, `time="2026-12-03T19:00:00+05:00" level=error msg="old failure"
time="2026-12-03T19:30:00+05:00" level=fatal msg="Failed to start server: port 14074 already in use"
time="2026-12-03T19:31:00+05:00" level=info msg=NewConnection
`)
	r := Read(dir)
	if r.LastError != "Failed to start server: port 14074 already in use" {
		t.Errorf("LastError = %q", r.LastError)
	}
	if r.ErrorAt.Format("15:04") != "19:30" {
		t.Errorf("ErrorAt = %v", r.ErrorAt)
	}
	if !r.Stopped.IsZero() {
		t.Errorf("Stopped = %v, want zero", r.Stopped)
	}
}

// Лог читается с хвоста: огромный лог не читается целиком, строка, разрезанная
// границей хвоста, не ломает разбор.
func TestReadTailOnly(t *testing.T) {
	head := `time="2026-12-01T10:00:00+05:00" level=error msg="far in the past"` + "\n"
	filler := strings.Repeat(`time="2026-12-02T10:00:00+05:00" level=info msg=NewConnection connectionID=1 user=root`+"\n", 4000)
	tail := `time="2026-12-03T19:35:03+05:00" level=info msg="Server closing listener. No longer accepting connections."` + "\n"
	r := Read(writeLog(t, head+filler+tail))
	if r.LastError != "" {
		t.Errorf("LastError = %q: хвост прочитан не только с конца", r.LastError)
	}
	if r.Stopped.IsZero() {
		t.Error("Stopped не найден в хвосте")
	}
}

// Нет лога — пустой отчёт, без паники.
func TestReadNoLog(t *testing.T) {
	r := Read(t.TempDir())
	if r != (Report{}) {
		t.Errorf("Read = %+v, want zero", r)
	}
	if r := Read(""); r != (Report{}) {
		t.Errorf("Read(\"\") = %+v, want zero", r)
	}
}

// Breaker — только отказ по circuit breaker, не любой отказ в соединении.
func TestBreaker(t *testing.T) {
	if !Breaker(breakerStderr) {
		t.Error("Breaker(breakerStderr) = false")
	}
	if Breaker("dial tcp 127.0.0.1:14074: connect: connection refused") {
		t.Error("connection refused — не circuit breaker")
	}
}

// Запуск сервера после остановки («Server ready») обнуляет отчёт: прежняя остановка и
// ошибки до запуска к нынешнему сбою не относятся.
func TestReadAfterRestart(t *testing.T) {
	dir := writeLog(t, `time="2026-12-03T19:00:00+05:00" level=error msg="old failure"
time="2026-12-03T19:35:03+05:00" level=info msg="Server closing listener. No longer accepting connections."
Starting server with Config HP="127.0.0.1:14074"
time="2026-12-04T09:00:00+05:00" level=info msg="Server ready. Accepting connections."
time="2026-12-04T09:10:00+05:00" level=fatal msg="out of memory"
`)
	r := Read(dir)
	if !r.Stopped.IsZero() {
		t.Errorf("Stopped = %v: остановка до перезапуска", r.Stopped)
	}
	if r.LastError != "out of memory" {
		t.Errorf("LastError = %q", r.LastError)
	}
}

// Экранирование в msg снимается: \" → ", \\ → \.
func TestReadUnescape(t *testing.T) {
	r := Read(writeLog(t, `time="2026-12-03T19:00:00+05:00" level=error msg="bad \"x\" at C:\\db"`+"\n"))
	if r.LastError != `bad "x" at C:\db` {
		t.Errorf("LastError = %q", r.LastError)
	}
}
