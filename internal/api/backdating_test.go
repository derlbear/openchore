package api_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
)

func TestBackdatedCompletionAppliesPointsAfterApproval(t *testing.T) {
	t.Chdir(t.TempDir())
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Child")
	ctx := t.Context()
	now := time.Now()
	yesterday := now.AddDate(0, 0, -1).Format(model.DateFormat)
	today := now.Format(model.DateFormat)
	old := now.AddDate(0, 0, -2).Format(model.DateFormat)
	tomorrow := now.AddDate(0, 0, 1).Format(model.DateFormat)
	if err := env.store.SetPetMode(ctx, model.PetModeSeparate); err != nil {
		t.Fatal(err)
	}
	if _, err := env.store.SetPetSettings(ctx, true, nil); err != nil {
		t.Fatal(err)
	}
	if err := env.store.SetSetting(ctx, "family_streak_activation_day", old); err != nil {
		t.Fatal(err)
	}
	if err := env.store.CreateStreakReward(ctx, &model.StreakReward{StreakDays: 2, BonusPoints: 7, Label: "Two days"}); err != nil {
		t.Fatal(err)
	}
	schedule := func(title, category, date string, points int, approval bool) int64 {
		t.Helper()
		chore := &model.Chore{Title: title, Category: category, PointsValue: points, RequiresApproval: approval, CreatedBy: 1}
		if err := env.store.CreateChore(ctx, chore); err != nil {
			t.Fatal(err)
		}
		slot := &model.ChoreSchedule{ChoreID: chore.ID, AssignedTo: int64(kid), SpecificDate: &date,
			AssignmentType: model.AssignmentIndividual, PointsMultiplier: 1, ExpiryPenalty: model.ExpiryBlock}
		if err := env.store.CreateSchedule(ctx, slot); err != nil {
			t.Fatal(err)
		}
		return slot.ID
	}
	complete := func(id int64, date string, headers map[string]string, status int) model.ChoreCompletion {
		t.Helper()
		resp := env.expectStatus(t, "POST", fmt.Sprintf("/api/schedules/%d/complete", id), map[string]string{"completion_date": date}, headers, status)
		var completion model.ChoreCompletion
		if status == http.StatusCreated {
			decodeBody(t, resp, &completion)
		} else {
			resp.Body.Close()
		}
		return completion
	}
	required := schedule("Required", "required", yesterday, 4, true)
	core := schedule("Routine", "core", yesterday, 2, false)
	bonus := schedule("Bonus", "bonus", yesterday, 3, false)
	next := schedule("Today", "required", today, 0, false)
	correction := schedule("Older optional", "optional", old, 0, false)
	later := schedule("Future", "optional", tomorrow, 10, false)
	child := childHeaders(kid)
	complete(later, tomorrow, child, http.StatusUnprocessableEntity)
	complete(later, today, adminHeaders(), http.StatusUnprocessableEntity)
	complete(required, today, child, http.StatusUnprocessableEntity)
	complete(correction, old, child, http.StatusUnprocessableEntity)
	complete(correction, old, adminHeaders(), http.StatusCreated)
	complete(next, today, child, http.StatusCreated)
	if err := env.store.AdminAdjustPoints(ctx, int64(kid), 10, "fixture"); err != nil {
		t.Fatal(err)
	}
	if err := env.store.DebitMissedChore(ctx, int64(kid), required, 2, yesterday); err != nil {
		t.Fatal(err)
	}
	if _, _, err := env.store.DebitDecayWithClawback(ctx, int64(kid), 1, yesterday, "fixture"); err != nil {
		t.Fatal(err)
	}
	complete(core, yesterday, child, http.StatusCreated)
	complete(bonus, yesterday, child, http.StatusCreated)
	pending := complete(required, yesterday, child, http.StatusCreated)
	if !pending.Backdated || pending.Status != model.StatusPending || pending.CompletionDate != yesterday {
		t.Fatalf("unexpected completion: %+v", pending)
	}
	assertBalances := func(wantNormal, wantPet int) {
		t.Helper()
		if got, err := env.store.GetPointBalance(ctx, int64(kid)); err != nil || got != wantNormal {
			t.Fatalf("normal balance = %d, want %d (%v)", got, wantNormal, err)
		}
		var account model.PetPointsAccount
		decodeBody(t, env.expectStatus(t, "GET", "/api/me/pet-points", nil, child, http.StatusOK), &account)
		if account.Balance != wantPet {
			t.Fatalf("pet balance = %d, want %d", account.Balance, wantPet)
		}
	}
	assertBalances(7, 0)
	env.expectStatus(t, "POST", fmt.Sprintf("/api/completions/%d/approve", pending.ID), nil, adminHeaders(), http.StatusNoContent).Body.Close()
	complete(required, yesterday, child, http.StatusConflict)
	assertBalances(26, 9)
	env.expectStatus(t, "DELETE", fmt.Sprintf("/api/schedules/%d/complete?date=%s", required, yesterday), nil, child, http.StatusNoContent).Body.Close()
	assertBalances(19, 5)
	complete(required, yesterday, child, http.StatusCreated)
	assertBalances(26, 9)

	env.expectStatus(t, "PUT", "/api/admin/family/preferences", map[string]any{
		"idle_seconds": 300, "color_mode": "auto", "backdate_days": 0,
	}, adminHeaders(), http.StatusOK).Body.Close()
	complete(schedule("Disabled", "optional", yesterday, 1, false), yesterday, child, http.StatusUnprocessableEntity)
	env.expectStatus(t, "PUT", "/api/admin/family/preferences", map[string]any{
		"idle_seconds": 300, "color_mode": "auto", "backdate_days": 2,
	}, adminHeaders(), http.StatusOK).Body.Close()
	complete(schedule("Two days", "optional", old, 0, false), old, child, http.StatusCreated)
}

func TestBackdatedFlexibleJointTask(t *testing.T) {
	t.Chdir(t.TempDir())
	env := setupTest(t)
	env.createAdmin(t)
	first, second := env.createChild(t, "First child"), env.createChild(t, "Second child")
	now := time.Now()
	yesterday := now.AddDate(0, 0, -1)
	date := yesterday.Format(model.DateFormat)
	monday := yesterday.AddDate(0, 0, -((int(yesterday.Weekday()) + 6) % 7))
	chore := &model.Chore{Title: "Recycling", Category: model.CategoryOptional, RequiresApproval: true, CreatedBy: 1}
	if err := env.store.CreateChore(t.Context(), chore); err != nil {
		t.Fatal(err)
	}
	plan := model.FamilyTaskPlan{ChoreID: chore.ID, Mode: model.TaskJoint, Weeks: 1,
		Anchor: monday.Format(model.DateFormat), ActiveFrom: date, LastDay: 6, Target: 1,
		Members: []model.FamilyTaskMember{{UserID: int64(first), Points: 2}, {UserID: int64(second), Points: 3}}}
	if err := env.store.CreateFamilyTaskPlan(t.Context(), &plan); err != nil {
		t.Fatal(err)
	}
	window, ok := plan.Window(date)
	if !ok {
		t.Fatal("yesterday is outside the task window")
	}
	act := func(member int, headers map[string]string, input model.FamilyTaskAction, status int) {
		t.Helper()
		input.Date, input.WindowStart = date, window.Start
		path := fmt.Sprintf("/api/family/tasks/%d/action", plan.Members[member].ScheduleID)
		env.expectStatus(t, "POST", path, input, headers, status).Body.Close()
	}
	submit := model.FamilyTaskAction{Action: "submit", Slot: 1}
	act(0, childHeaders(first), submit, http.StatusNoContent)
	act(1, childHeaders(second), submit, http.StatusConflict)
	var reviews []model.FamilyTaskReview
	decodeBody(t, env.expectStatus(t, "GET", "/api/family/task-reviews", nil, adminHeaders(), http.StatusOK), &reviews)
	if len(reviews) != 1 {
		t.Fatalf("missing joint attempt: %+v", reviews)
	}
	id := reviews[0].ID
	act(1, childHeaders(second), model.FamilyTaskAction{Action: "confirm", AttemptID: id}, http.StatusNoContent)
	for _, kid := range []int{first, second} {
		if got, err := env.store.GetPointBalance(t.Context(), int64(kid)); err != nil || got != 0 {
			t.Fatalf("child %d was credited before approval: %d (%v)", kid, got, err)
		}
	}
	approve := model.FamilyTaskAction{Action: "approve", AttemptID: id}
	act(0, adminHeaders(), approve, http.StatusNoContent)
	act(0, adminHeaders(), approve, http.StatusConflict)
	for i, kid := range []int{first, second} {
		if got, err := env.store.GetPointBalance(t.Context(), int64(kid)); err != nil || got != i+2 {
			t.Fatalf("child %d received %d points (%v)", kid, got, err)
		}
		rows, err := env.store.GetScheduledChoresForUser(t.Context(), int64(kid), []string{date}, now)
		if err != nil || len(rows) != 1 || !rows[0].Backdated || !rows[0].Completed {
			t.Fatalf("incorrect historical task: %+v (%v)", rows, err)
		}
	}
}
