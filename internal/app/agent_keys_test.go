package app

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/nizom333/bdv/internal/agent"
	"github.com/nizom333/bdv/internal/card"
)

// c — скопировать команду для любой строки: окно закрывается, тост говорит, куда
// вставить.
func TestAgentCopyKey(t *testing.T) {
	f := newFakeAgents()
	h := agentHarness(t, f)
	h.keys("a", "c")
	if !slices.Equal(h.copied, []string{"/implement ep.1"}) || len(f.sent) != 0 {
		t.Fatalf("copied = %v, sent = %v", h.copied, f.sent)
	}
	h.wantNoView("Claude Code")
	h.wantStatus("⧉ /implement ep.1 copied · paste into proj-free (main)")

	// На строке «новая сессия» — просто копия.
	h.keys("a", "g", "c")
	if len(h.copied) != 2 || len(f.launches) != 0 {
		t.Fatalf("copied = %v, launches = %v", h.copied, f.launches)
	}
	h.wantStatus("⧉ /implement ep.1 copied")
}

// В русской раскладке «с» — та же клавиша, что c.
func TestAgentCopyKeyRussianLayout(t *testing.T) {
	h := agentHarness(t, newFakeAgents())
	h.keys("a", "с")
	if !slices.Equal(h.copied, []string{"/implement ep.1"}) {
		t.Fatalf("copied = %v", h.copied)
	}
}

// n — новая сессия в аккаунте, выбранном стрелками; выбор запоминается.
func TestAgentNewKeyUsesChosenAccount(t *testing.T) {
	f := newFakeAgents()
	h := agentHarness(t, f)
	h.keys("a", "n")
	if !slices.Equal(f.launches, []string{"/h/.claude|/p/proj|ep.1|/implement ep.1"}) {
		t.Fatalf("launches = %v", f.launches)
	}
	f.launches = nil
	h.keys("a", "right", "n") // ←→ работают с любой строки
	if !slices.Equal(f.launches, []string{"/h/.claude-office|/p/proj|ep.1|/implement ep.1"}) {
		t.Fatalf("launches = %v", f.launches)
	}
	h.keys("a")
	h.wantView("← office →")
}

// Строка клавиш: c копирует, n — новая сессия.
func TestAgentKeysLineHasCopyAndNew(t *testing.T) {
	h := agentHarness(t, newFakeAgents())
	h.keys("a")
	h.wantView("c copy", "n new", "Esc close")
}

// Состояние значком в цвете: свободна — зелёный (как закрытая задача), занята — жёлтый (как в работе).
func TestAgentStatusColors(t *testing.T) {
	lipgloss.SetColorProfile(termenv.ANSI256)
	defer lipgloss.SetColorProfile(termenv.Ascii)
	h := agentHarness(t, newFakeAgents())
	h.keys("a")
	// Строка сессии name от рамки окна до имени: значок состояния — перед именем.
	line := func(name string) string {
		for _, l := range h.viewLines() {
			if i := strings.Index(l, name); i >= 0 {
				return l[strings.LastIndex(l[:i], "│"):i]
			}
		}
		t.Fatalf("нет строки %s", name)
		return ""
	}
	want := func(status, word string) []string {
		return sgrBefore(t, card.StatusStyle(status).Render(word), word)
	}
	if got, w := sgrBefore(t, line("rh-free"), "●"), want("closed", "●"); !slices.Equal(got, w) {
		t.Errorf("free: %v, want %v", got, w)
	}
	if got, w := sgrBefore(t, line("proj-busy"), "◐"), want("in_progress", "◐"); !slices.Equal(got, w) {
		t.Errorf("busy: %v, want %v", got, w)
	}
}

// Эпик — спека: a и A берут шаблон для эпиков (/implement-spec {id}).
func TestAgentEpicUsesSpecTemplate(t *testing.T) {
	f := newFakeAgents()
	f.cfg.LastAccount = accMain.Dir
	h := agentHarness(t, f)
	h.keys("k")
	h.wantSelected("ep")
	h.keys("a")
	h.wantView("❯ /implement-spec ep")
	h.keys("esc", "A")
	if !slices.Equal(f.launches, []string{"/h/.claude|/p/proj|ep|/implement-spec ep"}) {
		t.Fatalf("launches = %v", f.launches)
	}
}

// Шаблон для эпиков правится в настройках окна, второй строкой.
func TestAgentSettingsSpecTemplate(t *testing.T) {
	f := newFakeAgents()
	h := agentHarness(t, f)
	h.keys("k", "a", "s")
	h.wantView("epics", "/implement-spec {id}")
	h.keys("j", "enter", "ctrl+u")
	h.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/spec {id}"), Paste: true})
	h.keys("enter")
	if len(f.saved) != 1 || f.saved[0].SpecCommand != "/spec {id}" || f.saved[0].Command != "" {
		t.Fatalf("saved = %+v", f.saved)
	}
	h.keys("esc")
	h.wantView("❯ /spec ep")
}

// Окно знает, что задача уже отправлена: в шапке «↳ сессия · состояние», у сессий —
// какую задачу bdv отправлял в них последней (эта — акцентом), в подсказке — словом.
func TestAgentWindowShowsTaskSessions(t *testing.T) {
	f := newFakeAgents()
	f.records = []agent.Dispatch{
		{Project: "/p/proj", Issue: "ep.1", Account: accMain.Dir, SessionID: "proj-busy", Name: "proj-busy"},
		{Project: "/p/proj", Issue: "bl", Account: accOffice.Dir, SessionID: "rh-free", Name: "rh-free"},
		{Project: "/p/other", Issue: "zz", Account: accMain.Dir, SessionID: "proj-free", Name: "proj-free"},
	}
	h := agentHarness(t, f)
	h.keys("a")
	h.wantView("↳ proj-busy · busy")
	got := h.agentList()
	want := []string{
		"+ New session ← main →",
		"▸ ● proj-free main Herdr", // запись другого проекта не видна
		"● rh-free office Herdr bl",
		"● ghost office Desktop",
		"◐ proj-busy main tmux ep.1",
		"○ proj-bg main background",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("list:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	h.keys("j", "j", "j")
	h.wantView("busy · this task is here · Enter queues the command")
}

// Аккаунт новой сессии — по папке, а не по номеру: после скрытия другого аккаунта в
// настройках он тот же (номер указал бы мимо списка или на чужой аккаунт).
func TestAgentNewAccountSurvivesSettings(t *testing.T) {
	f := newFakeAgents()
	work := agent.Account{Name: "work", Dir: "/h/.claude-work"}
	f.accs = append(f.accs, work)
	f.cfg.LastAccount = work.Dir
	h := agentHarness(t, f)
	h.keys("a")
	h.wantView("← work →")
	h.keys("s", "j", "j", "j", "j", " ", "esc") // скрыть office
	if !slices.Equal(f.accountSets, []string{"/h/.claude-office|office|true"}) {
		t.Fatalf("hidden = %v", f.accountSets)
	}
	h.wantView("← work →")
	h.keys("n")
	if !slices.Equal(f.launches, []string{"/h/.claude-work|/p/proj|ep.1|/implement ep.1"}) {
		t.Fatalf("launches = %v", f.launches)
	}
}

// Ресайз держит выбранную строку в видимой части списка.
func TestAgentResizeKeepsCursorVisible(t *testing.T) {
	h := agentHarness(t, newFakeAgents())
	h.keys("a", "G")
	h.wantView("▸ ○ proj-bg")
	h.send(tea.WindowSizeMsg{Width: 100, Height: 14})
	h.wantView("▸ ○ proj-bg")
}

// Совсем узко строка клавиш теряет подписи, но Enter и Esc на месте.
func TestAgentKeysWithoutLabelsWhenTiny(t *testing.T) {
	h := agentHarness(t, newFakeAgents())
	h.send(tea.WindowSizeMsg{Width: 24, Height: 30})
	h.keys("a")
	box := strings.Join(h.agentBox(), "\n")
	if !strings.Contains(box, "Enter") || !strings.Contains(box, "Esc") {
		t.Fatalf("keys line lost Enter or Esc:\n%s", box)
	}
}

// Сессия Claude Desktop (в том числе дочерняя) в списке: подпись — Desktop, Enter
// копирует команду и говорит, куда вставить.
func TestAgentDesktopSessionCopies(t *testing.T) {
	f := newFakeAgents()
	f.sendErr = &agent.Fallback{Reason: agent.ReasonNoTerminal}
	h := agentHarness(t, f)
	h.keys("a", "j", "j")
	h.wantView("▸ ● ghost", "Enter copies the command — paste it in Desktop")
}

// Заголовок задачи в шапке целиком: не влезает — переносится, а не обрезается.
func TestAgentHeaderShowsFullTitle(t *testing.T) {
	h := agentHarness(t, newFakeAgents())
	h.send(tea.WindowSizeMsg{Width: 28, Height: 40})
	h.keys("a")
	box := h.agentBox()
	if !strings.Contains(box[0], "Карточка") || strings.Contains(box[0], "Записи") || !strings.Contains(box[1], "Записи") {
		t.Fatalf("title not wrapped:\n%s", strings.Join(box, "\n"))
	}
}

// Дочерние сессии Claude Desktop — под родителем, деревом, как в Desktop. Родитель
// открыт и в терминале (та же сессия) — дети под строкой Desktop.
func TestAgentDesktopChildrenNested(t *testing.T) {
	f := newFakeAgents()
	f.accs = []agent.Account{accMain}
	orch := sess("orch", "/p/proj", accMain, agent.Herdr, false)
	orchDesk := desktop(sess("orch", "/p/proj", accMain, agent.Clipboard, false))
	orchDesk.PID = 2
	sec := desktop(sess("sec", "/p/proj", accMain, agent.Clipboard, true))
	sec.Parent = "orch"
	perf := desktop(sess("perf", "/p/proj/.claude/worktrees/perf", accMain, agent.Clipboard, false))
	perf.Parent = "orch"
	f.listing = agent.Listing{Sessions: []agent.Session{sec, orch, perf, orchDesk}}
	h := agentHarness(t, f)
	h.keys("a")
	want := []string{
		"+ New session",
		"▸ ● orch Herdr",
		"● orch Desktop",
		"├ ● perf Desktop",
		"└ ◐ sec Desktop",
	}
	if got := h.agentList(); !slices.Equal(got, want) {
		t.Fatalf("list:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
