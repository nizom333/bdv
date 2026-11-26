package app

import (
	"testing"
	"time"

	"github.com/nizom333/bdv/internal/agent"
)

// После отправки карточка задачи показывает сессию и её состояние.
func TestAgentCardShowsSession(t *testing.T) {
	f := newFakeAgents()
	now := fixedNow
	h := agentHarness(t, f, func(o *Options) { o.Now = func() time.Time { return now } })
	h.wantNoCard("Session")
	h.keys("a", "enter")
	if len(f.records) != 1 || f.records[0].Issue != "ep.1" || f.records[0].Project != "/p/proj" || f.records[0].SessionID != "proj-free" {
		t.Fatalf("records = %+v", f.records)
	}
	h.wantCard("Session proj-free · main · free → Herdr")

	// Сессия занялась — после обновления (не чаще раза в 10 секунд) строка новая.
	f.listing.Sessions[2].Busy = true
	h.keys("r")
	h.wantCard("Session proj-free · main · free")
	now = now.Add(11 * time.Second)
	h.keys("r")
	h.wantCard("Session proj-free · main · busy → Herdr")

	// Сессию закрыли.
	f.listing.Sessions = f.listing.Sessions[:2]
	now = now.Add(11 * time.Second)
	h.keys("r")
	h.wantCard("Session proj-free · main · closed")
}

// Запуск новой сессии тоже записывается: фоновая по своему id.
func TestAgentCardShowsLaunchedSession(t *testing.T) {
	f := newFakeAgents()
	f.launched = agent.Launched{ID: "bg-proj-bg", Name: "proj-bg"}
	h := agentHarness(t, f)
	h.keys("a", "g", "enter")
	if len(f.records) != 1 || f.records[0].ID != "bg-proj-bg" || f.records[0].Account != accMain.Dir {
		t.Fatalf("records = %+v", f.records)
	}
	h.wantCard("Session proj-bg · main · background")
}

// Копия — не отправка: записи нет.
func TestAgentCopyIsNotRecorded(t *testing.T) {
	f := newFakeAgents()
	h := agentHarness(t, f)
	h.keys("a", "c")
	if len(f.records) != 0 {
		t.Fatalf("records = %+v", f.records)
	}
	h.wantNoCard("Session")
}

// Список карточки, запрошенный до отправки, пришёл после неё: он не перекрывает
// свежий (иначе только что запущенная сессия была бы «closed» до следующего опроса).
func TestAgentCardIgnoresListFromBeforeSend(t *testing.T) {
	f := newFakeAgents()
	f.records = []agent.Dispatch{{Project: "/p/proj", Issue: "ep.1", Account: accMain.Dir, SessionID: "gone", Name: "old"}}
	now := fixedNow
	h := agentHarness(t, f, func(o *Options) { o.Now = func() time.Time { return now } })
	all := f.listing.Sessions
	f.listing.Sessions = all[:3] // фоновой proj-bg ещё нет
	h.holdAg = true
	now = now.Add(time.Minute)
	h.keys("r") // запрос списка для старой записи — задержан
	stale := h.held
	h.held = nil
	h.holdAg = false
	f.listing.Sessions = all
	f.launched = agent.Launched{ID: "bg-proj-bg", Name: "proj-bg"}
	h.keys("a", "g", "enter")
	h.wantCard("Session proj-bg · main · background")
	h.held = stale
	h.release()
	h.wantCard("Session proj-bg · main · background")
}

// Сессия, куда не вписать, в карточке — «только копия».
func TestAgentCardCopyOnlySession(t *testing.T) {
	f := newFakeAgents()
	f.records = []agent.Dispatch{{Project: "/p/proj", Issue: "ep.1", Account: accOffice.Dir, SessionID: "ghost", Name: "ghost"}}
	h := agentHarness(t, f)
	h.keys("r")
	h.wantCard("Session ghost · office · free ⧉ copy only")
}

// Автообновление списка задач не запускает claude agents: строку Session обновляют
// движение по списку и r, а не таймер (иначе — процесс в 160 МБ каждые 10–20 секунд).
func TestAgentCardNoListOnIdlePolls(t *testing.T) {
	f := newFakeAgents()
	f.records = []agent.Dispatch{{Project: "/p/proj", Issue: "ep.1", Account: accMain.Dir, SessionID: "proj-free", Name: "proj-free"}}
	now := fixedNow
	h := agentHarness(t, f, func(o *Options) { o.Now = func() time.Time { return now } })
	h.wantCard("Session proj-free · main · free")
	lists := f.lists
	for range 6 {
		now = now.Add(11 * time.Second)
		h.tick()
	}
	if f.lists != lists {
		t.Fatalf("idle polls ran claude agents %d times", f.lists-lists)
	}
	h.keys("r")
	if f.lists != lists+1 {
		t.Fatalf("r must refresh the session line: %d", f.lists-lists)
	}
}
