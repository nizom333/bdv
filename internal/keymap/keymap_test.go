package keymap

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// По умолчанию каждая клавиша — сама себе; неменяемые клавиши проходят как есть.
func TestDefaultResolve(t *testing.T) {
	m := Default()
	for _, k := range []string{"y", "C", "c", "/", "[", "j", "enter", "1", "?"} {
		if got, ok := m.Resolve(k); !ok || got != k {
			t.Errorf("Resolve(%q) = %q, %v", k, got, ok)
		}
	}
	if m.Key(CopyCommand) != "C" || m.Key(ToggleClosed) != "c" {
		t.Fatalf("умолчания: %q %q", m.Key(CopyCommand), m.Key(ToggleClosed))
	}
}

// Переназначенное действие откликается на новую клавишу (Resolve отдаёт его клавишу по
// умолчанию — её понимает экран), прежняя клавиша не работает.
func TestSetAndResolve(t *testing.T) {
	m, err := Default().Set(CopyCommand, "K")
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := m.Resolve("K"); !ok || got != "C" {
		t.Fatalf("K → %q, %v", got, ok)
	}
	if _, ok := m.Resolve("C"); ok {
		t.Fatal("прежняя клавиша C всё ещё работает")
	}
	if got := m.Overrides(); !reflect.DeepEqual(got, map[string]string{"copy_command": "K"}) {
		t.Fatalf("overrides %v", got)
	}
	// Освободившуюся C можно отдать другому действию.
	if m, err = m.Set(ToggleClosed, "C"); err != nil {
		t.Fatal(err)
	}
	if got, _ := m.Resolve("C"); got != "c" {
		t.Fatalf("C → %q", got)
	}
	// Своя клавиша по умолчанию — отличие убирается.
	m = m.Reset(CopyCommand)
	if _, has := m.Overrides()["copy_command"]; has || m.Key(CopyCommand) != "C" {
		t.Fatalf("reset: %v", m.Overrides())
	}
}

// Неменяемая и занятая клавиши — отказ с причиной; занятая называет действие.
func TestSetRejects(t *testing.T) {
	m := Default()
	for _, k := range []string{"j", "enter", "esc", "1", "?", "s", "q", "ctrl+c", "", "ab"} {
		if _, err := m.Set(CopyID, k); !errors.Is(err, ErrReserved) {
			t.Errorf("%q: %v", k, err)
		}
	}
	_, err := m.Set(CopyID, "Y")
	var taken TakenError
	if !errors.As(err, &taken) || taken.By != CopyTitle {
		t.Fatalf("Y занята: %v", err)
	}
}

// New: отличия из файла; неизвестное действие, неменяемая и занятая клавиша пропускаются
// и попадают в список пропущенного. Две записи на одну клавишу — её получает действие,
// которое раньше в Defs (copy_title раньше copy_command).
func TestNewSkipsBad(t *testing.T) {
	m, bad := New(map[string]string{"copy_command": "K", "nope": "x", "copy_id": "j", "copy_title": "K"})
	if m.Key(CopyTitle) != "K" || m.Key(CopyID) != "y" || m.Key(CopyCommand) != "C" {
		t.Fatalf("keys %q %q %q", m.Key(CopyCommand), m.Key(CopyID), m.Key(CopyTitle))
	}
	if len(bad) != 3 {
		t.Fatalf("bad %v", bad)
	}
}

// Render подставляет текущие клавиши в метки {k:<умолчание>}; прочие фигурные скобки
// ({id} шаблонов агента) не трогает.
func TestRender(t *testing.T) {
	m, _ := Default().Set(CopyCommand, "K")
	got := m.Render("{k:C} command · {k:y} ID · {id} {k:j}")
	if got != "K command · y ID · {id} {k:j}" {
		t.Fatalf("got %q", got)
	}
}

// Раздел keys в config.json читается и пишется, другие разделы файла остаются.
func TestLoadSave(t *testing.T) {
	p := filepath.Join(t.TempDir(), "bdv", "config.json")
	if over, err := Load(p); err != nil || len(over) != 0 {
		t.Fatalf("нет файла: %v %v", over, err)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(`{"agent":{"command":"/x {id}"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Save(p, map[string]string{"copy_command": "K"}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), `"/x {id}"`) || !strings.Contains(string(b), `"copy_command": "K"`) {
		t.Fatalf("файл:\n%s", b)
	}
	over, err := Load(p)
	if err != nil || over["copy_command"] != "K" {
		t.Fatalf("load %v %v", over, err)
	}
}

// Файл, записанный самим bdv, читается как был: переназначения проверяются на
// столкновения по итоговой карте, а не по одному. Так работает и обмен клавишами.
func TestNewWholeMap(t *testing.T) {
	m, bad := New(map[string]string{"copy_id": "Y", "copy_title": "K"})
	if len(bad) != 0 || m.Key(CopyID) != "Y" || m.Key(CopyTitle) != "K" {
		t.Fatalf("bad %v keys %q %q", bad, m.Key(CopyID), m.Key(CopyTitle))
	}
	m, bad = New(map[string]string{"copy_id": "Y", "copy_title": "y"})
	if len(bad) != 0 || m.Key(CopyID) != "Y" || m.Key(CopyTitle) != "y" {
		t.Fatalf("обмен: bad %v keys %q %q", bad, m.Key(CopyID), m.Key(CopyTitle))
	}
	if got, _ := m.Resolve("y"); got != "Y" {
		t.Fatalf("y → %q", got)
	}
	// Клавиша по умолчанию действия, которое не переназначено, — занята.
	m, bad = New(map[string]string{"copy_command": "c"})
	if len(bad) != 1 || m.Key(CopyCommand) != "C" || m.Key(ToggleClosed) != "c" {
		t.Fatalf("занятая: bad %v", bad)
	}
}

// c — клавиша вкладки «Сессии» (скопировать команду сессии): её можно оставить или
// вернуть «закрытым», но не отдать другому действию.
func TestCOnlyForClosed(t *testing.T) {
	m, err := Default().Set(ToggleClosed, "H")
	if err != nil {
		t.Fatal(err)
	}
	var pinned PinnedError
	if _, err := m.Set(OpenSession, "c"); !errors.As(err, &pinned) || pinned.For != ToggleClosed {
		t.Fatalf("open_session→c: %v", err)
	}
	// И пока c у «закрытых», отказ тот же — а не «занята»: перенос «закрытых» не поможет.
	if _, err := Default().Set(OpenSession, "c"); !errors.As(err, &pinned) {
		t.Fatalf("по умолчанию open_session→c: %v", err)
	}
	if _, err := m.Set(ToggleClosed, "c"); err != nil {
		t.Fatalf("toggle_closed→c: %v", err)
	}
	if _, bad := New(map[string]string{"toggle_closed": "H", "open_session": "c"}); len(bad) != 1 {
		t.Fatalf("из файла: bad %v", bad)
	}
}
