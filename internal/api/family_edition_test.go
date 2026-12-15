package api_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
)

func TestFamilyTabletPreferences(t *testing.T) {
	t.Chdir(t.TempDir())
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Child")
	endpoint := "/api/admin/family/preferences"
	prefs := map[string]any{"idle_seconds": 20, "color_mode": "system"}
	env.expectStatus(t, "PUT", endpoint, prefs, childHeaders(kid), http.StatusForbidden).Body.Close()
	env.expectStatus(t, "PUT", endpoint, map[string]any{"idle_seconds": 25, "color_mode": "system"}, adminHeaders(), http.StatusBadRequest).Body.Close()
	env.expectStatus(t, "PUT", endpoint, prefs, adminHeaders(), http.StatusOK).Body.Close()
	var result map[string]any
	decodeBody(t, env.expectStatus(t, "GET", "/api/family/preferences", nil, nil, http.StatusOK), &result)
	if result["idle_seconds"] != float64(20) || result["color_mode"] != "system" {
		t.Fatalf("unexpected public preferences: %v", result)
	}
}

func TestFamilyRewardLimitEnforcedAndUndoReopens(t *testing.T) {
	t.Chdir(t.TempDir())
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Child")
	if err := env.store.AdminAdjustPoints(context.Background(), int64(kid), 20, "test"); err != nil {
		t.Fatal(err)
	}
	body := map[string]any{"name": "Board game", "cost": 5, "limits": model.RewardLimits{MaxPerDay: 1}}
	var reward model.Reward
	decodeBody(t, env.expectStatus(t, "POST", "/api/rewards", body, adminHeaders(), http.StatusCreated), &reward)
	path := fmt.Sprintf("/api/rewards/%d/redeem", reward.ID)
	var first model.RewardRedemption
	decodeBody(t, env.expectStatus(t, "POST", path, nil, childHeaders(kid), http.StatusCreated), &first)
	env.expectStatus(t, "POST", path, nil, childHeaders(kid), http.StatusUnprocessableEntity).Body.Close()
	var listed []model.Reward
	decodeBody(t, env.expectStatus(t, "GET", "/api/rewards", nil, childHeaders(kid), http.StatusOK), &listed)
	if len(listed) != 1 || listed[0].NextAvailableAt == nil {
		t.Fatalf("restricted reward must remain visible with its next date: %+v", listed)
	}
	if balance, err := env.store.GetPointBalance(context.Background(), int64(kid)); err != nil || balance != 15 {
		t.Fatalf("blocked redemption changed the balance: %d, %v", balance, err)
	}
	env.expectStatus(t, "DELETE", fmt.Sprintf("/api/redemptions/%d", first.ID), nil, adminHeaders(), http.StatusNoContent).Body.Close()
	env.expectStatus(t, "POST", path, nil, childHeaders(kid), http.StatusCreated).Body.Close()
}

func TestFamilyStreakBonusOnApproval(t *testing.T) {
	t.Chdir(t.TempDir())
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Child")
	ctx := context.Background()
	if err := env.store.CreateStreakReward(ctx, &model.StreakReward{StreakDays: 1, BonusPoints: 7, Label: "First day"}); err != nil {
		t.Fatal(err)
	}
	schedule := env.createScheduledChore(t, "Dishes", kid, map[string]any{"category": "required", "requires_approval": true, "points_value": 0})
	date := time.Now().Format(model.DateFormat)
	var completion model.ChoreCompletion
	decodeBody(t, env.expectStatus(t, "POST", fmt.Sprintf("/api/schedules/%d/complete", schedule), map[string]any{"completion_date": date}, childHeaders(kid), http.StatusCreated), &completion)
	if balance, err := env.store.GetPointBalance(ctx, int64(kid)); err != nil || balance != 0 {
		t.Fatalf("pending completion awarded points: %v, %v", balance, err)
	}
	env.expectStatus(t, "POST", fmt.Sprintf("/api/completions/%d/approve", completion.ID), nil, adminHeaders(), http.StatusNoContent).Body.Close()
	if balance, err := env.store.GetPointBalance(ctx, int64(kid)); err != nil || balance != 7 {
		t.Fatalf("approval should award the milestone once: %d, %v", balance, err)
	}
	env.expectStatus(t, "POST", fmt.Sprintf("/api/completions/%d/approve", completion.ID), nil, adminHeaders(), http.StatusBadRequest).Body.Close()
	if balance, err := env.store.GetPointBalance(ctx, int64(kid)); err != nil || balance != 7 {
		t.Fatalf("repeated approval changed the balance: %v, %v", balance, err)
	}
}

func TestFamilyPetProgressDoesNotSpendOrdinaryPoints(t *testing.T) {
	t.Chdir(t.TempDir())
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Child")
	ctx := context.Background()
	if err := env.store.AdminAdjustPoints(ctx, int64(kid), 6, "test"); err != nil {
		t.Fatal(err)
	}
	env.expectStatus(t, "PUT", "/api/admin/pets", map[string]any{"enabled": true}, adminHeaders(), http.StatusOK).Body.Close()
	env.expectStatus(t, "POST", "/api/me/pet", map[string]any{"name": "Cat", "species": "cat"}, childHeaders(kid), http.StatusCreated).Body.Close()
	var rewards []model.Reward
	decodeBody(t, env.expectStatus(t, "GET", "/api/rewards", nil, childHeaders(kid), http.StatusOK), &rewards)
	var feed, accessory int64
	for _, r := range rewards {
		switch r.PetAction {
		case model.PetActionFeed:
			feed = r.ID
			if r.EffectiveCost != 5 || r.PetUnlock != nil {
				t.Fatalf("default pet cost changed: %+v", r)
			}
		case model.PetActionAccessory:
			accessory = r.ID
		}
	}
	if feed == 0 || accessory == 0 {
		t.Fatal("starter pet rewards missing")
	}
	env.expectStatus(t, "PUT", "/api/admin/settings/family_pet_achievements", map[string]any{"value": "true"}, adminHeaders(), http.StatusOK).Body.Close()
	accessoryPath := fmt.Sprintf("/api/rewards/%d/redeem", accessory)
	env.expectStatus(t, "POST", accessoryPath, nil, childHeaders(kid), http.StatusUnprocessableEntity).Body.Close()
	var redemption model.RewardRedemption
	decodeBody(t, env.expectStatus(t, "POST", fmt.Sprintf("/api/rewards/%d/redeem", feed), nil, childHeaders(kid), http.StatusCreated), &redemption)
	if redemption.PointsSpent != 0 {
		t.Fatalf("points-free feed spent %d", redemption.PointsSpent)
	}
	date := time.Now().Format(model.DateFormat)
	for i := 0; i < 5; i++ {
		schedule := env.createScheduledChore(t, fmt.Sprintf("Approved chore %d", i), kid, map[string]any{"points_value": 0})
		if err := env.store.CompleteChore(ctx, &model.ChoreCompletion{ChoreScheduleID: int64(schedule), CompletedBy: int64(kid), Status: model.StatusApproved, CompletionDate: date}); err != nil {
			t.Fatal(err)
		}
	}
	env.expectStatus(t, "POST", accessoryPath, nil, childHeaders(kid), http.StatusCreated).Body.Close()
	env.expectStatus(t, "PUT", "/api/admin/settings/family_pet_achievements", map[string]any{"value": "false"}, adminHeaders(), http.StatusOK).Body.Close()
	env.expectStatus(t, "POST", fmt.Sprintf("/api/rewards/%d/redeem", feed), map[string]any{"expect_points_free": true}, childHeaders(kid), http.StatusConflict).Body.Close()
	if balance, err := env.store.GetPointBalance(ctx, int64(kid)); err != nil || balance != 6 {
		t.Fatalf("pet progress changed ordinary points: %d (%v)", balance, err)
	}
}
