package model

import "testing"

func TestFamilyTaskWindowsCrossWeeksAndYears(t *testing.T) {
	p := FamilyTaskPlan{Anchor: "2026-12-28", Weeks: 1, FirstDay: 4, LastDay: 6, ActiveFrom: "2026-12-28"}
	for _, row := range []struct{ date, start, end string }{
		{"2026-12-31", "", ""}, {"2027-01-01", "2027-01-01", "2027-01-03"},
		{"2027-01-03", "2027-01-01", "2027-01-03"}, {"2027-01-04", "", ""},
		{"2027-01-08", "2027-01-08", "2027-01-10"},
	} {
		w, ok := p.Window(row.date)
		if ok != (row.start != "") || w.Start != row.start || w.End != row.end {
			t.Errorf("%s: %+v %v", row.date, w, ok)
		}
	}
	p.Anchor, p.ActiveFrom, p.Weeks, p.FirstDay, p.LastDay = "2026-03-23", "2026-03-23", 2, 0, 13
	w, ok := p.Window("2026-04-05")
	if !ok || w.Start != "2026-03-23" || w.End != "2026-04-05" {
		t.Fatalf("DST-crossing cycle: %+v", w)
	}
	w, ok = p.Window("2026-04-06")
	if !ok || w.Start != "2026-04-06" || w.End != "2026-04-19" {
		t.Fatalf("next cycle: %+v", w)
	}
}
