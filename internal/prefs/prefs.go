// Package prefs — настройки интерфейса bdv (раздел "ui" файла ~/.config/bdv/config.json):
// язык, где показывать карточку задачи, цветовая тема и что делает колесо мыши. Меняются
// на странице «bdv» экрана настроек.
package prefs

import (
	"github.com/nizom333/bdv/internal/files"
	"github.com/nizom333/bdv/internal/i18n"
)

// Где карточка задачи: справа от списка (по умолчанию) или под ним.
const (
	CardRight  = "right"
	CardBottom = "bottom"
)

// Что делает колесо мыши над списком: двигает выбор (по умолчанию) или листает список,
// не трогая выбор и карточку.
const (
	WheelSelect = "select"
	WheelScroll = "scroll"
)

// Prefs — настройки интерфейса; пустое поле — по умолчанию.
type Prefs struct {
	// Lang — "en", "ru" или "" — по системе (LC_ALL, LC_MESSAGES, LANG).
	Lang string `json:"lang,omitempty"`
	// Card — CardRight, CardBottom или "" — справа.
	Card string `json:"card,omitempty"`
	// Theme — имя цветовой темы (internal/theme); "" — цвета терминала.
	Theme string `json:"theme,omitempty"`
	// Wheel — WheelSelect, WheelScroll или "" — двигает выбор.
	Wheel string `json:"wheel,omitempty"`
	// Priority — вид подписи приоритета (card.PrioText): "words", "bars", "code" или
	// "" — код со словом.
	Priority string `json:"priority,omitempty"`
}

// Language — язык интерфейса: BDV_LANG из окружения главнее всего, затем Lang, затем
// язык системы.
func (p Prefs) Language(getenv func(string) string) i18n.Lang {
	if getenv("BDV_LANG") == "" {
		switch p.Lang {
		case "ru":
			return i18n.RU
		case "en":
			return i18n.EN
		}
	}
	return i18n.Detect(getenv)
}

// Load читает раздел "ui"; нет файла или раздела — пусто.
func Load(path string) (Prefs, error) {
	var p Prefs
	err := files.LoadSection(path, "ui", &p)
	return p, err
}

// Save записывает раздел "ui", сохраняя остальные разделы файла.
func Save(path string, p Prefs) error { return files.SaveSection(path, "ui", p) }
