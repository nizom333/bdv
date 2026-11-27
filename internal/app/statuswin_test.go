package app

import (
	"strings"
	"testing"

	"github.com/nizom333/bdv/internal/i18n"
	"github.com/nizom333/bdv/internal/view"
)

// f открывает окно статусов: встроенные статусы по порядку и свои статусы проекта;
// Space скрывает статус сразу (дерево под окном меняется), строка closed — то же, что c,
// a показывает все, Esc закрывает. Пока окно открыто, клавиши дерева не действуют.
func TestStatusWindow(t *testing.T) {
	h := newHarness(t, fixtureMain)
	h.fake.SetList(fixtureMain)
	h.keys("f")
	h.wantView("Statuses", "[x] ○ open", "[x] ◐ in_progress", "[ ] ✓ closed")
	h.keys("space") // open
	if !h.m.opts.Hidden["open"] {
		t.Fatalf("open не скрыт: %+v", h.m.opts.Hidden)
	}
	h.wantNoView("Блокер")
	h.wantView("[ ] ○ open")
	h.keys("j", "j", "j", "j", "space") // closed
	if !h.m.opts.ShowClosed {
		t.Fatal("строка closed не показала закрытые")
	}
	h.keys("q") // не выход
	if h.quit {
		t.Fatal("q в окне статусов вышел из bdv")
	}
	h.keys("esc")
	h.wantNoView("Statuses")
	h.wantStatus("hiding open")
	h.keys("f", "a", "esc")
	if len(h.m.opts.Hidden) != 0 || !h.m.opts.ShowClosed {
		t.Fatalf("a: hidden %v closed %v", h.m.opts.Hidden, h.m.opts.ShowClosed)
	}
	h.wantNoStatus("hiding")
}

// Свой статус проекта (есть у задачи) — в окне после встроенных.
func TestStatusWindowCustom(t *testing.T) {
	h := newHarness(t, `[{"id":"r","title":"На ревью","status":"review","priority":2,"issue_type":"task",
 "created_at":"2026-11-01T10:00:00Z","updated_at":"2026-11-01T10:00:00Z"}]`)
	h.keys("f")
	h.wantView("[x] ? review")
	h.keys("j", "j", "j", "j", "j", "space", "esc")
	if !h.m.opts.Hidden["review"] {
		t.Fatalf("review не скрыт: %+v", h.m.opts.Hidden)
	}
	h.wantNoView("На ревью")
}

// Окно статусов — во вкладках из леса; в «Памяти» f ничего не делает.
func TestStatusWindowOnlyIssueTabs(t *testing.T) {
	h := specsHarness(t)
	h.m.enterTab(tabMemory)
	h.keys("f")
	if h.m.sw.open {
		t.Fatal("окно статусов открылось во вкладке памяти")
	}
}

// bdv <id> на задаче скрытого статуса показывает этот статус, как закрытые.
func TestStatusHiddenRevealed(t *testing.T) {
	h := newHarness(t, fixtureMain, func(o *Options) {
		o.InitialID = "bl"
		o.View = &view.State{Hidden: []string{"open", "deferred"}, GroupByPriority: true}
	})
	h.wantSelected("bl")
	if h.m.opts.Hidden["open"] || !h.m.opts.Hidden["deferred"] {
		t.Fatalf("hidden %v", h.m.opts.Hidden)
	}
}

// Строка клавиш окна влезает целиком на обоих языках: Space — главная клавиша окна.
func TestStatusWindowKeysFit(t *testing.T) {
	for _, l := range []i18n.Lang{i18n.EN, i18n.RU} {
		h := newHarness(t, fixtureMain, func(o *Options) { o.Lang = l })
		h.keys("f")
		h.wantView(i18n.For(l).StatusTitle)
		for _, part := range strings.Split(i18n.For(l).StatusKeys, " · ") {
			h.wantView(part)
		}
	}
}

// Всё скрыто окном статусов — пустая панель подсказывает f, а не c.
func TestStatusHiddenEmptyHint(t *testing.T) {
	h := newHarness(t, fixtureMain, func(o *Options) {
		o.View = &view.State{Hidden: []string{"open", "in_progress"}, GroupByPriority: true}
	})
	h.wantTree("press f to pick statuses")
	h.wantNoView("press c")
}
