package app

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/nizom333/bdv/internal/agent"
	"github.com/nizom333/bdv/internal/i18n"
)

// blockedHarness — bdv с подменой сессий на fixtureMain: ep.1 ждёт bl (P0, открыт).
// Выбрана ep.1.
func blockedHarness(t *testing.T, f *fakeAgents, opts ...func(*Options)) *harness {
	t.Helper()
	h := newFlatHarness(t, fixtureMain, append([]func(*Options){func(o *Options) {
		o.Agents = f
		o.ProjectDir = "/p/proj"
		o.Project = "proj"
	}}, opts...)...)
	h.keys("j")
	h.wantSelected("ep.1")
	return h
}

// a на задаче, которая ждёт другую, окно агента не открывает: окно «Сначала» называет
// обязательную задачу. Esc закрывает его, ничего не отправив; выбор на месте.
func TestBlockedWindowOnA(t *testing.T) {
	f := newFakeAgents()
	h := blockedHarness(t, f)
	h.keys("a")
	h.wantView("Do these first", `ep.1 "Карточка Записи" waits for other tasks`, "Start with:", "▶ P0 bl  Блокер",
		"Enter start it")
	h.wantNoView("Claude Code")
	if f.lists != 0 {
		t.Fatalf("окно «Сначала» собирало сессии: %d", f.lists)
	}
	h.keys("q", "j", "c")
	h.wantView("Do these first")
	h.keys("esc")
	h.wantNoView("Do these first")
	h.wantSelected("ep.1")
	if len(f.launches)+len(f.sent) != 0 {
		t.Fatalf("отправлено: %v %v", f.launches, f.sent)
	}
}

// Enter на готовой обязательной задаче: выбор переходит к ней, и для неё открывается
// окно агента — как a на ней самой.
func TestBlockedEnterOpensAgentForBlocker(t *testing.T) {
	f := newFakeAgents()
	h := blockedHarness(t, f)
	h.keys("a", "enter")
	h.wantSelected("bl")
	h.wantView("Claude Code", "Блокер", "❯ /implement bl")
	h.wantNoView("Do these first")
}

// A: Enter сразу запускает новую сессию для обязательной задачи в последнем аккаунте.
func TestBlockedQuickLaunchesBlocker(t *testing.T) {
	f := newFakeAgents()
	f.cfg.LastAccount = accOffice.Dir
	h := blockedHarness(t, f)
	h.keys("A")
	h.wantView("Do these first", "▶ P0 bl  Блокер")
	if len(f.launches) != 0 {
		t.Fatalf("A на ждущей задаче запустил: %v", f.launches)
	}
	h.keys("enter")
	if !slices.Equal(f.launches, []string{"/h/.claude-office|/p/proj|bl|/implement bl"}) {
		t.Fatalf("launches = %v", f.launches)
	}
	h.wantSelected("bl")
}

// Обязательная задача уже в работе: окно так и пишет; o открывает её сессию, куда её
// отправлял bdv. Без живой сессии o отказывает, а Enter ведёт к задаче, ничего не
// запуская.
func TestBlockedInProgressOpensSession(t *testing.T) {
	fx := strings.Replace(fixtureMain, `{"id":"bl","title":"Блокер","status":"open"`, `{"id":"bl","title":"Блокер","status":"in_progress"`, 1)
	f := newFakeAgents()
	f.records = []agent.Dispatch{{Project: "/p/proj", Issue: "bl", Account: accMain.Dir, SessionID: "proj-free", Name: "proj-free"}}
	h := newFlatHarness(t, fx, func(o *Options) {
		o.Agents = f
		o.ProjectDir = "/p/proj"
		o.Project = "proj"
	})
	h.selectID("ep.1")
	h.keys("a")
	h.wantView("◐ P0 bl  Блокер · in progress", "Enter open its session")
	h.keys("o")
	if !slices.Equal(f.opened, []string{"/h/.claude|hc attach x"}) {
		t.Fatalf("opened = %v", f.opened)
	}
	h.wantNoView("Do these first")

	// Сессии больше нет.
	f.listing.Sessions = nil
	f.opened = nil
	h = newFlatHarness(t, fx, func(o *Options) {
		o.Agents = f
		o.ProjectDir = "/p/proj"
		o.Project = "proj"
	})
	h.selectID("ep.1")
	h.keys("a", "o")
	h.wantView("Do these first", "no live session for this task")
	h.keys("enter")
	h.wantSelected("bl")
	h.wantNoView("Do these first", "Claude Code")
	if len(f.opened)+len(f.launches) != 0 {
		t.Fatalf("opened %v launches %v", f.opened, f.launches)
	}
}

// Обязательная задача не подходит под поиск: Enter всё равно выбирает её (поиск
// сбрасывается, как при переходе по ссылке 1–9) и открывает окно агента.
func TestBlockedEnterLeavesSearch(t *testing.T) {
	h := blockedHarness(t, newFakeAgents())
	h.keys("/", "К", "а", "р", "т", "enter")
	h.wantSelected("ep.1")
	h.keys("a", "enter")
	h.wantSelected("bl")
	h.wantView("Claude Code", "❯ /implement bl")
}

// Блокеры по цепочке: ep.1 ждёт bl, bl ждёт lone — начинать с lone.
func TestBlockedChain(t *testing.T) {
	fx := strings.Replace(fixtureMain, `{"id":"bl","title":"Блокер","status":"open","priority":0,"issue_type":"bug",`,
		`{"id":"bl","title":"Блокер","status":"open","priority":0,"issue_type":"bug",
 "dependencies":[{"issue_id":"bl","depends_on_id":"lone","type":"blocks"}],`, 1)
	f := newFakeAgents()
	h := newFlatHarness(t, fx, func(o *Options) {
		o.Agents = f
		o.ProjectDir = "/p/proj"
		o.Project = "proj"
	})
	h.keys("j")
	h.wantSelected("ep.1")
	h.keys("a")
	h.wantView("▶ P3 lone  Контекст компании")
	// bl сама ждёт: не с неё начинать.
	if box := ansi.Strip(strings.Join(h.m.blockedLines(), "\n")); strings.Contains(box, "bl  Блокер") {
		t.Fatalf("в окне bl:\n%s", box)
	}
	h.keys("enter")
	h.wantSelected("lone")
	h.wantView("Claude Code")
}

// По-русски.
func TestBlockedWindowRU(t *testing.T) {
	f := newFakeAgents()
	h := blockedHarness(t, f, func(o *Options) { o.Lang = i18n.RU })
	h.keys("a")
	h.wantView("Сначала — обязательные задачи", "ep.1 «Карточка Записи» ждёт других задач", "Начать можно с:",
		"▶ P0 bl  Блокер", "Enter запустить её")
}

// selectID двигает выбор j до задачи id.
func (h *harness) selectID(id string) {
	h.t.Helper()
	h.keys("g")
	for range len(h.m.rows) {
		if h.m.SelectedID() == id {
			return
		}
		h.keys("j")
	}
	h.wantSelected(id)
}

// Блокеры ждут друг друга по кругу: начать не с чего — окно так и пишет, Enter ничего
// не делает. Окно влезает в 80×24.
func TestBlockedCycle(t *testing.T) {
	fx := strings.Replace(fixtureMain, `{"id":"bl","title":"Блокер","status":"open","priority":0,"issue_type":"bug",`,
		`{"id":"bl","title":"Блокер","status":"open","priority":0,"issue_type":"bug",
 "dependencies":[{"issue_id":"bl","depends_on_id":"ep.1","type":"blocks"}],`, 1)
	f := newFakeAgents()
	h := newFlatHarness(t, fx, func(o *Options) {
		o.Agents = f
		o.ProjectDir = "/p/proj"
		o.Project = "proj"
	})
	h.send(tea.WindowSizeMsg{Width: 80, Height: 24})
	h.selectID("ep.1")
	h.keys("a")
	h.wantView("wait for each other in a circle", "Esc close")
	h.wantFits(80, 24, "окно «Сначала»")
	h.keys("enter", "o")
	h.wantView("Do these first")
	h.wantSelected("ep.1")
	if len(f.launches)+len(f.opened) != 0 {
		t.Fatalf("launches %v opened %v", f.launches, f.opened)
	}
}
