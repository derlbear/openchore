package store_test

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
	"github.com/liftedkilt/openchore/internal/store"
)

func TestFamilyTaskFlexibleQuotaAndRollback(t *testing.T) {
	s, db := setupStoreWithDB(t)
	ctx := t.Context()
	parent := createTestUser(t, s, "Parent", model.RoleAdmin)
	kid := createTestUser(t, s, "Learner", model.RoleChild)
	chore := createTestChore(t, s, "Plants", 3, parent.ID)
	d := time.Date(2026, 3, 27, 17, 0, 0, 0, time.Local)
	plan := model.FamilyTaskPlan{ChoreID: chore.ID, Mode: model.TaskIndividual, Anchor: "2026-03-23", ActiveFrom: "2026-03-23",
		Weeks: 1, FirstDay: 4, LastDay: 6, Target: 2, Members: []model.FamilyTaskMember{{UserID: kid.ID, Points: 3}}}
	if err := s.CreateFamilyTaskPlan(ctx, &plan); err != nil {
		t.Fatal(err)
	}
	schedule := plan.Members[0].ScheduleID
	submit := func(now time.Time, start string, slot int) error {
		return s.ActOnFamilyTask(ctx, schedule, kid.ID, false, model.FamilyTaskAction{Action: "submit", Date: now.Format(model.DateFormat), WindowStart: start, Slot: slot}, now)
	}
	var group sync.WaitGroup
	errs := make(chan error, 2)
	for range 2 {
		group.Go(func() { errs <- submit(d, "2026-03-27", 1) })
	}
	group.Wait()
	close(errs)
	succeeded := 0
	for err := range errs {
		if err == nil {
			succeeded++
		} else if !errors.Is(err, store.ErrFamilyTaskConflict) {
			t.Fatal(err)
		}
	}
	if succeeded != 1 {
		t.Fatalf("simultaneous submits accepted %d times", succeeded)
	}
	rows, err := s.GetScheduledChoresForUser(ctx, kid.ID, []string{"2026-03-26", "2026-03-27", "2026-03-28", "2026-03-29", "2026-03-30"}, d)
	if err != nil || len(rows) != 3 || rows[0].FamilyTask.Done != 1 || rows[0].Completed {
		t.Fatalf("progress: %+v %v", rows, err)
	}
	if !errors.Is(submit(d, "2026-03-27", 1), store.ErrFamilyTaskConflict) {
		t.Fatal("stale slot accepted")
	}
	if err := submit(d.AddDate(0, 0, 1), "2026-03-27", 2); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(submit(d.AddDate(0, 0, 2), "2026-03-27", 3), store.ErrFamilyTaskConflict) {
		t.Fatal("accepted over quota")
	}
	rows, err = s.GetScheduledChoresForUser(ctx, kid.ID, []string{"2026-03-29"}, d.AddDate(0, 0, 2))
	if err != nil || len(rows) != 1 || !rows[0].Completed {
		t.Fatalf("deadline: %+v %v", rows, err)
	}
	if err := s.ActOnFamilyTask(ctx, schedule, parent.ID, true, model.FamilyTaskAction{
		Action: "undo", Date: "2026-03-29", WindowStart: "2026-03-27", AttemptID: rows[0].FamilyTask.LastAttemptID,
	}, d.AddDate(0, 0, 2)); err != nil {
		t.Fatal(err)
	}
	if balance, err := s.GetPointBalance(ctx, kid.ID); err != nil || balance != 3 {
		t.Fatalf("after undo = %d (%v)", balance, err)
	}
	if err := submit(d.AddDate(0, 0, 7), "2026-04-03", 1); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM family_task_attempts WHERE status='approved'").Scan(&count); err != nil || count != 2 {
		t.Fatalf("approved attempts = %d %v", count, err)
	}
}

func TestFamilyTaskDeadlineControlsStreakAndMissedPenalty(t *testing.T) {
	s, db := setupStoreWithDB(t)
	ctx := t.Context()
	parent := createTestUser(t, s, "Parent", model.RoleAdmin)
	done := createTestUser(t, s, "Done", model.RoleChild)
	missed := createTestUser(t, s, "Missed", model.RoleChild)
	chore := createTestChore(t, s, "Weekly duty", 2, parent.ID)
	if _, err := db.Exec("UPDATE chores SET missed_penalty_value=3 WHERE id=?", chore.ID); err != nil {
		t.Fatal(err)
	}
	end := time.Now().AddDate(0, 0, -1)
	start := end.AddDate(0, 0, -2)
	anchor := start.AddDate(0, 0, -((int(start.Weekday()) + 6) % 7))
	offset := (int(start.Weekday()) + 6) % 7
	p := model.FamilyTaskPlan{ChoreID: chore.ID, Mode: model.TaskIndividual, Anchor: anchor.Format(model.DateFormat), ActiveFrom: start.Format(model.DateFormat),
		Weeks: 2, FirstDay: offset, LastDay: offset + 2, Target: 1, Members: []model.FamilyTaskMember{{UserID: done.ID, Points: 2}, {UserID: missed.ID, Points: 2}}}
	if err := s.CreateFamilyTaskPlan(ctx, &p); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateStreakReward(ctx, &model.StreakReward{StreakDays: 1, BonusPoints: 5, Label: "Day one"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSetting(ctx, "family_streak_activation_day", p.ActiveFrom); err != nil {
		t.Fatal(err)
	}
	if err := s.ActOnFamilyTask(ctx, p.Members[0].ScheduleID, done.ID, false, model.FamilyTaskAction{
		Action: "submit", Date: p.ActiveFrom, WindowStart: p.ActiveFrom, Slot: 1,
	}, start); err != nil {
		t.Fatal(err)
	}
	if n, err := s.GetPointBalance(ctx, done.ID); err != nil || n != 2 {
		t.Fatalf("early streak award: %d %v", n, err)
	}
	if err := s.CloseFamilyTaskDay(ctx, missed.ID, p.ActiveFrom); err != nil {
		t.Fatal(err)
	}
	if n, err := s.GetPointBalance(ctx, missed.ID); err != nil || n != 0 {
		t.Fatalf("early penalty: %d %v", n, err)
	}
	for range 2 {
		if err := s.CloseFamilyTaskDay(ctx, done.ID, end.Format(model.DateFormat)); err != nil {
			t.Fatal(err)
		}
		if err := s.CloseFamilyTaskDay(ctx, missed.ID, end.Format(model.DateFormat)); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := s.GetPointBalance(ctx, done.ID); err != nil || n != 7 {
		t.Fatalf("missing or duplicate streak award: %d %v", n, err)
	}
	if n, err := s.GetPointBalance(ctx, missed.ID); err != nil || n != -3 {
		t.Fatalf("missing or duplicate penalty: %d %v", n, err)
	}
	if err := s.ActOnFamilyTask(ctx, p.Members[1].ScheduleID, parent.ID, true, model.FamilyTaskAction{
		Action: "excuse", Date: end.Format(model.DateFormat), WindowStart: p.ActiveFrom,
	}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if n, err := s.GetPointBalance(ctx, missed.ID); err != nil || n < 0 {
		t.Fatalf("excuse left a penalty: %d %v", n, err)
	}
}
