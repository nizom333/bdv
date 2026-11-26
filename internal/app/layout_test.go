package app

import "testing"

// Русская раскладка (ЙЦУКЕН, «Русская — ПК»): буквы и знаки читаются как клавиши на
// тех же местах QWERTY — экран тот же, что после английской клавиши.
func TestRussianLayoutActsLikeQwerty(t *testing.T) {
	pairs := []struct{ ru, en string }{
		{"о", "j"}, // вниз
		{"ь", "m"}, // комментарий
		{",", "?"}, // клавиша «?» в русской раскладке печатает «,»
		{".", "/"}, // клавиша «/» — «.»
		{"ы", "s"}, // настройки
		{"с", "c"}, // закрытые
		{"К", "R"}, // готовые
		{"ъ", "]"}, // вкладка
	}
	for _, p := range pairs {
		ru, en := newFlatHarness(t, fixtureMain), newFlatHarness(t, fixtureMain)
		ru.keys(p.ru)
		en.keys(p.en)
		if ru.view() != en.view() {
			t.Errorf("%q не как %q:\n%s\n---\n%s", p.ru, p.en, ru.view(), en.view())
		}
	}
}

// В строке поиска русские буквы — текст, а не клавиши.
func TestRussianLayoutTypesInSearch(t *testing.T) {
	h := newFlatHarness(t, fixtureMain)
	h.keys(".", "к", "о", "н", "т")
	h.wantIDs("lone")
}

// Настройки bd — s (как в окне агента); «,» — справка: в русской раскладке на месте
// «?» печатается «,».
func TestSettingsKeyIsS(t *testing.T) {
	h := newFlatHarness(t, fixtureMain)
	h.keys(",")
	h.wantView("Help")
	h.keys("esc", "s")
	h.wantView("◆ Settings")
}
