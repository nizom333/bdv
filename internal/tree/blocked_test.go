package tree

import (
	"reflect"
	"testing"

	"github.com/nizom333/bdv/internal/bd"
)

// blocks — зависимость blocks: from ждёт on.
func blocks(is bd.Issue, on ...string) bd.Issue {
	for _, o := range on {
		is.Dependencies = append(is.Dependencies, bd.Dep{IssueID: is.ID, DependsOnID: o, Type: "blocks"})
	}
	return is
}

// fixtureBlocked:
//
//	ep (P1, ждёт open)        — заблокирован
//	  ep.1 (ждёт done)        — блокер закрыт: готов
//	  ep.2 (ждёт gone)        — блокера нет в выборке: заблокирован
//	open (P0)                 — блокер ep, готов
//	done (closed)             — закрытый блокер
//	solo (P2, ждёт open)      — заблокирован, без потомков
//	rel (P2, related на open) — не blocks: готов
func fixtureBlocked() []bd.Issue {
	rel := iss("rel", "", "open", "task", 2, "06")
	rel.Dependencies = []bd.Dep{
		{IssueID: "rel", DependsOnID: "open", Type: "related"},
		{IssueID: "rel", DependsOnID: "ep", Type: "parent-child"},
		// Чужая запись (issue_id не rel) не делает rel заблокированной.
		{IssueID: "other", DependsOnID: "open", Type: "blocks"},
	}
	return []bd.Issue{
		blocks(iss("ep", "", "in_progress", "epic", 1, "01"), "open"),
		blocks(iss("ep.1", "ep", "open", "task", 1, "02"), "done"),
		blocks(iss("ep.2", "ep", "open", "task", 1, "03"), "gone"),
		iss("open", "", "open", "bug", 0, "04"),
		iss("done", "", "closed", "task", 2, "05"),
		blocks(iss("solo", "", "open", "task", 2, "07"), "open", "done", "open"),
		rel,
	}
}

func TestBlockedBy(t *testing.T) {
	f := Build(fixtureBlocked())
	for _, c := range []struct {
		id   string
		want []string
	}{
		{"ep", []string{"open"}},   // открытый блокер
		{"ep.1", nil},              // закрытый блокер не держит
		{"ep.2", []string{"gone"}}, // блокер вне выборки считается открытым
		{"solo", []string{"open"}}, // повтор блокера — один раз
		{"rel", nil},               // related, parent-child и чужие записи — не блокеры
		{"open", nil},              // без зависимостей
		{"nope", nil},              // задачи нет
	} {
		if got := f.BlockedBy(c.id); !reflect.DeepEqual(got, c.want) {
			t.Errorf("BlockedBy(%q) = %v, want %v", c.id, got, c.want)
		}
	}
}

// ReadyOnly: остаются незаблокированные задачи. Дети ждущего эпика ждут вместе с ним
// (как в bd), даже если их собственный блокер закрыт: ep.1 скрыта.
func TestReadyOnlyFlat(t *testing.T) {
	f := Build(fixtureBlocked())
	o := Options{ReadyOnly: true}
	rows := Rows(f, o, Expansion{})
	if got, want := ids(rows), []string{"open", "rel"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ids = %v, want %v", got, want)
	}
	if rows[0].Context || rows[1].Context {
		t.Fatalf("контекст: open=%v rel=%v", rows[0].Context, rows[1].Context)
	}
	if got := ids(Rows(f, Options{}, Expansion{})); !reflect.DeepEqual(got, []string{"ep", "ep.1", "ep.2", "open", "rel", "solo"}) {
		t.Fatalf("без фильтра = %v", got)
	}
}

// С группами: пустые после фильтра группы не показываются, счётчик группы — видимые задачи.
func TestReadyOnlyGroups(t *testing.T) {
	f := Build(fixtureBlocked())
	o := Options{ReadyOnly: true, GroupByPriority: true}
	rows := Rows(f, o, Expansion{})
	if got, want := ids(rows), []string{"#P0", "open", "#P2", "rel"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ids = %v, want %v", got, want)
	}
	if rows[0].GroupCount != 1 || rows[2].GroupCount != 1 {
		t.Fatalf("счётчики групп: P0=%d P2=%d", rows[0].GroupCount, rows[2].GroupCount)
	}
	if got := GroupMembers(f, o, 2); len(got) != 1 || got[0].ID != "rel" {
		t.Fatalf("GroupMembers P2 = %v", got)
	}
}

// С поиском: задача проходит, если готова и совпадает с запросом.
func TestReadyOnlyWithQuery(t *testing.T) {
	f := Build(fixtureBlocked())
	if got := ids(Rows(f, Options{ReadyOnly: true, Query: "re"}, Expansion{})); !reflect.DeepEqual(got, []string{"rel"}) {
		t.Fatalf("re = %v", got)
	}
	if got := ids(Rows(f, Options{ReadyOnly: true, Query: "ep."}, Expansion{})); len(got) != 0 {
		t.Fatalf("ep. = %v", got)
	}
	if got := ids(Rows(f, Options{ReadyOnly: true, Query: "solo"}, Expansion{})); len(got) != 0 {
		t.Fatalf("solo = %v", got)
	}
}

// С закрытыми: закрытая незаблокированная задача видна, заблокированные — нет.
func TestReadyOnlyWithClosed(t *testing.T) {
	f := Build(fixtureBlocked())
	got := ids(Rows(f, Options{ReadyOnly: true, ShowClosed: true}, Expansion{}))
	if want := []string{"open", "rel", "done"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ids = %v, want %v", got, want)
	}
}

// WaitingCount — число ждущих задач (Forest.Waiting) среди видимых при переключателях c/e;
// запрос и ReadyOnly не учитываются. Закрытая задача не ждёт, даже с открытым блокером.
func TestWaitingCount(t *testing.T) {
	f := Build(fixtureBlocked())
	if got := WaitingCount(f, Options{}); got != 4 {
		t.Fatalf("WaitingCount = %d, want 4 (ep, ep.1, ep.2, solo)", got)
	}
	if got := WaitingCount(f, Options{ReadyOnly: true, Query: "zzz"}); got != 4 {
		t.Fatalf("WaitingCount с фильтрами = %d, want 4", got)
	}
	closed := blocks(iss("c", "", "closed", "task", 2, "08"), "open")
	f = Build(append(fixtureBlocked(), closed))
	if WaitingCount(f, Options{}) != 4 || WaitingCount(f, Options{ShowClosed: true}) != 4 {
		t.Fatalf("закрытая с открытым блокером: %d / %d", WaitingCount(f, Options{}), WaitingCount(f, Options{ShowClosed: true}))
	}
}

// Waiting: задача не закрыта и у неё есть открытый блокер или ждёт её родитель (ep.1:
// свой блокер закрыт, но ждёт эпик ep). Закрытая задача с открытым блокером не ждёт;
// BlockedBy по-прежнему перечисляет её блокеры (для карточки).
func TestWaitingPredicate(t *testing.T) {
	closed := blocks(iss("c", "", "closed", "task", 2, "08"), "open")
	f := Build(append(fixtureBlocked(), closed))
	for id, want := range map[string]bool{
		"ep": true, "ep.1": true, "ep.2": true, "solo": true, "rel": false, "open": false,
		"c": false, "nope": false,
	} {
		if got := f.Waiting(id); got != want {
			t.Errorf("Waiting(%q) = %v, want %v", id, got, want)
		}
	}
	if got := f.BlockedBy("c"); !reflect.DeepEqual(got, []string{"open"}) {
		t.Errorf("BlockedBy(c) = %v", got)
	}
}

// ReadyOnly с закрытыми: закрытая задача с открытым блокером не ждёт и остаётся видна.
func TestReadyOnlyKeepsClosedWithOpenBlocker(t *testing.T) {
	closed := blocks(iss("c", "", "closed", "task", 2, "08"), "open")
	f := Build(append(fixtureBlocked(), closed))
	got := ids(Rows(f, Options{ReadyOnly: true, ShowClosed: true}, Expansion{}))
	if want := []string{"open", "rel", "done", "c"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ids = %v, want %v", got, want)
	}
}

// Waiting не выделяет память: вызывается для каждой строки дерева при каждом рендере.
func TestWaitingNoAlloc(t *testing.T) {
	f := Build(fixtureBlocked())
	if n := testing.AllocsPerRun(100, func() { f.Waiting("solo"); f.Waiting("ep.1") }); n != 0 {
		t.Fatalf("Waiting: %v аллокаций", n)
	}
}

// StartFirst — с чего начать, чтобы взяться за задачу: блокеры по цепочке до задач,
// которые уже ничего не ждут (или которых нет в выборке), без повторов, по приоритету.
func TestStartFirst(t *testing.T) {
	f := Build([]bd.Issue{
		// app ждёт api и docs; api ждёт db и schema; schema ждёт db; db ничего не ждёт.
		blocks(iss("app", "", "open", "task", 2, "01"), "api", "docs", "done"),
		blocks(iss("api", "", "open", "task", 1, "02"), "db", "schema"),
		blocks(iss("schema", "", "open", "task", 1, "03"), "db"),
		iss("db", "", "open", "task", 2, "04"),
		iss("docs", "", "in_progress", "task", 0, "05"),
		iss("done", "", "closed", "task", 0, "06"),
		// lost ждёт задачу вне выборки.
		blocks(iss("lost", "", "open", "task", 2, "07"), "gone"),
		// a и b ждут друг друга, loop ждёт a.
		blocks(iss("a", "", "open", "task", 2, "08"), "b"),
		blocks(iss("b", "", "open", "task", 2, "09"), "a"),
		blocks(iss("loop", "", "open", "task", 2, "10"), "a"),
		// mix ждёт db (P2, раньше создана) и fresh (P2, позже) и old (P2, раньше всех).
		blocks(iss("mix", "", "open", "task", 2, "11"), "fresh", "db", "old"),
		iss("fresh", "", "open", "task", 2, "12"),
		iss("old", "", "open", "task", 2, "00"),
	})
	for _, c := range []struct {
		id   string
		want []string
	}{
		{"app", []string{"docs", "db"}},         // docs P0 выше db P2; закрытый done не держит
		{"api", []string{"db"}},                 // db — и сам блокер, и блокер schema: один раз
		{"db", nil},                             // ничего не ждёт
		{"lost", []string{"gone"}},              // задачи нет в выборке — её и надо сделать
		{"loop", nil},                           // круг: начать не с чего
		{"mix", []string{"old", "db", "fresh"}}, // равный приоритет — по дате создания
		{"nope", nil},                           // задачи нет
		{"done", nil},                           // закрытой ждать нечего
	} {
		if got := f.StartFirst(c.id); !reflect.DeepEqual(got, c.want) {
			t.Errorf("StartFirst(%q) = %v, want %v", c.id, got, c.want)
		}
	}
}

// Задача в ждущем эпике ждёт вместе с ним (как в bd): Waits называет эпик, StartFirst
// ведёт к тому, чего ждёт эпик. Ждущий блокер в работе остаётся в списке — за него уже
// взялись, — и цепочка идёт дальше. Задачи вне выборки — в конце, по id.
func TestStartFirstParentAndInProgress(t *testing.T) {
	f := Build([]bd.Issue{
		blocks(iss("epic", "", "in_progress", "epic", 1, "01"), "base"),
		iss("base", "", "open", "epic", 2, "02"),
		iss("child", "epic", "open", "task", 2, "03"),
		blocks(iss("app", "", "open", "task", 2, "04"), "work", "zz", "aa"),
		blocks(iss("work", "", "in_progress", "task", 1, "05"), "db"),
		iss("db", "", "open", "task", 2, "06"),
	})
	if !f.Waiting("child") || f.Ready("child") {
		t.Fatal("задача ждущего эпика не ждёт")
	}
	if got := f.Waits("child"); !reflect.DeepEqual(got, []string{"epic"}) {
		t.Fatalf("Waits(child) = %v", got)
	}
	if got := f.Waits("epic"); !reflect.DeepEqual(got, []string{"base"}) {
		t.Fatalf("Waits(epic) = %v", got)
	}
	if got := f.BlockedBy("child"); got != nil {
		t.Fatalf("BlockedBy(child) = %v: родитель — не связь blocks", got)
	}
	for _, c := range []struct {
		id   string
		want []string
	}{
		{"child", []string{"epic", "base"}},         // эпик в работе, а начинать с base
		{"app", []string{"work", "db", "aa", "zz"}}, // work в работе и ждёт db; вне выборки — по id
	} {
		if got := f.StartFirst(c.id); !reflect.DeepEqual(got, c.want) {
			t.Errorf("StartFirst(%q) = %v, want %v", c.id, got, c.want)
		}
	}
}

// Waiting и Waits согласованы: задача ждёт ровно тогда, когда Waits непуст. WaitCause
// называет предка, из-за которого она ждёт; у закрытой задачи и у корня — "".
func TestWaitsMatchesWaiting(t *testing.T) {
	closed := blocks(iss("c", "ep", "closed", "task", 2, "08"), "open")
	f := Build(append(fixtureBlocked(), closed))
	for _, id := range []string{"ep", "ep.1", "ep.2", "open", "done", "solo", "rel", "c", "nope"} {
		if got, want := len(f.Waits(id)) > 0, f.Waiting(id); got != want {
			t.Errorf("%s: Waits %v, Waiting %v", id, f.Waits(id), want)
		}
	}
	for id, want := range map[string]string{"ep.1": "ep", "ep.2": "ep", "ep": "", "c": "", "solo": ""} {
		if got := f.WaitCause(id); got != want {
			t.Errorf("WaitCause(%q) = %q, want %q", id, got, want)
		}
	}
}

// Тикет ждущего эпика в дереве тикетов ждёт эпика (⊘), а не стоит без пометки.
func TestTicketTreeWaitingEpic(t *testing.T) {
	f := Build([]bd.Issue{
		blocks(iss("ep", "", "open", "epic", 1, "01"), "base"),
		iss("base", "", "open", "epic", 1, "02"),
		iss("ep.1", "ep", "open", "task", 1, "03"),
		blocks(iss("ep.2", "ep", "open", "task", 1, "04"), "ep.1"),
	})
	rows := f.TicketTree("ep")
	if len(rows) != 2 {
		t.Fatalf("rows = %+v", rows)
	}
	for _, r := range rows {
		if r.Ready || !reflect.DeepEqual(r.Waits, []string{"ep"}) {
			t.Errorf("%s: Ready %v Waits %v, want ждёт ep", r.Issue.ID, r.Ready, r.Waits)
		}
	}
}

// WaitCause — предок, из-за которого задача ждёт: ближайший со своими открытыми
// блокерами, а не просто родитель (подэпик S сам ничего не ждёт — ждёт эпик E над ним).
func TestWaitCause(t *testing.T) {
	f := Build([]bd.Issue{
		blocks(iss("E", "", "open", "epic", 1, "01"), "base"),
		iss("base", "", "open", "epic", 1, "02"),
		iss("S", "E", "open", "epic", 1, "03"),
		iss("T", "S", "open", "task", 1, "04"),
		iss("D", "E", "open", "task", 1, "05"),
		iss("free", "", "open", "task", 1, "06"),
	})
	for id, want := range map[string]string{"T": "E", "D": "E", "S": "E", "E": "", "free": "", "base": ""} {
		if got := f.WaitCause(id); got != want {
			t.Errorf("WaitCause(%q) = %q, want %q", id, got, want)
		}
	}
	// Везде одна причина: и Waits (тикеты, bdv list, group show) называет E, а не S.
	if got := f.Waits("T"); !reflect.DeepEqual(got, []string{"E"}) {
		t.Errorf("Waits(T) = %v, want [E]", got)
	}
}

// Очередь группы берёт готовые задачи, пропуская тикеты ждущего эпика; когда остались
// только они — следующей нет (очередь встаёт на паузу).
func TestGroupNextSkipsWaitingEpic(t *testing.T) {
	g := []string{GroupLabel("g")}
	waiting := iss("a", "E", "open", "task", 0, "03")
	waiting.Labels = g
	ready := iss("b", "", "open", "task", 2, "04")
	ready.Labels = g
	issues := []bd.Issue{
		blocks(iss("E", "", "open", "epic", 1, "01"), "base"),
		iss("base", "", "open", "epic", 1, "02"),
		waiting, ready,
	}
	s, ok := Build(issues).Set(GroupSet, "g")
	if !ok {
		t.Fatal("нет группы g")
	}
	if n := s.Next(); n == nil || n.ID != "b" {
		t.Fatalf("Next = %v, want b (a ждёт эпика E)", n)
	}
	issues[3].Status = "closed"
	s, _ = Build(issues).Set(GroupSet, "g")
	if n := s.Next(); n != nil {
		t.Fatalf("Next = %v, want nil: остался только ждущий a", n.ID)
	}
}
