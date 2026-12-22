package api_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
	"github.com/liftedkilt/openchore/internal/store"
)

func TestVacationPlanFiltersChoresAndPoints(t *testing.T) {
	t.Chdir(t.TempDir())
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Child")
	ctx := t.Context()
	now := time.Now()
	today, tomorrow := now.Format(model.DateFormat), now.AddDate(0, 0, 1).Format(model.DateFormat)
	required := env.createScheduledChore(t, "School task", kid, map[string]any{"category": "required", "missed_penalty_value": 5})
	core := env.createScheduledChore(t, "Household task", kid, map[string]any{"category": "core", "points_value": 3})
	holiday := env.createScheduledChore(t, "Holiday task", kid, map[string]any{"category": "optional", "points_value": 1})
	lookup := func(id int) int64 {
		t.Helper()
		schedule, err := env.store.GetSchedule(ctx, int64(id))
		if err != nil || schedule == nil {
			t.Fatalf("schedule %d: %v", id, err)
		}
		return schedule.ChoreID
	}
	rule := store.VacationPlan{
		Periods: []store.VacationPeriod{{Start: today, End: today}},
		Rules:   map[int64]string{lookup(required): "regular", lookup(holiday): "vacation"},
	}
	path := "/api/admin/settings/" + store.VacationSetting
	data, _ := json.Marshal(rule)
	env.expectStatus(t, "PUT", path, map[string]string{"value": string(data)}, childHeaders(kid), http.StatusForbidden).Body.Close()
	env.expectStatus(t, "PUT", path, map[string]string{"value": `{"periods":[{"start":"2026-03-08","end":"2026-03-01"}]}`}, adminHeaders(), http.StatusBadRequest).Body.Close()
	env.expectStatus(t, "PUT", path, map[string]string{"value": string(data)}, adminHeaders(), http.StatusOK).Body.Close()
	loaded, err := env.store.Vacation(ctx)
	if err != nil || loaded.Active(lookup(required), today) || !loaded.Active(lookup(required), tomorrow) || loaded.Active(lookup(holiday), tomorrow) {
		t.Fatalf("invalid vacation boundaries: %+v (%v)", loaded, err)
	}

	var chores []model.ScheduledChore
	decodeBody(t, env.expectStatus(t, "GET", fmt.Sprintf("/api/users/%d/chores?date=%s", kid, today), nil, nil, http.StatusOK), &chores)
	if len(chores) != 2 {
		t.Fatalf("expected the household and holiday chores, got %+v", chores)
	}
	if err := env.store.SetPetMode(ctx, model.PetModeSeparate); err != nil {
		t.Fatal(err)
	}
	if _, err := env.store.SetPetSettings(ctx, true, nil); err != nil {
		t.Fatal(err)
	}
	complete := func(id int, want int) {
		t.Helper()
		env.expectStatus(t, "POST", fmt.Sprintf("/api/schedules/%d/complete", id), map[string]string{"completion_date": today}, childHeaders(kid), want).Body.Close()
	}
	complete(required, http.StatusConflict)
	if err := env.store.DebitMissedChore(ctx, int64(kid), int64(required), 5, today); !errors.Is(err, store.ErrVacationInactive) {
		t.Fatalf("inactive chore was not protected against a missed-task penalty: %v", err)
	}
	complete(core, http.StatusCreated)
	complete(holiday, http.StatusCreated)
	if got, err := env.store.GetPointBalance(ctx, int64(kid)); err != nil || got != 4 {
		t.Fatalf("inactive required chore blocked points: %d (%v)", got, err)
	}
	if account, err := env.store.PetPoints(ctx, int64(kid)); err != nil || account.Balance != 4 {
		t.Fatalf("wrong pet points: %+v (%v)", account, err)
	}
	if streak, err := env.store.GetUserStreak(ctx, int64(kid)); err != nil || streak == nil || streak.CurrentStreak != 1 {
		t.Fatalf("inactive required chore blocked streak: %+v (%v)", streak, err)
	}
}
