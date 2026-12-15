package api_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
	"github.com/liftedkilt/openchore/internal/store"
)

func TestFamilyPetPoints(t *testing.T) {
	t.Chdir(t.TempDir())
	env := setupTest(t)
	env.createAdmin(t)
	kid := env.createChild(t, "Child")
	other := env.createChild(t, "Sibling")
	headers := childHeaders(kid)
	ctx := context.Background()
	date := time.Now().Format(model.DateFormat)
	wallet := "/api/me/pet-points"
	setMode := func(mode string) {
		t.Helper()
		env.expectStatus(t, "PUT", "/api/admin/settings/family_pet_mode", map[string]string{"value": mode}, adminHeaders(), http.StatusOK).Body.Close()
	}
	enableFarm := func(enabled bool) {
		t.Helper()
		env.expectStatus(t, "PUT", "/api/admin/pets", map[string]bool{"enabled": enabled}, adminHeaders(), http.StatusOK).Body.Close()
	}
	checkBalance := func(want int) *model.PetPointsAccount {
		t.Helper()
		var got *model.PetPointsAccount
		decodeBody(t, env.expectStatus(t, "GET", wallet, nil, headers, http.StatusOK), &got)
		if got == nil || got.Balance != want {
			t.Fatalf("pet account = %+v, want balance %d", got, want)
		}
		return got
	}
	complete := func(schedule, status int) model.ChoreCompletion {
		t.Helper()
		var got model.ChoreCompletion
		resp := env.expectStatus(t, "POST", fmt.Sprintf("/api/schedules/%d/complete", schedule), map[string]string{"completion_date": date}, headers, status)
		if status == http.StatusCreated {
			decodeBody(t, resp, &got)
		} else {
			resp.Body.Close()
		}
		return got
	}
	chore := func(title, category string, points int, approval bool) int {
		t.Helper()
		return env.createScheduledChore(t, title, kid, map[string]any{"category": category, "points_value": points, "requires_approval": approval})
	}
	uncheck := func(schedule int) {
		t.Helper()
		env.expectStatus(t, "DELETE", fmt.Sprintf("/api/schedules/%d/complete?date=%s", schedule, date), nil, adminHeaders(), http.StatusNoContent).Body.Close()
	}

	enableFarm(true)
	legacy := chore("Before separate mode", "required", 9, false)
	complete(legacy, http.StatusCreated)
	if err := env.store.AdminAdjustPoints(ctx, int64(kid), 20, "test"); err != nil {
		t.Fatal(err)
	}
	var oldTreat model.Reward
	decodeBody(t, env.expectStatus(t, "POST", "/api/rewards", map[string]any{
		"name": "Old pet goal", "cost": 100, "pet_action": "treat",
	}, adminHeaders(), http.StatusCreated), &oldTreat)
	savings, err := env.store.CreateCommitment(ctx, int64(kid), oldTreat.ID, 100)
	if err != nil {
		t.Fatal(err)
	}
	env.expectStatus(t, "PUT", "/api/admin/settings/family_pet_mode", map[string]string{"value": "separate"}, headers, http.StatusForbidden).Body.Close()
	env.expectStatus(t, "PUT", "/api/admin/settings/family_pet_mode", map[string]string{"value": "invalid"}, adminHeaders(), http.StatusBadRequest).Body.Close()
	setMode("separate")
	checkBalance(0)
	if err := env.store.ContributeToCommitment(ctx, int64(kid), savings.ID, 1); err == nil {
		t.Fatal("ordinary points could still be saved toward the pet reward")
	}
	env.expectStatus(t, "GET", wallet, nil, adminHeaders(), http.StatusForbidden).Body.Close()
	env.expectStatus(t, "POST", "/api/me/pet", map[string]string{"name": "Cat", "species": "cat"}, headers, http.StatusCreated).Body.Close()
	var rewards []model.Reward
	decodeBody(t, env.expectStatus(t, "GET", "/api/rewards", nil, headers, http.StatusOK), &rewards)
	var wash model.Reward
	for _, reward := range rewards {
		if reward.PetAction == model.PetActionWash {
			wash = reward
		}
	}
	if wash.ID == 0 || !wash.UsesPetPoints || wash.EffectiveCost != 5 {
		t.Fatalf("expected a priced wash reward in pet points: %+v", wash)
	}
	redeem := fmt.Sprintf("/api/rewards/%d/redeem", wash.ID)
	env.expectStatus(t, "POST", redeem, nil, headers, http.StatusUnprocessableEntity).Body.Close()

	required := chore("Required", "required", 2, true)
	core := chore("Routine", "core", 1, false)
	bonus := chore("Bonus", "bonus", 3, false)
	pending := complete(required, http.StatusCreated)
	complete(bonus, http.StatusCreated)
	complete(core, http.StatusCreated)
	checkBalance(0)
	if err := env.store.CreateStreakReward(ctx, &model.StreakReward{StreakDays: 1, BonusPoints: 7, Label: "First day"}); err != nil {
		t.Fatal(err)
	}
	env.expectStatus(t, "POST", fmt.Sprintf("/api/completions/%d/approve", pending.ID), nil, adminHeaders(), http.StatusNoContent).Body.Close()
	checkBalance(6)

	var sibling model.PetPointsAccount
	decodeBody(t, env.expectStatus(t, "GET", wallet, nil, childHeaders(other), http.StatusOK), &sibling)
	if sibling.Balance != 0 || len(sibling.History) != 0 {
		t.Fatalf("unexpected sibling wallet: %+v", sibling)
	}
	ordinary, err := env.store.GetPointBalance(ctx, int64(kid))
	if err != nil || ordinary != 42 {
		t.Fatalf("ordinary balance = %d (%v), want 42", ordinary, err)
	}

	// Simultaneous redemptions cannot both spend the same 5 of 6 points.
	type result struct {
		redemption *model.RewardRedemption
		err        error
	}
	results := make(chan result, 2)
	var ready sync.WaitGroup
	ready.Add(2)
	for range 2 {
		go func() {
			ready.Done()
			ready.Wait()
			r, err := env.store.RedeemRewardChecked(ctx, int64(kid), wash.ID, "", model.PetModeSeparate)
			results <- result{r, err}
		}()
	}
	var paid *model.RewardRedemption
	for range 2 {
		r := <-results
		if r.err == nil {
			if paid != nil || r.redemption.PointsSpent != 0 || r.redemption.PetPointsSpent != 5 {
				t.Fatalf("unexpected successful payments: %+v and %+v", paid, r.redemption)
			}
			paid = r.redemption
		} else if !errors.Is(r.err, store.ErrInsufficientPetPoints) {
			t.Fatal(r.err)
		}
	}
	if paid == nil {
		t.Fatal("neither redemption succeeded")
	}
	checkBalance(1)
	if balance, err := env.store.GetPointBalance(ctx, int64(kid)); err != nil || balance != ordinary {
		t.Fatalf("pet redemption changed ordinary balance: %d (%v)", balance, err)
	}
	uncheck(bonus)
	uncheck(bonus)
	account := checkBalance(-2)
	if account.History[0].Reason != "chore_undo" || account.History[1].Reason != "redeem" {
		t.Fatalf("missing explanation for debt: %+v", account.History)
	}
	complete(bonus, http.StatusCreated)
	checkBalance(1)
	env.expectStatus(t, "DELETE", fmt.Sprintf("/api/redemptions/%d", paid.ID), nil, adminHeaders(), http.StatusNoContent).Body.Close()
	checkBalance(6)

	enableFarm(false)
	var hidden *model.PetPointsAccount
	decodeBody(t, env.expectStatus(t, "GET", wallet, nil, headers, http.StatusOK), &hidden)
	if hidden != nil {
		t.Fatalf("disabled farm exposed wallet: %+v", hidden)
	}
	complete(chore("While disabled", "required", 11, false), http.StatusCreated)
	enableFarm(true)
	checkBalance(6)
	setMode("classic")
	env.expectStatus(t, "POST", redeem, map[string]string{"expected_pet_mode": "separate"}, headers, http.StatusConflict).Body.Close()
	setMode("progress")
	setMode("separate")
	checkBalance(6)

	// A wallet write failure rolls back the ordinary credit and the completion.
	if _, err := env.db.Exec(`CREATE TRIGGER fail_pet_credit BEFORE INSERT ON family_pet_point_entries
		WHEN NEW.reason = 'chore_credit' BEGIN SELECT RAISE(ABORT, 'pet ledger failure'); END`); err != nil {
		t.Fatal(err)
	}
	withFailure := chore("Atomic", "required", 4, false)
	before, err := env.store.GetPointBalance(ctx, int64(kid))
	if err != nil {
		t.Fatal(err)
	}
	complete(withFailure, http.StatusInternalServerError)
	checkBalance(6)
	if balance, err := env.store.GetPointBalance(ctx, int64(kid)); err != nil || balance != before {
		t.Fatalf("failed pet credit changed ordinary balance: %d (%v), want %d", balance, err, before)
	}
	if _, err := env.db.Exec(`DROP TRIGGER fail_pet_credit`); err != nil {
		t.Fatal(err)
	}
	complete(withFailure, http.StatusCreated)
	checkBalance(10)
	var washed model.RewardRedemption
	decodeBody(t, env.expectStatus(t, "POST", redeem, map[string]string{"expected_pet_mode": "separate"}, headers, http.StatusCreated), &washed)
	if washed.PointsSpent != 0 || washed.PetPointsSpent != 5 {
		t.Fatalf("wash used the wrong account: %+v", washed)
	}
	checkBalance(5)
}
