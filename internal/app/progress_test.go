package app

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/nizom333/bdv/internal/agent"
)

// fixtureProgress — fixtureQueue, где агент записал план задачи a: 3 шага из 5, сейчас
// «тесты».
func fixtureProgress() string {
	return strings.Replace(fixtureQueue, `"title":"Схема","status":"open"`,
		`"title":"Схема","status":"open","metadata":{"progress_total":5,"progress_done":3,"progress_step":"тесты"}`, 1)
}

// Задача с планом агента: в строке списка справа «60%», в карточке — поле Progress с
// полосой, шагами, процентом и текущим шагом. У задачи без плана процента нет.
func TestProgressInListAndCard(t *testing.T) {
	h := newHarness(t, fixtureProgress())
	selectID(h, "a")
	var a, b string
	for _, l := range h.treeLines() {
		switch {
		case strings.Contains(l, "Схема"):
			a = l
		case strings.Contains(l, "API"):
			b = l
		}
	}
	if !strings.HasSuffix(strings.TrimRight(a, " "), "60%") {
		t.Fatalf("row a = %q", a)
	}
	if strings.Contains(b, "%") {
		t.Fatalf("row b without a plan = %q", b)
	}
	h.wantView("Progress", "3/5 · 60% · тесты")
}

// Окно очереди показывает процент текущей задачи в строке «Now».
func TestProgressInQueueWindow(t *testing.T) {
	clock := &queueClock{t: fixedNow}
	f := &fakeAgents{launched: agent.Launched{ID: "q1", Name: "a"}}
	f.accs = []agent.Account{accMain}
	h := newHarness(t, fixtureProgress(), func(o *Options) {
		o.Agents = f
		o.ProjectDir = "/p/proj"
		o.Project = "proj"
		o.Now = clock.now
	})
	h.keys("]")
	h.wantSelected("group:rel")
	h.keys("a", "enter", "a")
	for _, l := range h.viewLines() {
		if p := ansi.Strip(l); strings.Contains(p, "Now") && strings.Contains(p, "a") {
			if !strings.Contains(p, "60%") {
				t.Fatalf("Now line = %q", p)
			}
			return
		}
	}
	h.t.Fatalf("no Now line in the queue window:\n%s", ansi.Strip(h.view()))
}
