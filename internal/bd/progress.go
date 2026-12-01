package bd

import (
	"encoding/json"
	"strconv"
)

// Поля metadata, в которые агент пишет план задачи: сколько в нём шагов, сколько
// сделано и что делается сейчас (bd update --set-metadata).
const (
	MetaProgressTotal = "progress_total"
	MetaProgressDone  = "progress_done"
	MetaProgressStep  = "progress_step"
)

// Progress — сделанные шаги плана агента: Done из Total, Step — текущий шаг.
type Progress struct {
	Done, Total int
	Step        string
}

// Percent — доля сделанных шагов в процентах, округлённая вниз.
func (p Progress) Percent() int {
	if p.Total <= 0 {
		return 0
	}
	return p.Done * 100 / p.Total
}

// Progress — прогресс задачи по плану агента в metadata. ok=false — показывать нечего:
// задача закрыта (она и так сделана), metadata нет или это не объект, плана нет или его
// total не целое > 0. Done вне
// 0..Total прижимается к краю, нечисловой — 0.
func (is *Issue) Progress() (Progress, bool) {
	if is.Status == "closed" {
		return Progress{}, false
	}
	var meta map[string]json.RawMessage
	if json.Unmarshal(is.Metadata, &meta) != nil {
		return Progress{}, false
	}
	total, ok := metaInt(meta[MetaProgressTotal])
	if !ok || total <= 0 {
		return Progress{}, false
	}
	done, _ := metaInt(meta[MetaProgressDone])
	var step string
	_ = json.Unmarshal(meta[MetaProgressStep], &step)
	return Progress{Done: min(max(done, 0), total), Total: total, Step: step}, true
}

// metaInt — целое из значения metadata: JSON-число или строка с числом.
func metaInt(raw json.RawMessage) (int, bool) {
	var n int
	if json.Unmarshal(raw, &n) == nil {
		return n, true
	}
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	return n, err == nil
}
