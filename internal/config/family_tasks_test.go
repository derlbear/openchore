package config

import (
	"strings"
	"testing"
)

func TestFamilyTaskYAMLRoundTrip(t *testing.T) {
	ctx := t.Context()
	source := setupStore(t)
	cfg, err := Parse([]byte(`users:
  - name: Parent
    role: admin
  - name: First
    role: child
  - name: Second
    role: child
chores:
  - title: Shared chore
    points: 2
    family_plans:
      - mode: joint
        weeks: 2
        first_day: 4
        last_day: 12
        target: 2
        members:
          - assign_to: First
            points: 2
          - assign_to: Second
            points: 3
`))
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(ctx, source, cfg); err != nil {
		t.Fatal(err)
	}
	ex, err := Export(ctx, source, []string{"users", "chores"})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := Marshal(ex)
	if err != nil {
		t.Fatal(err)
	}
	if len(ex.Chores) != 1 || len(ex.Chores[0].Schedules) != 0 || len(ex.Chores[0].FamilyPlans) != 1 {
		t.Fatalf("ordinary schedule projection leaked into export: %s", raw)
	}
	copy, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	target := setupStore(t)
	if err := Apply(ctx, target, copy); err != nil {
		t.Fatal(err)
	}
	check, err := InspectImport(ctx, target, raw, []string{"users", "chores"}, ModeUpdate)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range check.Changes {
		if change.Status != "unchanged" {
			t.Fatalf("round trip changed %s: %+v", change.Path, change)
		}
	}
	modified := strings.Replace(string(raw), "points: 3", "points: 4", 1)
	check, err = InspectImport(ctx, target, []byte(modified), []string{"users", "chores"}, ModeUpdate)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range check.Changes {
		if strings.Contains(change.Path, "family_plans") && change.Status == "changed" {
			return
		}
	}
	t.Fatalf("updated member points were not previewed: %+v", check)
}
