package app

import (
	"reflect"
	"slices"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/nizom333/bdv/internal/view"
)

// --- Вид между запусками ---
//
// Фильтры (c, e, p, R, окно статусов f) и активная вкладка живут в view.State: main
// читает его из файла проекта (Options.View), модель отдаёт изменения в Options.SaveView
// сразу, как вид поменялся. Поиск и курсор не хранятся.

// tabByName — вкладка по имени Model.Tab.
func tabByName(name string) (tab, bool) {
	for t := range tabCount {
		if t.String() == name {
			return t, true
		}
	}
	return 0, false
}

// viewState — текущий вид для файла проекта.
func (m Model) viewState() view.State {
	var hidden []string
	for s, on := range m.opts.Hidden {
		if on {
			hidden = append(hidden, s)
		}
	}
	slices.Sort(hidden)
	return view.State{
		Project: m.projectDir(), Tab: m.tab.String(), Hidden: hidden,
		ShowClosed: m.opts.ShowClosed, ShowEvents: m.opts.ShowEvents,
		GroupByPriority: m.opts.GroupByPriority, ReadyOnly: m.opts.ReadyOnly,
	}
}

// applyView ставит сохранённый вид s до первой загрузки. Вкладка «Сессии» без claude
// и любая вкладка при bdv <id> (задачу показывает дерево Tasks) не восстанавливаются.
func (m *Model) applyView(s view.State) {
	m.opts.ShowClosed, m.opts.ShowEvents = s.ShowClosed, s.ShowEvents
	m.opts.GroupByPriority, m.opts.ReadyOnly = s.GroupByPriority, s.ReadyOnly
	m.opts.Hidden = map[string]bool{}
	for _, st := range s.Hidden {
		// closed скрывает только c: иначе закрытые пропали бы мимо c без способа вернуть.
		if st != "closed" {
			m.opts.Hidden[st] = true
		}
	}
	if t, ok := tabByName(s.Tab); ok && m.o.InitialID == "" && (t != tabSessions || m.o.Agents != nil) {
		m.tab = t
	}
}

// persistView отдаёт вид в Options.SaveView, если он изменился с прошлой удачной
// записи. Ошибка записи не мешает работе: вид — удобство, а не данные; запись
// повторится на следующем сообщении. Пишет сразу, а не
// командой Bubble Tea: команды идут параллельно, и старый вид мог бы записаться
// после нового; файл в пару сотен байт пишется за доли миллисекунды и только при
// изменении вида, а не на каждое сообщение.
func (m *Model) persistView() {
	if m.o.SaveView == nil {
		return
	}
	s := m.viewState()
	if reflect.DeepEqual(s, m.savedView) {
		return
	}
	if m.o.SaveView(s) == nil {
		m.savedView = s
	}
}

// firstTabLoads — после первой загрузки: фоновое чтение (loadExtras: Память, Шаблоны,
// свои статусы) и данные восстановленной ленивой вкладки. Вторая ветка нужна только
// «Сессиям»: Память и Шаблоны уже читаются, и loadTab повтор отсекает.
func (m *Model) firstTabLoads() tea.Cmd {
	cmd := m.loadExtras()
	if l := m.lazyOf(m.tab); l != nil && !l.loaded {
		cmd = tea.Batch(cmd, m.loadTab(m.tab))
	}
	return cmd
}
