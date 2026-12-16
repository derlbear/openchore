package config

import (
	"context"
	"strings"
	"testing"

	"github.com/liftedkilt/openchore/internal/model"
)

func TestFamilyConfigRoundTrip(t *testing.T) {
	ctx := context.Background()
	source := setupStore(t)
	cfg, err := Parse([]byte(`users:
  - name: Parent
    role: admin
  - name: Kid
family_tablet:
  idle_seconds: 0
  color_mode: time
  backdate_days: 0
farm:
  enabled: true
  mode: separate
  death_days: 4
rewards:
  - name: Bubble bath
    pet_action: wash
    cost: 8
    assignments:
      - assign_to: Kid
        cost: 7
  - name: Party hat
    pet_action: accessory
    pet_item: party_hat
    cost: 13
  - name: Cinema
    cost: 9
    limits:
      allowed_days: [fri, weekends]
      max_per_day: 1
      max_per_week: 2
chores:
  - title: Recycling
    points: 2
    schedules:
      - assign_to: Kid
        specific_date: "2026-01-03"
      - assign_to: Kid
        days: [mon]
        available_at: "08:00"
      - assign_to: Kid
        days: [mon]
        available_at: "17:00"
  - title: Practice
    category: optional
    owner: Kid
    schedules:
      - assign_to: Kid
        days: [tue]
streak_rewards:
  - days: 7
    bonus_points: 9
    label: Week
`))
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(ctx, source, cfg); err != nil {
		t.Fatal(err)
	}
	out, err := Export(ctx, source, Sections())
	if err != nil {
		t.Fatal(err)
	}
	yaml, err := Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(yaml), "pet_action: wash") || !strings.Contains(string(yaml), "stock: null") {
		t.Fatal("export omitted wash or unlimited stock")
	}
	target := setupStore(t)
	imported, err := Parse(yaml)
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(ctx, target, imported); err != nil {
		t.Fatal(err)
	}
	mode, err := target.PetMode(ctx)
	if err != nil || mode != model.PetModeSeparate {
		t.Fatalf("farm mode = %q, %v", mode, err)
	}
	if settings, err := target.GetSetting(ctx, TabletSetting); err != nil || settings != `{"idle_seconds":0,"color_mode":"time","backdate_days":0}` {
		t.Fatalf("tablet settings = %q, %v", settings, err)
	}
	rewards, err := target.ListRewardsWithAssignments(ctx)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, reward := range rewards {
		counts[reward.PetAction]++
		switch reward.PetAction {
		case model.PetActionWash:
			if reward.Name != "Bubble bath" || reward.Cost != 8 || len(reward.Assignments) != 1 ||
				reward.Assignments[0].CustomCost == nil || *reward.Assignments[0].CustomCost != 7 {
				t.Fatalf("custom wash configuration was lost: %+v", reward)
			}
		case "":
			l, err := target.GetRewardLimits(ctx, reward.ID)
			if err != nil || l == nil || l.MaxPerDay != 1 || l.MaxPerWeek != 2 || l.WeekdayMask != 97 {
				t.Fatalf("reward limits = %+v, %v", l, err)
			}
		}
	}
	if counts[model.PetActionWash] != 1 || counts[model.PetActionFeed] != 1 ||
		counts[model.PetActionPlay] != 1 || counts[model.PetActionAccessory] != 5 {
		t.Fatalf("unexpected starter catalog: %v", counts)
	}
	var restoredKid int64
	users, err := target.ListUsers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, profile := range users {
		if profile.Name == "Kid" {
			restoredKid = profile.ID
		}
	}
	self, err := target.ListOwnChores(ctx, restoredKid)
	if err != nil || len(self) != 1 || self[0].Title != "Practice" {
		t.Fatalf("own chores = %+v, %v", self, err)
	}
	p, err := InspectImport(ctx, target, yaml, Sections(), ModeUpdate)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range p.Changes {
		if change.Status != "unchanged" {
			t.Errorf("export differs after round trip: %+v", change)
		}
	}
	p, err = InspectImport(ctx, target, []byte(`users:
  - name: Kid
    age: 12
  - name: Sibling
`), []string{"users"}, ModeAdd)
	if err != nil || len(p.Changes) != 2 || p.Changes[0].Status != "unchanged" || p.Changes[1].Status != "new" {
		t.Fatalf("add-only preview = %+v, %v", p, err)
	}
}
