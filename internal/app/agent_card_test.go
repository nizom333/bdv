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
