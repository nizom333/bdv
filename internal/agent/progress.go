package agent

import (
	"strings"

	"github.com/nizom333/bdv/internal/bd"
)

// progressRule — правило прогресса для сессии задачи (ProgressRule). Агент держит в
// metadata задачи план из шагов, bdv показывает по нему процент (bd.Issue.Progress).
// Отдельного хода правило не стоит: команда bd идёт перед той, что агент запускает и так.
const progressRule = "bdv progress for beads task {id}: before the work, split it into 3-6 steps and record the plan: " +
	"`bd update {id} --set-metadata {total}=N --set-metadata {done}=0 --set-metadata {step}=\"<first step>\"`. " +
	"After each finished step, raise {done} and set the next {step} the same way; if the plan changes, update {total}. " +
	"Put these bd commands in front of a shell command you run anyway (`bd update ...; <command>`), so they cost no extra turn."

// ProgressRule — правило прогресса для сессии задачи id: уходит в системный промпт
// (LaunchSpec.Rule), а не в команду, — /implement получает ту же команду, что и без него.
// Перед командой агента bd идёт через «;»: не записался прогресс — работа всё равно идёт.
func ProgressRule(id string) string {
	return strings.NewReplacer("{id}", id, "{total}", bd.MetaProgressTotal,
		"{done}", bd.MetaProgressDone, "{step}", bd.MetaProgressStep).Replace(progressRule)
}
