package api_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
)

func TestFamilyTaskJointConfirmationAndIndividualGates(t *testing.T) {
	t.Chdir(t.TempDir())
	env := setupTest(t)
	env.createAdmin(t)
	alex := env.createChild(t, "Alex")
	sam := env.createChild(t, "Sam")
	other := env.createChild(t, "Other")
	required := env.createScheduledChore(t, "Daily", alex, map[string]any{"category": "required", "points_value": 0})
	var chore model.Chore
	decodeBody(t, env.expectStatus(t, "POST", "/api/chores", map[string]any{"title": "Recycling", "category": "core", "requires_approval": true},
		adminHeaders(), http.StatusCreated), &chore)
	var plan model.FamilyTaskPlan
	decodeBody(t, env.expectStatus(t, "POST", fmt.Sprintf("/api/chores/%d/family-plans", chore.ID), model.FamilyTaskPlan{
		Mode: model.TaskJoint, Weeks: 0, Target: 1, Members: []model.FamilyTaskMember{{UserID: int64(alex), Points: 2}, {UserID: int64(sam), Points: 4}},
	}, adminHeaders(), http.StatusCreated), &plan)
	ctx := t.Context()
	if err := env.store.SetPetMode(ctx, model.PetModeSeparate); err != nil {
		t.Fatal(err)
	}
	if _, err := env.store.SetPetSettings(ctx, true, nil); err != nil {
		t.Fatal(err)
	}
	today := time.Now().Format(model.DateFormat)
	w, _ := plan.Window(today)
	a, b := fmt.Sprintf("/api/family/tasks/%d/action", plan.Members[0].ScheduleID), fmt.Sprintf("/api/family/tasks/%d/action", plan.Members[1].ScheduleID)
	submit := model.FamilyTaskAction{Action: "submit", Date: today, WindowStart: w.Start, Slot: 1}
	env.expectStatus(t, "POST", a, submit, childHeaders(other), http.StatusForbidden).Body.Close()
	env.expectStatus(t, "POST", a, submit, childHeaders(alex), http.StatusNoContent).Body.Close()
	env.expectStatus(t, "POST", b, submit, childHeaders(sam), http.StatusConflict).Body.Close()
	var reviews []model.FamilyTaskReview
	decodeBody(t, env.expectStatus(t, "GET", "/api/family/task-reviews", nil, adminHeaders(), http.StatusOK), &reviews)
	if len(reviews) != 1 || reviews[0].Status != "waiting" {
		t.Fatalf("reviews: %+v", reviews)
	}
	attempt := reviews[0].ID
	confirm := model.FamilyTaskAction{Action: "confirm", Date: today, WindowStart: w.Start, AttemptID: attempt}
	env.expectStatus(t, "POST", b, confirm, childHeaders(sam), http.StatusNoContent).Body.Close()
	confirm.Action = "approve"
	env.expectStatus(t, "POST", a, confirm, childHeaders(alex), http.StatusForbidden).Body.Close()
	// Force one participant's award to fail when the parent approves. Neither
	// the confirmations nor either child's completion may leak out of the transaction.
	if _, err := env.db.Exec(`CREATE TRIGGER reject_joint_points BEFORE INSERT ON point_transactions
		WHEN NEW.amount=4 BEGIN SELECT RAISE(ABORT,'test fault'); END`); err != nil {
		t.Fatal(err)
	}
	env.expectStatus(t, "POST", a, confirm, adminHeaders(), http.StatusInternalServerError).Body.Close()
	var completions int
	if err := env.db.QueryRow("SELECT COUNT(*) FROM family_task_participation WHERE completion_id IS NOT NULL").Scan(&completions); err != nil || completions != 0 {
		t.Fatalf("partial completions: %d %v", completions, err)
	}
	if _, err := env.db.Exec("DROP TRIGGER reject_joint_points"); err != nil {
		t.Fatal(err)
	}
	env.expectStatus(t, "POST", a, confirm, adminHeaders(), http.StatusNoContent).Body.Close()
	check := func(id, want int) {
		t.Helper()
		n, err := env.store.GetPointBalance(ctx, int64(id))
		if err != nil || n != want {
			t.Fatalf("normal points %d, want %d: %v", n, want, err)
		}
		p, err := env.store.PetPoints(ctx, int64(id))
		if err != nil || p == nil || p.Balance != want {
			t.Fatalf("pet points %+v, want %d: %v", p, want, err)
		}
	}
	check(alex, 0)
	check(sam, 4)
	env.expectStatus(t, "POST", fmt.Sprintf("/api/schedules/%d/complete", required), map[string]string{"completion_date": today}, childHeaders(alex), http.StatusCreated).Body.Close()
	check(alex, 2)
	confirm.Action = "exclude"
	confirm.MemberID = int64(sam)
	env.expectStatus(t, "POST", a, confirm, adminHeaders(), http.StatusNoContent).Body.Close()
	check(alex, 2)
	check(sam, 0)
	confirm.Action = "undo"
	env.expectStatus(t, "POST", a, confirm, adminHeaders(), http.StatusNoContent).Body.Close()
	check(alex, 0)
	check(sam, 0)
}
