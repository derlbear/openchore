package store_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/golang-migrate/migrate/v4"
	msqlite "github.com/golang-migrate/migrate/v4/database/sqlite"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/liftedkilt/openchore/internal/model"
	"github.com/liftedkilt/openchore/internal/store"
	"github.com/liftedkilt/openchore/migrations"
)

func TestFamilyMigrationPreservesSchema32(t *testing.T) {
	m, db := migrator(t)
	if err := m.Migrate(32); err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `INSERT INTO users (id,name,role) VALUES (9,'Household','admin');
		INSERT INTO chores (id,title,created_by) VALUES (9,'Dishes',9);
		INSERT INTO chore_schedules (id,chore_id,assigned_to,day_of_week) VALUES (9,9,9,1);
		INSERT INTO chore_completions (id,chore_schedule_id,completed_by,completion_date) VALUES (9,9,9,'2025-01-06');
		INSERT INTO point_transactions (id,user_id,amount,reason) VALUES (9,9,28,'admin_adjust');
		INSERT INTO rewards (id,name,cost,created_by) VALUES (9,'Read',5,9);
		INSERT INTO reward_redemptions (id,reward_id,user_id,points_spent) VALUES (9,9,9,5);
		INSERT INTO user_streaks (user_id,current_streak,longest_streak) VALUES (9,7,9);
		INSERT INTO streak_rewards (streak_days,bonus_points) VALUES (7,20);`)
	for i := 0; i < 2; i++ {
		if err := migrations.UpFamily(db); err != nil {
			t.Fatal(err)
		}
	}
	if v, dirty, err := m.Version(); err != nil || dirty || v != 32 {
		t.Fatalf("upstream migration state changed: %d %v %v", v, dirty, err)
	}
	var name, title, completionDay, reward string
	var points, spent int
	var backdated bool
	if err := db.QueryRow(`SELECT u.name, c.title, cc.completion_date, p.amount, r.name, rr.points_spent, cc.family_backdated
		FROM users u JOIN chores c ON c.created_by=u.id JOIN chore_schedules cs ON cs.chore_id=c.id AND cs.assigned_to=u.id
		JOIN chore_completions cc ON cc.chore_schedule_id=cs.id AND cc.completed_by=u.id
		JOIN point_transactions p ON p.user_id=u.id JOIN rewards r ON r.created_by=u.id
		JOIN reward_redemptions rr ON rr.reward_id=r.id AND rr.user_id=u.id WHERE u.id=9`).
		Scan(&name, &title, &completionDay, &points, &reward, &spent, &backdated); err != nil ||
		name != "Household" || title != "Dishes" || !strings.HasPrefix(completionDay, "2025-01-06") || points != 28 || reward != "Read" || spent != 5 || backdated {
		t.Fatalf("existing data changed: %q %q %q %d %q %d (%v)", name, title, completionDay, points, reward, spent, err)
	}
	var invalid bool
	if err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM pragma_foreign_key_check)`).Scan(&invalid); err != nil || invalid {
		t.Fatalf("foreign key violations: %v %v", invalid, err)
	}
	var bookings, longest int
	if err := db.QueryRow(`SELECT (SELECT count(*) FROM point_transactions), longest_streak FROM user_streaks WHERE user_id = 9`).
		Scan(&bookings, &longest); err != nil || bookings != 1 || longest != 9 {
		t.Fatalf("migration paid or changed an existing streak: %d bookings, longest %d (%v)", bookings, longest, err)
	}
}

func TestFamilyMigrationSurvivesFutureUpstreamVersion(t *testing.T) {
	m, db := migrator(t)
	if err := m.Migrate(32); err != nil {
		t.Fatal(err)
	}
	if err := migrations.UpFamily(db); err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `INSERT INTO users (id,name,role) VALUES (9,'Household','admin');
		INSERT INTO rewards (id,name,cost,created_by) VALUES (9,'Read',5,9);
		INSERT INTO family_reward_limits VALUES (9,0,1,0);
		UPDATE app_settings SET value='2025-01-02' WHERE key='family_streak_activation_day'`)
	source, err := iofs.New(fstest.MapFS{
		"032_existing.up.sql": {Data: []byte("SELECT 1;")},
		"033_future.up.sql":   {Data: []byte("ALTER TABLE rewards ADD COLUMN upstream_test_label TEXT NOT NULL DEFAULT 'retained';")},
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	driver, err := msqlite.WithInstance(db, &msqlite.Config{})
	if err != nil {
		t.Fatal(err)
	}
	upstream, err := migrate.NewWithInstance("iofs", source, "sqlite", driver)
	if err != nil {
		t.Fatal(err)
	}
	if err := upstream.Up(); err != nil {
		t.Fatal(err)
	}
	if err := migrations.UpFamily(db); err != nil {
		t.Fatal(err)
	}
	var upstreamVersion, familyVersion, maxPerDay int
	var label, activation string
	if err := db.QueryRow(`SELECT (SELECT version FROM schema_migrations), (SELECT version FROM family_schema_migrations),
		f.max_per_day, r.upstream_test_label, (SELECT value FROM app_settings WHERE key='family_streak_activation_day')
		FROM family_reward_limits f JOIN rewards r ON r.id=f.reward_id WHERE r.id=9`).
		Scan(&upstreamVersion, &familyVersion, &maxPerDay, &label, &activation); err != nil ||
		upstreamVersion != 33 || familyVersion != 6 || maxPerDay != 1 || label != "retained" || activation != "2025-01-02" {
		t.Fatalf("migration state after upstream update: upstream=%d family=%d limit=%d label=%q activation=%q (%v)",
			upstreamVersion, familyVersion, maxPerDay, label, activation, err)
	}
}

func TestFamilyStreakAfterBreakAndReversal(t *testing.T) {
	s, db := setupStoreWithDB(t)
	ctx := context.Background()
	u := createTestUser(t, s, "Child", "child")
	c := createTestChore(t, s, "Dishes", 0, u.ID)
	if err := s.CreateStreakReward(ctx, &model.StreakReward{StreakDays: 2, BonusPoints: 7}); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateStreakReward(ctx, &model.StreakReward{StreakDays: 1, BonusPoints: 4}); err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `UPDATE app_settings SET value='2025-01-02' WHERE key='family_streak_activation_day'`)
	start := time.Date(2025, time.January, 1, 0, 0, 0, 0, time.UTC)
	var lastID int64
	for _, day := range []int{0, 1, 2, 3, 4} {
		date := start.AddDate(0, 0, day).Format(model.DateFormat)
		schedule := &model.ChoreSchedule{ChoreID: c.ID, AssignedTo: u.ID, AssignmentType: "individual", SpecificDate: &date, PointsMultiplier: 1}
		if err := s.CreateSchedule(ctx, schedule); err != nil {
			t.Fatal(err)
		}
		status := model.StatusApproved
		if day == 2 {
			status = model.StatusRejected
		}
		completion := &model.ChoreCompletion{ChoreScheduleID: schedule.ID, CompletedBy: u.ID, Status: status, CompletionDate: date}
		if err := s.CompleteChoreAndCreditPoints(ctx, completion, 0, 0); err != nil {
			t.Fatal(err)
		}
		if (completion.StreakMilestone != nil) != (day == 1 || day == 3 || day == 4) {
			t.Fatalf("day %d: unexpected award %v", day, completion.StreakMilestone)
		}
		lastID = completion.ID
	}
	var newest int64
	if err := db.QueryRow(`SELECT MAX(id) FROM point_transactions WHERE reason='streak_bonus'`).Scan(&newest); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReversePointTransaction(ctx, newest); err != nil {
		t.Fatal(err)
	}
	// Simulate replay after restart and rollback of the original approval.
	mustExec(t, db, `UPDATE chore_completions SET status = 'pending' WHERE id = ?`, lastID)
	if bonus, err := store.New(db).ApproveCompletionAndCreditPoints(ctx, lastID, nil, 0); err != nil || bonus != nil {
		t.Fatalf("a reversed bonus was paid again: %v (%v)", bonus, err)
	}
	if balance, err := s.GetPointBalance(ctx, u.ID); err != nil || balance != 11 {
		t.Fatalf("expected the remaining bonuses without back pay, got %d (%v)", balance, err)
	}
}

func TestFamilyStreakTransactionsRollbackOnLedgerFailure(t *testing.T) {
	for _, kind := range []string{"complete", "approve", "excuse"} {
		t.Run(kind, func(t *testing.T) {
			s, db := setupStoreWithDB(t)
			ctx := t.Context()
			user := createTestUser(t, s, "Player", "child")
			admin := createTestUser(t, s, "Parent", "admin")
			chore := createTestChore(t, s, "Dishes", 3, admin.ID)
			date := time.Now().Format(model.DateFormat)
			schedule := &model.ChoreSchedule{ChoreID: chore.ID, AssignedTo: user.ID, AssignmentType: "individual", SpecificDate: &date, PointsMultiplier: 1}
			if err := s.CreateSchedule(ctx, schedule); err != nil {
				t.Fatal(err)
			}
			if err := s.CreateStreakReward(ctx, &model.StreakReward{StreakDays: 1, BonusPoints: 7}); err != nil {
				t.Fatal(err)
			}
			completion := model.ChoreCompletion{ChoreScheduleID: schedule.ID, CompletedBy: user.ID, CompletionDate: date, Status: model.StatusApproved}
			if kind == "approve" {
				completion.Status = model.StatusPending
				if err := s.CompleteChoreAndCreditPoints(ctx, &completion, 0, 0); err != nil {
					t.Fatal(err)
				}
			}
			write := func() error {
				switch kind {
				case "approve":
					_, err := s.ApproveCompletionAndCreditPoints(ctx, completion.ID, &admin.ID, 3)
					return err
				case "excuse":
					_, err := s.ExcuseChoreAndRefundPenalty(ctx, schedule.ID, date, admin.ID, "test")
					return err
				default:
					return s.CompleteChoreAndCreditPoints(ctx, &completion, 3, 0)
				}
			}
			mustExec(t, db, `CREATE TRIGGER reject_test_streak BEFORE INSERT ON point_transactions
				WHEN NEW.reason = 'streak_bonus' BEGIN SELECT RAISE(ABORT, 'test streak write failure'); END`)
			if err := write(); err == nil || !strings.Contains(err.Error(), "test streak write failure") {
				t.Fatalf("expected injected failure, got %v", err)
			}
			stored, err := s.GetCompletionForScheduleDate(ctx, schedule.ID, date)
			if err != nil || (kind == "approve" && (stored == nil || stored.Status != model.StatusPending)) || (kind != "approve" && stored != nil) {
				t.Fatalf("failed bonus left a committed completion: %+v (%v)", stored, err)
			}
			if balance, err := s.GetPointBalance(ctx, user.ID); err != nil || balance != 0 {
				t.Fatalf("failed bonus left ledger changes: %d (%v)", balance, err)
			}
			mustExec(t, db, `DROP TRIGGER reject_test_streak`)
			if err := write(); err != nil {
				t.Fatal(err)
			}
			want := 10
			if kind == "excuse" {
				want = 7
			}
			if balance, err := s.GetPointBalance(ctx, user.ID); err != nil || balance != want {
				t.Fatalf("retry should pay exactly once: got %d, want %d (%v)", balance, want, err)
			}
		})
	}
}

func TestFamilyRewardWeekUsesLocalMonday(t *testing.T) {
	s, db := setupStoreWithDB(t)
	ctx := context.Background()
	u := createTestUser(t, s, "Child", "child")
	r := &model.Reward{Name: "Movie", Cost: 5, Active: true, CreatedBy: u.ID}
	if err := s.CreateReward(ctx, r); err != nil {
		t.Fatal(err)
	}
	zone, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	// This is Monday in the household even though its timestamp is Sunday UTC.
	mustExec(t, db, `INSERT INTO reward_redemptions (reward_id,user_id,points_spent,created_at)
		VALUES (?, ?, 5, '2026-03-29 22:30:00')`, r.ID, u.ID)
	friday := time.Date(2026, 4, 3, 10, 0, 0, 0, zone)
	limits := &model.RewardLimits{WeekdayMask: 1 << time.Friday, MaxPerWeek: 1}
	next, err := s.RewardAvailableAt(ctx, r.ID, u.ID, limits, friday)
	want := time.Date(2026, 4, 10, 0, 0, 0, 0, zone)
	if err != nil || next == nil || !next.Equal(want) {
		t.Fatalf("next Friday = %v, want %v (%v)", next, want, err)
	}
}

func TestFamilyRewardLimitBlocksTheWholePool(t *testing.T) {
	s, db := setupStoreWithDB(t)
	ctx := context.Background()
	a := createTestUser(t, s, "Alex", "child")
	b := createTestUser(t, s, "Blake", "child")
	r := &model.Reward{Name: "Movie", Cost: 10, Active: true, CreatedBy: a.ID, Shareable: true, Limits: &model.RewardLimits{MaxPerDay: 1}}
	if err := s.CreateReward(ctx, r); err != nil {
		t.Fatal(err)
	}
	for _, u := range []*model.User{a, b} {
		if err := s.AdminAdjustPoints(ctx, u.ID, 10, "test"); err != nil {
			t.Fatal(err)
		}
		commitment, err := s.CreateCommitment(ctx, u.ID, r.ID, 0)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.ContributeToCommitment(ctx, u.ID, commitment.ID, 5); err != nil {
			t.Fatal(err)
		}
	}
	mustExec(t, db, `INSERT INTO reward_redemptions (reward_id,user_id,points_spent) VALUES (?, ?, 5)`, r.ID, b.ID)
	var unavailable *store.RewardUnavailableError
	if _, err := s.RedeemReward(ctx, a.ID, r.ID); !errors.As(err, &unavailable) {
		t.Fatalf("expected the second contributor's cap to block the redemption: %v", err)
	}
	commitments, err := s.ListActiveCommitmentsForUser(ctx, a.ID)
	if err != nil || len(commitments) != 1 || commitments[0].Pool == nil || commitments[0].Pool.AmountSaved != 10 {
		t.Fatalf("blocked redemption changed the pool: %+v (%v)", commitments, err)
	}
}
