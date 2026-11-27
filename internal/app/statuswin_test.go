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
func TestStatusWin(t *testing.T) {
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
func TestStatusWinCustom(t *testing.T) {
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

// Свои статусы из status.custom (читаются в фоне после первой загрузки) — в окне, даже
// если задач с ними нет; r перечитывает их, как Память и Шаблоны.
func TestStatusWinReadsStatusCustom(t *testing.T) {
	h := prepareHarness(t, fixtureMain)
	h.fake.SetConfigGet("status.custom", `{"key":"status.custom","location":"database","value":"review,qa"}`)
	h.start()
	h.keys("f")
	h.wantView("[x] ○ open", "[x] ? qa", "[x] ? review")
	h.keys("esc")
	h.fake.SetConfigGet("status.custom", `{"key":"status.custom","location":"database","value":"review,qa,docs"}`)
	h.keys("r", "f")
	h.wantView("[x] ? docs", "[x] ? qa", "[x] ? review")
}

// Сохранённый в настройках status.custom сразу попадает в окно f.
func TestStatusWinAfterStatusCustomSaved(t *testing.T) {
	h := settingsHarness(t, fixtureSettings)
	h.fake.SetConfigList(`{"issue_prefix":"p","status.custom":"qa"}`)
	h.openSettings()
	h.gotoSetting("status.custom")
	h.keys("enter", "a")
	h.typeText("needs_docs")
	h.keys("enter")
	h.fake.SetConfigGet("status.custom", `{"key":"status.custom","location":"database","value":"qa,needs_docs"}`)
	h.keys("enter")
	if h.m.set.mode != setMain {
		h.keys("y") // подтверждение, если bd спросил
	}
	h.wantWrites("config-set", []string{"config", "set", "status.custom", "qa,needs_docs"})
	h.keys("esc", "f")
	h.wantView("[x] ? needs_docs", "[x] ? qa")
}

// Окно статусов — во вкладках из леса; в «Памяти» f ничего не делает.
func TestStatusWinOnlyIssueTabs(t *testing.T) {
	h := specsHarness(t)
	h.m.enterTab(tabMemory)
	h.keys("f")
	if h.m.statusWin.open {
		t.Fatal("окно статусов открылось во вкладке памяти")
	}
}

// bdv <id> на задаче скрытого статуса показывает её, а статус остаётся скрытым.
func TestStatusHiddenRevealed(t *testing.T) {
	h := newHarness(t, fixtureMain, func(o *Options) {
		o.InitialID = "bl"
		o.View = &view.State{Hidden: []string{"open", "deferred"}, GroupByPriority: true}
	})
	h.wantSelected("bl")
	h.wantTree("Блокер")
	if !h.m.opts.Hidden["open"] || !h.m.opts.Hidden["deferred"] {
		t.Fatalf("hidden %v", h.m.opts.Hidden)
	}
}

// Строка клавиш окна влезает целиком на обоих языках: Space — главная клавиша окна.
func TestStatusWinKeysFit(t *testing.T) {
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

// Подсказка f — только если скрытые статусы и правда что-то прячут: пустой проект —
// «нет задач», остались одни закрытые — подсказка про c.
func TestStatusHintOnlyWhenHiding(t *testing.T) {
	h := newHarness(t, `[]`, func(o *Options) {
		o.View = &view.State{Hidden: []string{"deferred"}, GroupByPriority: true}
	})
	h.wantNoView("press f")
	h = newHarness(t, `[{"id":"z","title":"Закрытая","status":"closed","priority":2,"issue_type":"task",
 "created_at":"2026-11-01T10:00:00Z","updated_at":"2026-11-01T10:00:00Z","closed_at":"2026-11-01T10:00:00Z"}]`, func(o *Options) {
		o.View = &view.State{Hidden: []string{"deferred"}, GroupByPriority: true}
	})
	h.wantTree("press c")
	h.wantNoView("press f")
}

// closed в hidden_statuses файла (руками) не прячет закрытые мимо c: закрытые — только c.
func TestHiddenClosedIgnored(t *testing.T) {
	h := newHarness(t, fixtureMain, func(o *Options) {
		o.View = &view.State{Hidden: []string{"closed"}, ShowClosed: true, GroupByPriority: true}
	})
	h.wantTree("Поиск в рамке") // закрытая ep.2 видна
}

// Свои группы в «Спеках» подчиняются скрытым статусам, как эпики.
func TestHiddenStatusLabelGroups(t *testing.T) {
	h := newHarness(t, `[{"id":"g1","title":"В группе","status":"in_progress","priority":2,"issue_type":"task","labels":["group:рел"],
 "created_at":"2026-11-01T10:00:00Z","updated_at":"2026-11-01T10:00:00Z"}]`, func(o *Options) {
		o.View = &view.State{Tab: "specs", Hidden: []string{"in_progress"}, GroupByPriority: true}
	})
	h.wantTab("specs")
	h.wantNoView("# рел")
}

// В «Спеках» только свои группы, и все скрытого статуса — подсказка f.
func TestStatusHintSpecsGroups(t *testing.T) {
	h := newHarness(t, `[{"id":"g1","title":"В группе","status":"in_progress","priority":2,"issue_type":"task","labels":["group:рел"],
 "created_at":"2026-11-01T10:00:00Z","updated_at":"2026-11-01T10:00:00Z"}]`, func(o *Options) {
		o.View = &view.State{Tab: "specs", Hidden: []string{"in_progress"}, GroupByPriority: true}
	})
	h.wantTree("press f to pick statuses")
}

// Скрытого статуса только служебное событие, а события и так скрыты (e выключен):
// f их не покажет, подсказки f нет.
func TestStatusHintIgnoresEvents(t *testing.T) {
	h := newHarness(t, `[{"id":"ev","title":"State change","status":"deferred","priority":4,"issue_type":"event",
 "created_at":"2026-11-01T10:00:00Z","updated_at":"2026-11-01T10:00:00Z"}]`, func(o *Options) {
		o.View = &view.State{Hidden: []string{"deferred"}, GroupByPriority: true}
	})
	h.wantNoView("press f")
}

// Окно статусов закрывается той же клавишей, что открывает: переназначенной, а не f.
func TestStatusWinClosesWithReboundKey(t *testing.T) {
	h := newHarness(t, fixtureMain, func(o *Options) { o.Keys = map[string]string{"statuses": "F"} })
	h.keys("F")
	h.wantView("Statuses")
	h.keys("f") // f теперь ни при чём
	h.wantView("Statuses")
	h.keys("F")
	h.wantNoView("Statuses")
}

// Элемент status.custom с категорией (qa:wip) — в окне статус qa, без категории и
// один раз, даже если qa есть и у задач.
func TestStatusWinStatusCustomCategory(t *testing.T) {
	h := prepareHarness(t, `[{"id":"r","title":"На проверке","status":"qa","priority":2,"issue_type":"task",
 "created_at":"2026-11-01T10:00:00Z","updated_at":"2026-11-01T10:00:00Z"}]`)
	h.fake.SetConfigGet("status.custom", `{"key":"status.custom","location":"database","value":"qa:wip"}`)
	h.start()
	h.keys("f")
	h.wantView("[x] ? qa")
	h.wantNoView("qa:wip")
	if n := strings.Count(h.view(), "? qa"); n != 1 {
		t.Fatalf("qa в окне %d раз", n)
	}
}
