// Package keymap — клавиши действий главного экрана bdv, которые человек может сменить.
//
// Экран понимает клавиши по умолчанию; Map.Resolve переводит нажатую клавишу в клавишу
// по умолчанию её действия, поэтому код клавиш экрана от переназначения не меняется.
// Отличия от умолчаний хранятся в разделе "keys" файла ~/.config/bdv/config.json.
package keymap

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"unicode/utf8"

	"github.com/nizom333/bdv/internal/agent"
)

// Action — действие главного экрана; строка — имя в разделе "keys" config.json.
type Action string

// Действия, которые можно переназначить.
const (
	CopyID       Action = "copy_id"
	CopyTitle    Action = "copy_title"
	CopyDesc     Action = "copy_desc"
	CopyCard     Action = "copy_card"
	CopyCommand  Action = "copy_command"
	ToggleClosed Action = "toggle_closed"
	Statuses     Action = "statuses"
	ToggleEvents Action = "toggle_events"
	ToggleGroups Action = "toggle_groups"
	ReadyOnly    Action = "ready_only"
	TabPrev      Action = "tab_prev"
	TabNext      Action = "tab_next"
	Search       Action = "search"
	Refresh      Action = "refresh"
	Comment      Action = "comment"
	Agent        Action = "agent"
	AgentNew     Action = "agent_new"
	OpenSession  Action = "open_session"
	Mark         Action = "mark"
	GroupAdd     Action = "group_add"
	GroupRemove  Action = "group_remove"
	Mouse        Action = "mouse"
	HideCard     Action = "hide_card"
)

// Def — действие и его клавиша по умолчанию.
type Def struct {
	Action Action
	Key    string
}

// Defs — все переназначаемые действия в порядке страницы «Клавиши» экрана настроек.
var Defs = []Def{
	{CopyID, "y"}, {CopyTitle, "Y"}, {CopyDesc, "D"}, {CopyCard, "M"}, {CopyCommand, "C"},
	{ToggleClosed, "c"}, {Statuses, "f"}, {ToggleEvents, "e"}, {ToggleGroups, "p"}, {ReadyOnly, "R"},
	{TabPrev, "["}, {TabNext, "]"}, {Search, "/"}, {Refresh, "r"},
	{Comment, "m"}, {Agent, "a"}, {AgentNew, "A"}, {OpenSession, "o"},
	{Mark, "v"}, {GroupAdd, "t"}, {GroupRemove, "T"},
	{Mouse, "S"}, {HideCard, "z"},
}

// reserved — клавиши главного экрана, которые не отдаются действиям: навигация, Enter,
// Space, Esc, Tab, 1–9, Shift+↑↓, Ctrl+C и ? s q — справка, настройки и выход всегда на
// месте; x — остановка сессии во вкладке «Сессии».
var reserved = map[string]bool{
	"up": true, "down": true, "left": true, "right": true, "j": true, "k": true, "h": true, "l": true,
	"g": true, "G": true, "pgup": true, "pgdown": true, "home": true, "end": true,
	"enter": true, " ": true, "space": true, "esc": true, "tab": true, "shift+tab": true,
	"shift+up": true, "shift+down": true, "ctrl+c": true, "?": true, "s": true, "q": true, "x": true,
	"1": true, "2": true, "3": true, "4": true, "5": true, "6": true, "7": true, "8": true, "9": true,
}

// ErrReserved — клавишу нельзя отдать действию: она неменяемая или не одна клавиша.
var ErrReserved = errors.New("keymap: reserved key")

// TakenError — клавиша уже у другого действия.
type TakenError struct {
	Key string
	By  Action
}

// Error — текст для журналов; на экране отказ пишет каталог (KeyTaken).
func (e TakenError) Error() string { return fmt.Sprintf("keymap: %s is taken by %s", e.Key, e.By) }

// Map — клавиши действий. Значение неизменяемо: Set и Reset возвращают новую карту.
type Map struct {
	key map[Action]string // действие → текущая клавиша
	act map[string]Action // текущая клавиша → действие
}

// defaults — действие → клавиша по умолчанию.
var defaults = func() map[Action]string {
	d := map[Action]string{}
	for _, x := range Defs {
		d[x.Action] = x.Key
	}
	return d
}()

// byDefault — клавиша по умолчанию → её действие.
var byDefault = func() map[string]Action {
	d := map[string]Action{}
	for _, x := range Defs {
		d[x.Key] = x.Action
	}
	return d
}()

// Default — клавиши по умолчанию.
func Default() Map {
	m := Map{key: map[Action]string{}, act: map[string]Action{}}
	for _, d := range Defs {
		m.key[d.Action], m.act[d.Key] = d.Key, d.Action
	}
	return m
}

// New — умолчания с отличиями over (имя действия → клавиша). Столкновения ищутся по
// итоговой карте, поэтому файл, записанный bdv (в том числе с обменом клавишами y↔Y),
// читается как был. Пропускаются: неизвестное действие, неменяемая клавиша, клавиша
// по умолчанию действия, которое не переназначено, и вторая запись на одну клавишу
// (её получает действие, которое раньше в Defs). bad — что пропущено.
func New(over map[string]string) (m Map, bad []string) {
	want := map[Action]string{}
	for name, k := range over {
		a := Action(name)
		switch _, known := defaults[a]; {
		case !known:
			bad = append(bad, name)
		case check(a, k) != nil:
			bad = append(bad, name+"="+k)
		case k != defaults[a]:
			want[a] = k
		}
	}
	for {
		final := map[Action]string{}
		holders := map[string][]Action{} // клавиша → действия в порядке Defs
		for _, d := range Defs {
			k := d.Key
			if w, ok := want[d.Action]; ok {
				k = w
			}
			final[d.Action] = k
			holders[k] = append(holders[k], d.Action)
		}
		var drop []Action
		for k, as := range holders {
			if len(as) < 2 {
				continue
			}
			// Клавишу оставляет непереназначенное действие (это его умолчание), иначе
			// первое по Defs; остальные переназначения на неё пропускаются.
			keep := as[0]
			for _, a := range as {
				if _, moved := want[a]; !moved {
					keep = a
				}
			}
			for _, a := range as {
				if _, moved := want[a]; moved && a != keep {
					drop = append(drop, a)
					bad = append(bad, string(a)+"="+k)
				}
			}
		}
		if len(drop) == 0 {
			m = Map{key: final, act: map[string]Action{}}
			for a, k := range final {
				m.act[k] = a
			}
			slices.Sort(bad)
			return m, bad
		}
		for _, a := range drop {
			delete(want, a)
		}
	}
}

// Key — текущая клавиша действия a.
func (m Map) Key(a Action) string { return m.key[a] }

// IsDefault — у действия a клавиша по умолчанию.
func (m Map) IsDefault(a Action) bool { return m.key[a] == defaults[a] }

// Resolve переводит нажатую клавишу k в клавишу по умолчанию её действия: её понимает
// экран. Клавиша вне действий (навигация, цифры) проходит как есть. ok=false — у k
// больше нет действия: оно переназначено на другую клавишу.
func (m Map) Resolve(k string) (string, bool) {
	if a, ok := m.act[k]; ok {
		return defaults[a], true
	}
	if _, ok := byDefault[k]; ok {
		return "", false
	}
	return k, true
}

// Set отдаёт действию a клавишу k. Отказ — ErrReserved или TakenError.
func (m Map) Set(a Action, k string) (Map, error) {
	if _, ok := defaults[a]; !ok {
		return m, fmt.Errorf("keymap: unknown action %s", a)
	}
	// Сначала — что клавишу не отдать вовсе (закреплена, неменяемая): иначе «занята»
	// уводит не туда — освобождать её бесполезно.
	if err := check(a, k); err != nil {
		return m, err
	}
	if by, ok := m.act[k]; ok && by != a {
		return m, TakenError{Key: k, By: by}
	}
	n := m.clone()
	delete(n.act, n.key[a])
	n.key[a], n.act[k] = k, a
	return n, nil
}

// Reset возвращает действию a клавишу по умолчанию; если она занята, действия меняются
// клавишами.
func (m Map) Reset(a Action) Map {
	d := defaults[a]
	n := m.clone()
	if by, ok := n.act[d]; ok && by != a {
		n.key[by], n.act[n.key[a]] = n.key[a], by
	} else {
		delete(n.act, n.key[a])
	}
	n.key[a], n.act[d] = d, a
	return n
}

// Overrides — отличия от умолчаний для раздела "keys".
func (m Map) Overrides() map[string]string {
	out := map[string]string{}
	for _, d := range Defs {
		if k := m.key[d.Action]; k != d.Key {
			out[string(d.Action)] = k
		}
	}
	return out
}

// label — метка клавиши действия в тексте: {k:<клавиша по умолчанию>}.
var label = regexp.MustCompile(`\{k:([^{}]+)\}`)

// Render подставляет в s текущие клавиши вместо меток {k:<умолчание>}; метка
// неизвестной клавиши остаётся как есть.
func (m Map) Render(s string) string {
	return label.ReplaceAllStringFunc(s, func(t string) string {
		if a, ok := byDefault[label.FindStringSubmatch(t)[1]]; ok {
			return m.key[a]
		}
		return t
	})
}

// clone — копия карты: Set и Reset не меняют исходную.
func (m Map) clone() Map {
	n := Map{key: make(map[Action]string, len(m.key)), act: make(map[string]Action, len(m.act))}
	for a, k := range m.key {
		n.key[a] = k
	}
	for k, a := range m.act {
		n.act[k] = a
	}
	return n
}

// SessionsTabKeys — клавиши вкладки «Сессии», которые не меняются: c — скопировать
// команду сессии, x — остановить. x не отдаётся никому (reserved), c — только
// «закрытым задачам» (pinned): на главном экране это их место, а во вкладке «Сессии»
// другое действие на c пропадало бы.
var SessionsTabKeys = []string{"c", "x"}

// pinned — клавиша → единственное действие, которому её можно отдать.
var pinned = map[string]Action{"c": ToggleClosed}

// PinnedError — клавиша закреплена за действием For и другому не отдаётся.
type PinnedError struct {
	Key string
	For Action
}

// Error — текст для журналов; на экране отказ пишет каталог (KeyPinned).
func (e PinnedError) Error() string { return fmt.Sprintf("keymap: %s is only for %s", e.Key, e.For) }

// check — можно ли отдать действию a клавишу k: nil, PinnedError или ErrReserved.
func check(a Action, k string) error {
	if p, ok := pinned[k]; ok && p != a {
		return PinnedError{Key: k, For: p}
	}
	if reserved[k] || !singleKey(k) {
		return ErrReserved
	}
	return nil
}

// singleKey — k — одна клавиша: символ или сочетание вида ctrl+x / alt+x.
func singleKey(k string) bool {
	if utf8.RuneCountInString(k) == 1 {
		return true
	}
	for _, p := range []string{"ctrl+", "alt+"} {
		if len(k) > len(p) && k[:len(p)] == p && utf8.RuneCountInString(k[len(p):]) == 1 {
			return true
		}
	}
	return false
}

// Load читает раздел "keys" файла настроек bdv; нет файла или раздела — пусто.
func Load(path string) (map[string]string, error) {
	over := map[string]string{}
	if err := agent.LoadSection(path, "keys", &over); err != nil {
		return nil, err
	}
	return over, nil
}

// Save записывает раздел "keys", сохраняя остальные разделы файла.
func Save(path string, over map[string]string) error {
	return agent.SaveSection(path, "keys", over)
}
