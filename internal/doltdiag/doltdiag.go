// Пакет doltdiag распознаёт остановленный сервер базы Dolt по ошибке bd и читает
// хвост его лога: когда сервер остановился и какой была последняя ошибка.
package doltdiag

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// LogName — лог сервера dolt в папке .beads.
const LogName = "dolt-server.log"

// tailSize — сколько байт с конца лога читается: лог растёт на десятки мегабайт.
const tailSize = 64 << 10

// downSigns — признаки в stderr bd, что сервер dolt не отвечает: circuit breaker bd
// после серии сбоев (сервер при этом сам не запускается) и отказ в соединении.
var downSigns = []string{breakerSign, "server appears down", "connection refused"}

// breakerSign — отказ circuit breaker bd 0.59.
const breakerSign = "circuit breaker is open"

// ServerDown — по stderr bd: сервер базы Dolt не отвечает.
func ServerDown(stderr string) bool {
	for _, s := range downSigns {
		if strings.Contains(stderr, s) {
			return true
		}
	}
	return false
}

// Breaker — по stderr bd: отказ дал circuit breaker bd, который после серии сбоев
// перестаёт сам поднимать сервер.
func Breaker(stderr string) bool { return strings.Contains(stderr, breakerSign) }

// Report — что сказал лог сервера. Нулевой — лога нет или в хвосте ничего не нашлось.
type Report struct {
	Log       string    // путь к логу; "" — лога нет
	Stopped   time.Time // последняя штатная остановка («Server closing listener»)
	LastError string    // текст последней строки error, fatal или panic
	ErrorAt   time.Time // её время
}

var (
	timeRe  = regexp.MustCompile(`time="([^"]+)"`)
	levelRe = regexp.MustCompile(`level=(\w+)`)
	msgRe   = regexp.MustCompile(`msg=(?:"((?:[^"\\]|\\.)*)"|(\S+))`)
)

// Read читает хвост beadsDir/dolt-server.log. Запуск сервера («Server ready») обнуляет
// найденное до него: та остановка и те ошибки к нынешнему сбою не относятся.
func Read(beadsDir string) Report {
	if beadsDir == "" {
		return Report{}
	}
	path := filepath.Join(beadsDir, LogName)
	f, err := os.Open(path)
	if err != nil {
		return Report{}
	}
	defer f.Close()
	r := Report{Log: path}
	data, err := tail(f)
	if err != nil {
		return r
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64<<10), tailSize)
	for sc.Scan() {
		line := sc.Text()
		msg := field(msgRe, line)
		at, _ := time.Parse(time.RFC3339, field(timeRe, line))
		switch {
		case strings.HasPrefix(msg, "Server ready"):
			r = Report{Log: path}
		case strings.HasPrefix(msg, "Server closing listener"):
			r.Stopped = at
		case isError(field(levelRe, line)):
			r.LastError, r.ErrorAt = unquote(msg), at
		}
	}
	// sc.Err — строка длиннее хвоста: что успели прочитать, то и отчёт.
	return r
}

// tail — последние tailSize байт f без первой, возможно разрезанной, строки.
func tail(f *os.File) ([]byte, error) {
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	off := max(st.Size()-tailSize, 0)
	data, err := io.ReadAll(io.NewSectionReader(f, off, st.Size()-off))
	if err != nil {
		return nil, err
	}
	if off > 0 {
		if i := bytes.IndexByte(data, '\n'); i >= 0 {
			data = data[i+1:]
		}
	}
	return data, nil
}

// unquote снимает экранирование logrus в msg (\" \\ \n); не вышло — msg как есть.
func unquote(msg string) string {
	if u, err := strconv.Unquote(`"` + msg + `"`); err == nil {
		return u
	}
	return msg
}

// isError — уровень лога, который считается ошибкой.
func isError(level string) bool {
	return level == "error" || level == "fatal" || level == "panic"
}

// field — первая непустая группа re в строке.
func field(re *regexp.Regexp, line string) string {
	m := re.FindStringSubmatch(line)
	for _, g := range m[min(1, len(m)):] {
		if g != "" {
			return g
		}
	}
	return ""
}
