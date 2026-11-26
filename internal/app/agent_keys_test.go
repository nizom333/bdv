package app

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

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
	h.wantNoView("Send ep.1")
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

// n — новая сессия в аккаунте строки под курсором.
func TestAgentNewKeyUsesRowAccount(t *testing.T) {
	f := newFakeAgents()
	h := agentHarness(t, f)
	// Курсор на ghost (office): вторая сессия проекта.
	h.keys("a", "j", "n")
	if !slices.Equal(f.launches, []string{"/h/.claude-office|/p/proj|ep.1|/implement ep.1"}) {
		t.Fatalf("launches = %v", f.launches)
	}
	f.launches = nil
	h.keys("a", "n") // proj-free — основной
	if !slices.Equal(f.launches, []string{"/h/.claude|/p/proj|ep.1|/implement ep.1"}) {
		t.Fatalf("launches = %v", f.launches)
	}
}

// Сессия, в терминал которой не вписать, — «только копия», а не «→ буфер»: это
// настоящая сессия, а не отдельная строка для копирования.
func TestAgentCopyOnlyRow(t *testing.T) {
	h := agentHarness(t, newFakeAgents())
	h.keys("a")
	h.wantView("ghost")
	h.wantNoView("→ clipboard")
	for _, l := range h.agentList() {
		if strings.Contains(l, "ghost") && !strings.HasSuffix(l, "⧉ copy only") {
			t.Fatalf("ghost: %q", l)
		}
	}
	h.wantView("c copy", "n new")
}

// Статус цветом: свободна — зелёная (как закрытая задача), занята — жёлтая (как в работе).
func TestAgentStatusColors(t *testing.T) {
	lipgloss.SetColorProfile(termenv.ANSI256)
	defer lipgloss.SetColorProfile(termenv.Ascii)
	h := agentHarness(t, newFakeAgents())
	h.keys("a")
	// Строка сессии name после её имени (в имени proj-busy тоже есть «busy»).
	line := func(name string) string {
		for _, l := range h.viewLines() {
			if i := strings.Index(l, name); i >= 0 {
				return l[i+len(name):]
			}
		}
		t.Fatalf("нет строки %s", name)
		return ""
	}
	want := func(status, word string) []string {
		return sgrBefore(t, card.StatusStyle(status).Render(word), word)
	}
	if got, w := sgrBefore(t, line("ghost"), "free"), want("closed", "free"); !slices.Equal(got, w) {
		t.Errorf("free: %v, want %v", got, w)
	}
	if got, w := sgrBefore(t, line("proj-busy"), "busy"), want("in_progress", "busy"); !slices.Equal(got, w) {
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
	h.wantView("Command: /implement-spec ep")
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
	h.wantView("Epic command", "/implement-spec {id}")
	h.keys("j", "enter", "ctrl+u")
	h.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/spec {id}"), Paste: true})
	h.keys("enter")
	if len(f.saved) != 1 || f.saved[0].SpecCommand != "/spec {id}" || f.saved[0].Command != "" {
		t.Fatalf("saved = %+v", f.saved)
	}
	h.keys("esc")
	h.wantView("Command: /spec ep")
}
