package app

import (
	"errors"
	"reflect"
	"testing"

	"github.com/nizom333/bdv/internal/view"
)

// viewHarness — харнес с вида start (nil — по умолчанию); сохранения копятся в saved.
func viewHarness(t *testing.T, fixture string, start *view.State, saved *[]view.State) *harness {
	t.Helper()
	return newHarness(t, fixture, func(o *Options) {
		o.ProjectDir = "/work/app"
		o.View = start
		o.SaveView = func(s view.State) error {
			*saved = append(*saved, s)
			return nil
		}
	})
}

// Сохранённый вид восстанавливается при запуске: вкладка и фильтры.
func TestViewRestored(t *testing.T) {
	var saved []view.State
	h := viewHarness(t, fixtureSpecs, &view.State{Tab: "specs", ShowClosed: true, Hidden: []string{"in_progress"}}, &saved)
	h.wantTab("specs")
	if !h.m.opts.ShowClosed || h.m.opts.GroupByPriority || !h.m.opts.Hidden["in_progress"] {
		t.Fatalf("opts %+v", h.m.opts)
	}
	h.wantTree("Закрытая спека")
	h.wantNoView("Спека вкладок") // in_progress скрыт
	if len(saved) != 0 {
		t.Fatalf("без изменений сохранять нечего: %+v", saved)
	}
}

// Каждое изменение вида сохраняется сразу, с папкой проекта; повтор того же — нет.
func TestViewSavedOnChange(t *testing.T) {
	var saved []view.State
	h := viewHarness(t, fixtureMain, nil, &saved)
	h.keys("c")
	h.keys("j") // движение курсора — не вид
	h.keys("]")
	want := []view.State{
		{Project: "/work/app", Tab: "tasks", ShowClosed: true, GroupByPriority: true},
		{Project: "/work/app", Tab: "specs", ShowClosed: true, GroupByPriority: true},
	}
	if !reflect.DeepEqual(saved, want) {
		t.Fatalf("saved\n%+v\nwant\n%+v", saved, want)
	}
}

// Неизвестная или скрытая вкладка в файле — старт с Tasks.
func TestViewUnknownTab(t *testing.T) {
	var saved []view.State
	h := viewHarness(t, fixtureMain, &view.State{Tab: "sessions", GroupByPriority: true}, &saved)
	h.wantTab("tasks")
}

// bdv <id> — посмотреть задачу: вид этого запуска не сохраняется, сохранённый фильтр
// не меняется ни от reveal, ни от клавиш.
func TestViewNotSavedWithInitialID(t *testing.T) {
	var saved []view.State
	h := newHarness(t, fixtureMain, func(o *Options) {
		o.ProjectDir, o.InitialID = "/work/app", "ep.2"
		o.View = &view.State{Tab: "specs", GroupByPriority: true}
		o.SaveView = func(s view.State) error { saved = append(saved, s); return nil }
	})
	h.wantSelected("ep.2")
	h.keys("e")
	if len(saved) != 0 {
		t.Fatalf("bdv <id> сохранил вид: %+v", saved)
	}
}

// Запись вида не удалась — она повторяется на следующем сообщении, а не теряется до
// следующей смены вида.
func TestViewSaveRetried(t *testing.T) {
	var saved []view.State
	fail := true
	h := newHarness(t, fixtureMain, func(o *Options) {
		o.ProjectDir = "/work/app"
		o.SaveView = func(s view.State) error {
			if fail {
				return errors.New("disk full")
			}
			saved = append(saved, s)
			return nil
		}
	})
	h.keys("c")
	fail = false
	h.keys("j") // вид тот же, но прошлая запись не удалась
	want := []view.State{{Project: "/work/app", Tab: "tasks", ShowClosed: true, GroupByPriority: true}}
	if !reflect.DeepEqual(saved, want) {
		t.Fatalf("saved\n%+v\nwant\n%+v", saved, want)
	}
}
