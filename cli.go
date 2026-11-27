package main

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode"

	"github.com/nizom333/bdv/internal/bd"
	"github.com/nizom333/bdv/internal/i18n"
)

// Общее для подкоманд без TUI (bdv group, list, skill).

// bdTimeout — сколько подкоманда ждёт bd: список и запись меток обычно меньше секунды.
const bdTimeout = 30 * time.Second

// errNeedsValue — у флага со значением его нет: конец аргументов, пустое значение
// или следом другой флаг. Текст — имя флага; сообщение берётся из каталога.
type errNeedsValue string

func (e errNeedsValue) Error() string { return string(e) }

// flagValue — значение флага args[*i] из names: «--x v» (тогда *i сдвигается) или
// «--x=v». ok=false — args[*i] не этот флаг. Пустое значение и флаг вместо значения
// (looksLikeFlag: `--group --no-group`, `-q -h`) — errNeedsValue; `-q -fix` — значение.
func flagValue(args []string, i *int, names ...string) (name, val string, ok bool, err error) {
	name, val, inline := strings.Cut(args[*i], "=")
	found := false
	for _, n := range names {
		found = found || n == name
	}
	if !found {
		return "", "", false, nil
	}
	if !inline {
		if *i+1 >= len(args) || looksLikeFlag(args[*i+1]) {
			return name, "", true, errNeedsValue(name)
		}
		*i++
		val = args[*i]
	}
	if strings.TrimSpace(val) == "" {
		return name, "", true, errNeedsValue(name)
	}
	return name, val, true, nil
}

// looksLikeFlag — a похоже на флаг, а не на значение: «--что-то» или «-x» из одной
// буквы. Поэтому `-h` никогда не уходит значением флага, и wantsHelp верен.
func looksLikeFlag(a string) bool {
	if strings.HasPrefix(a, "--") {
		return true
	}
	r := []rune(a)
	return len(r) == 2 && r[0] == '-' && unicode.IsLetter(r[1])
}

// argError — текст ошибки разбора аргументов: флаг без значения или неизвестный флаг.
func argError(err error, t *i18n.Catalog) string {
	var nv errNeedsValue
	if errors.As(err, &nv) {
		return t.ErrFlagValue(string(nv))
	}
	return t.ErrUnknownFlag(err.Error())
}

// wantsHelp — аргументы подкоманды просят справку: тогда bd не нужен. -h не бывает
// значением флага (looksLikeFlag), так что справку покажет сама подкоманда.
func wantsHelp(args []string) bool {
	for _, a := range args {
		if a == "-h" || a == "--help" {
			return true
		}
	}
	return len(args) > 0 && args[0] == "help"
}

// cliFail — ошибка подкоманды cmd в stderr: у ошибки bd — первая строка; код 1.
func cliFail(w io.Writer, cmd string, err error) int {
	var be *bd.Error
	if errors.As(err, &be) {
		fmt.Fprintf(w, "bdv %s: %s\n", cmd, be.FirstLine())
	} else {
		fmt.Fprintf(w, "bdv %s: %v\n", cmd, err)
	}
	return 1
}
