package app

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nizom333/bdv/internal/bd"
	"github.com/nizom333/bdv/internal/files"
	"github.com/nizom333/bdv/internal/keymap"
)

// keysHarness — настройки с записью клавиш в saved.
func keysHarness(t *testing.T, saved *[]map[string]string) *harness {
	t.Helper()
	return settingsHarness(t, fixtureMain, func(o *Options) {
		o.InitialID = "ep.1"
		o.SaveKeys = func(over map[string]string) error {
			*saved = append(*saved, over)
			return nil
		}
	})
}

// toKeyRow — курсор страницы клавиш на действие a.
func (h *harness) toKeyRow(a keymap.Action) {
	h.t.Helper()
	// Над клавишами — строки раздела «Интерфейс» (prefItems).
	i := slices.IndexFunc(keymap.Defs, func(d keymap.Def) bool { return d.Action == a }) + len(prefItems)
	h.keys("g")
	for range i {
		h.keys("j")
	}
}

// Tab в настройках — страница «Клавиши bdv»: Enter и новая клавиша меняют клавишу
// действия сразу и сохраняют; экран и справка понимают новую клавишу.
func TestKeysPageChange(t *testing.T) {
	var saved []map[string]string
	h := keysHarness(t, &saved)
	h.openSettings()
	h.keys("tab")
	h.wantView("bdv · all projects", "copy agent command", "closed tasks")
	h.toKeyRow(keymap.CopyCommand)
	h.keys("enter")
	h.wantView("press the new key")
	h.keys("K")
	if want := []map[string]string{{"copy_command": "K"}}; !reflect.DeepEqual(saved, want) {
		t.Fatalf("saved %v", saved)
	}
	h.keys("esc")
	h.keys("K")
	if !slices.Equal(h.copied, []string{"/implement ep.1"}) {
		t.Fatalf("K не копирует команду: %q", h.copied)
	}
	if !strings.Contains(h.statusLine(), "copied: /implement") {
		t.Fatalf("статус %q", h.statusLine())
	}
}

// Занятая и неменяемая клавиши — отказ с причиной; u возвращает умолчание.
func TestKeysPageRejectAndReset(t *testing.T) {
	var saved []map[string]string
	h := keysHarness(t, &saved)
	h.openSettings()
	h.keys("tab")
	h.toKeyRow(keymap.CopyCommand)
	h.keys("enter", "c")
	h.wantView("c is only for closed tasks")
	h.keys("enter", "y")
	h.wantView("y is taken: copy ID")
	h.keys("enter", "j")
	h.wantView("j can't be changed")
	if len(saved) != 0 {
		t.Fatalf("отказ сохранён: %v", saved)
	}
	h.keys("enter", "K", "u")
	if want := []map[string]string{{"copy_command": "K"}, {}}; !reflect.DeepEqual(saved, want) {
		t.Fatalf("saved %v", saved)
	}
	h.keys("esc", "C")
	if len(h.copied) != 1 {
		t.Fatalf("после u C не копирует: %q", h.copied)
	}
}

// Esc во время ввода клавиши — отмена, без записи; Tab возвращает настройки bd.
func TestKeysPageCancel(t *testing.T) {
	var saved []map[string]string
	h := keysHarness(t, &saved)
	h.openSettings()
	h.keys("tab", "enter", "esc")
	if len(saved) != 0 || !h.m.set.open {
		t.Fatalf("saved %v open %v", saved, h.m.set.open)
	}
	h.keys("tab")
	h.wantView("ID prefix")
}

// Раздел keys не прочитался: умолчания, предупреждение в строке статуса, и страница
// клавиш говорит, что они не сохраняются (файл не затирается, пока его не исправят).
func TestKeysBrokenConfig(t *testing.T) {
	h := settingsHarness(t, fixtureMain, func(o *Options) {
		o.KeysErr = errors.New("config.json: json: cannot unmarshal number")
	})
	h.wantStatus("keys not read", "cannot unmarshal")
	h.openSettings()
	h.keys("tab")
	h.wantView("keys are not saved")
}

// Без базы s открывает сразу страницу клавиш (настроек bd нет); Tab никуда не ведёт,
// Esc — назад к экрану без базы.
func TestKeysPageNoDB(t *testing.T) {
	h := newNoDB(t)
	h.keys("s")
	h.wantView("bdv · all projects", "copy agent command")
	h.keys("tab")
	h.wantView("bdv · all projects")
	h.keys("esc")
	h.wantNoView("copy agent command")
	h.wantNoDBScreen()
}

// Страница клавиш открыта с экрана без базы, а база появилась (bd init в другом окне):
// страница закрывается — под ней главный экран, а Tab с неё никуда не вёл бы.
func TestKeysPageNoDBClosesOnLoad(t *testing.T) {
	h := newNoDB(t)
	h.keys("s")
	h.send(listMsg{issues: []bd.Issue{{ID: "a", Title: "Задача", Status: "open", IssueType: "task"}}})
	if h.m.set.open {
		t.Fatal("страница клавиш осталась поверх главного экрана")
	}
	h.wantTree("Задача")
}

// Сохранять некуда (нет домашней папки) — страница говорит, что клавиши только на этот
// запуск, а не про битый раздел keys.
func TestKeysPageNoHome(t *testing.T) {
	h := settingsHarness(t, fixtureMain)
	h.openSettings()
	h.keys("tab")
	h.wantView("this run only")
	h.wantNoView("fix the keys section")
}

// Отказ неменяемой клавише в другой раскладке называет её латиницей: проверяется
// клавиша после перевода раскладки, и в отказе — она же.
func TestKeysPageRejectNamesLatinKey(t *testing.T) {
	var saved []map[string]string
	h := keysHarness(t, &saved)
	h.openSettings()
	h.keys("tab")
	h.toKeyRow(keymap.CopyCommand)
	h.keys("enter", "о") // русская «о» на месте j
	h.wantView("j can't be changed")
	h.wantNoView("о can't be changed")
}

// config.json занят другим bdv — отказ своими словами, а не текстом ошибки пакета.
func TestKeysPageConfigLocked(t *testing.T) {
	h := settingsHarness(t, fixtureMain, func(o *Options) {
		o.InitialID = "ep.1"
		o.SaveKeys = func(map[string]string) error { return fmt.Errorf("save: %w", files.ErrLocked) }
	})
	h.openSettings()
	h.keys("tab")
	h.toKeyRow(keymap.CopyCommand)
	h.keys("enter", "K")
	h.wantView("config.json is busy in another bdv")
	h.wantNoView("files:")
}
