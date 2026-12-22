package store

import (
	"testing"

	"github.com/liftedkilt/openchore/internal/model"
)

func TestVacationWindowKeepsIdentity(t *testing.T) {
	v := VacationPlan{
		Periods: []VacationPeriod{{Start: "2026-12-24", End: "2027-01-03"}},
		Rules:   map[int64]string{1: "regular", 2: "vacation"},
	}
	window := model.TaskWindow{Start: "2026-12-21", End: "2026-12-27"}
	if got := v.window(1, window); got.Start != window.Start || got.End != "2026-12-23" {
		t.Fatalf("regular window = %+v", got)
	}
	if got := v.window(2, window); got != window || v.Active(2, "2026-12-23") || !v.Active(2, "2027-01-03") {
		t.Fatalf("vacation window = %+v", got)
	}
	if got := v.window(42, window); got != window {
		t.Fatalf("default window = %+v", got)
	}
}
