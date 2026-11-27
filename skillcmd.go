package main

import (
	_ "embed"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/nizom333/bdv/internal/agent"
	"github.com/nizom333/bdv/internal/files"
	"github.com/nizom333/bdv/internal/i18n"
)

// bdv skill — скилл Claude Code, по которому агенты узнают про bdv list и bdv group:
//
//	bdv skill                   напечатать SKILL.md
//	bdv skill install           записать в <аккаунт>/skills/bdv/SKILL.md всех аккаунтов
//	bdv skill install --dir D   записать в D/skills/bdv/SKILL.md (например, .claude проекта)
//
// Скилл короткий и отсылает к --help: флаги живут в одном месте — в справке bdv.

//go:embed skill/SKILL.md
var skillText string

// skillDirs — существующие папки видимых аккаунтов Claude Code (как в окне агента):
// без ~/.claude на диске скилл туда не пишется.
func skillDirs(getenv func(string) string, home string) []string {
	cfg, _ := agent.LoadConfig(files.ConfigPath(getenv, home))
	var dirs []string
	for _, a := range agent.Accounts(cfg, home) {
		if st, err := os.Stat(a.Dir); err == nil && st.IsDir() {
			dirs = append(dirs, a.Dir)
		}
	}
	return dirs
}

// runSkill выполняет bdv skill; dirs — папки аккаунтов для install без --dir.
// Код выхода: 0 — успех, 1 — не удалось записать, 2 — неверные аргументы.
func runSkill(args []string, dirs []string, stdout, stderr io.Writer, t *i18n.Catalog) int {
	usage := func() int {
		fmt.Fprintln(stderr, t.SkillUsage)
		return 2
	}
	cmd, dir := "", ""
	for i := 0; i < len(args); i++ {
		if _, v, ok, err := flagValue(args, &i, "--dir"); ok {
			if err != nil {
				fmt.Fprintf(stderr, "bdv skill: %s\n", argError(err, t))
				return usage()
			}
			dir = v
			continue
		}
		switch a := args[i]; {
		case a == "-h" || a == "--help":
			fmt.Fprintln(stdout, t.SkillUsage)
			return 0
		case cmd == "" && (a == "show" || a == "install"):
			cmd = a
		default:
			return usage()
		}
	}
	if cmd != "install" {
		if dir != "" {
			return usage()
		}
		fmt.Fprint(stdout, skillText)
		return 0
	}
	if dir != "" {
		dirs = []string{dir}
	}
	if len(dirs) == 0 {
		fmt.Fprintf(stderr, "bdv skill: %s\n", t.SkillNoDirs)
		return 1
	}
	code := 0
	for _, d := range dirs {
		p := filepath.Join(d, "skills", "bdv", "SKILL.md")
		err := os.MkdirAll(filepath.Dir(p), 0o755)
		if err == nil {
			err = os.WriteFile(p, []byte(skillText), 0o644)
		}
		if err != nil {
			fmt.Fprintf(stderr, "bdv skill: %v\n", err)
			code = 1
			continue
		}
		fmt.Fprintln(stdout, t.SkillInstalled(p))
	}
	return code
}
