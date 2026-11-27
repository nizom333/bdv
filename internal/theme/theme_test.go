package theme

import "testing"

// По умолчанию и для неизвестного имени — тема терминала; у каждой темы заданы все
// цвета статусов и меток.
func TestLookup(t *testing.T) {
	if Lookup("").Name != Terminal || Lookup("нет такой").Name != Terminal {
		t.Fatal("по умолчанию не тема терминала")
	}
	if Lookup("nord").Name != "nord" {
		t.Fatal("nord не найдена")
	}
	seen := map[string]bool{}
	for _, th := range All {
		if seen[th.Name] {
			t.Fatalf("тема %s дважды", th.Name)
		}
		seen[th.Name] = true
		for _, st := range []string{"in_progress", "blocked", "deferred", "closed"} {
			if c, ok := th.Status[st]; !ok || c.Dark == "" || c.Light == "" {
				t.Errorf("%s: нет цвета статуса %s", th.Name, st)
			}
		}
		if len(th.Labels) == 0 || th.Accent.Dark == "" || th.SelBg.Dark == "" {
			t.Errorf("%s: не все цвета", th.Name)
		}
	}
}
