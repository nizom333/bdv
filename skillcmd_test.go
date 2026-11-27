package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nizom333/bdv/internal/i18n"
)

func runS(dirs []string, args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := runSkill(args, dirs, &out, &errb, i18n.For(i18n.EN))
	return code, out.String(), errb.String()
}

// Без подкоманды — текст скилла: frontmatter с именем и описанием для Claude Code.
func TestSkillShow(t *testing.T) {
	for _, args := range [][]string{nil, {"show"}} {
		code, out, _ := runS(nil, args...)
		if code != 0 || !strings.HasPrefix(out, "---\nname: bdv\ndescription: ") || !strings.Contains(out, "bdv list") {
			t.Fatalf("%v: code %d out %q", args, code, out)
		}
	}
}

// install пишет skills/bdv/SKILL.md в каждую папку аккаунта; --dir — только в неё.
func TestSkillInstall(t *testing.T) {
	a, b, c := t.TempDir(), t.TempDir(), t.TempDir()
	code, out, errs := runS([]string{a, b}, "install")
	if code != 0 || strings.Count(out, "skill written") != 2 {
		t.Fatalf("code %d out %q err %q", code, out, errs)
	}
	for _, d := range []string{a, b} {
		got, err := os.ReadFile(filepath.Join(d, "skills", "bdv", "SKILL.md"))
		if err != nil || string(got) != skillText {
			t.Fatalf("%s: %v", d, err)
		}
	}
	if code, _, _ := runS([]string{a}, "install", "--dir", c); code != 0 {
		t.Fatalf("--dir: code %d", code)
	}
	if _, err := os.Stat(filepath.Join(c, "skills", "bdv", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
}

// Ни одной папки — код 1 с подсказкой; лишние слова и --dir без install — код 2.
func TestSkillErrors(t *testing.T) {
	if code, _, errs := runS(nil, "install"); code != 1 || !strings.Contains(errs, "--dir") {
		t.Fatalf("no dirs: code %d err %q", code, errs)
	}
	for _, args := range [][]string{{"bogus"}, {"--dir", "x"}, {"install", "--dir"}} {
		if code, _, _ := runS(nil, args...); code != 2 {
			t.Errorf("%v: code %d", args, code)
		}
	}
}

// Папки для install — только существующие папки аккаунтов: без ~/.claude на диске
// скилл туда не пишется.
func TestSkillDirsOnlyExisting(t *testing.T) {
	home := t.TempDir()
	work := filepath.Join(home, ".claude-work")
	if err := os.MkdirAll(filepath.Join(work, "sessions"), 0o755); err != nil {
		t.Fatal(err)
	}
	got := skillDirs(noEnv, home)
	if len(got) != 1 || got[0] != work {
		t.Fatalf("dirs = %v", got)
	}
	if err := os.Mkdir(filepath.Join(home, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := skillDirs(noEnv, home); len(got) != 2 {
		t.Fatalf("с ~/.claude: %v", got)
	}
}

// --dir без значения — «--dir needs a value», код 2.
func TestSkillDirNeedsValue(t *testing.T) {
	for _, args := range [][]string{{"install", "--dir"}, {"install", "--dir="}} {
		if code, _, errs := runS(nil, args...); code != 2 || !strings.Contains(errs, "--dir needs a value") {
			t.Errorf("%v: code %d err %q", args, code, errs)
		}
	}
}
