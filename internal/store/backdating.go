package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
)

const TabletPreferencesKey = "family_tablet_preferences"
const DefaultBackdateDays = 1
const lateDecayRefundNote = "Late completion resolved the day"

func ValidBackdateDays(days int) bool {
	switch days {
	case 0, 1, 2, 3, 7:
		return true
	default:
		return false
	}
}

// canCompleteOn compares calendar dates in the configured server timezone.
func canCompleteOn(ctx context.Context, db FamilyTaskDB, date string, now time.Time, admin bool) (bool, error) {
	day, err := time.Parse(model.DateFormat, date)
	if err != nil || day.Format(model.DateFormat) != date {
		return false, nil
	}
	today := now.Format(model.DateFormat)
	if date >= today {
		return date == today, nil
	}
	if admin {
		return true, nil
	}
	var raw string
	err = db.QueryRowContext(ctx, "SELECT value FROM app_settings WHERE key=?", TabletPreferencesKey).Scan(&raw)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	prefs := struct {
		Days int `json:"backdate_days"`
	}{DefaultBackdateDays}
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &prefs); err != nil {
			return false, err
		}
	}
	return ValidBackdateDays(prefs.Days) && date >= now.AddDate(0, 0, -prefs.Days).Format(model.DateFormat), nil
}

func (s *Store) CanCompleteOn(ctx context.Context, date string, now time.Time, admin bool) (bool, error) {
	return canCompleteOn(ctx, s.db, date, now, admin)
}

func backdatedPoints(ctx context.Context, tx *sql.Tx, id, user int64, date string) (int, error) {
	var points int
	var category string
	if err := tx.QueryRowContext(ctx, `SELECT CAST(c.points_value*cs.points_multiplier AS INTEGER),c.category
		FROM chore_completions cc JOIN chore_schedules cs ON cs.id=cc.chore_schedule_id
		JOIN chores c ON c.id=cs.chore_id WHERE cc.id=?`, id).Scan(&points, &category); err != nil {
		return 0, err
	}
	if category != model.CategoryCore && category != model.CategoryBonus {
		return points, nil
	}
	chores, err := scheduledChoresForUser(ctx, tx, user, []string{date}, time.Now())
	if err != nil {
		return 0, err
	}
	core, bonus := DailyTaskGates(chores)
	if (category == model.CategoryCore && !core) || (category == model.CategoryBonus && !bonus) {
		return 0, nil
	}
	return points, nil
}

func refundResolvedDayDecay(ctx context.Context, tx *sql.Tx, user int64, date string) error {
	key := fmt.Sprintf("points_decay:%d:%s", user, date)
	var debit int64
	err := tx.QueryRowContext(ctx, `SELECT p.id FROM point_transactions p
		WHERE p.idempotency_key=? AND p.reason='points_decay' AND p.amount<0
		AND NOT EXISTS (SELECT 1 FROM point_transactions r WHERE r.reverses_id=p.id)`, key).Scan(&debit)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	day, err := time.Parse(model.DateFormat, date)
	if err != nil {
		return err
	}
	required, resolved, err := streakDay(ctx, tx, user, day)
	if err != nil || resolved != required {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO point_transactions (user_id,amount,reason,note,idempotency_key,reverses_id)
		SELECT user_id,-amount,reason,?,?,id FROM point_transactions WHERE id=?`, lateDecayRefundNote, "waived:"+key, debit); err != nil {
		return err
	}
	return restoreDecaySavings(ctx, tx, user, date, lateDecayRefundNote)
}

func restoreDecaySavings(ctx context.Context, tx *sql.Tx, user int64, date, note string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO point_transactions (user_id,amount,reason,reference_id,note,reverses_id)
		SELECT g.user_id,-g.amount,g.reason,g.reference_id,?,g.id FROM point_transactions g
		JOIN reward_commitments rc ON rc.id=g.reference_id
		WHERE g.user_id=? AND g.reason=? AND g.note=? AND rc.status=?
		AND NOT EXISTS (SELECT 1 FROM point_transactions r WHERE r.reverses_id=g.id)`,
		note, user, model.ReasonGoalBreak, decayReclaimNote(date), model.CommitmentActive)
	return err
}

func undoBackdatedRefunds(ctx context.Context, tx *sql.Tx, schedule, user int64, date string) error {
	day, err := time.Parse(model.DateFormat, date)
	if err != nil {
		return err
	}
	chores, err := scheduledChoresForUser(ctx, tx, user, []string{date}, day)
	if err != nil {
		return err
	}
	unresolved := false
	for _, c := range chores {
		if !model.CountsTowardDay(c.Category) || (c.FamilyTask != nil && date != c.FamilyTask.End) ||
			(c.CompletionStatus != nil && (*c.CompletionStatus == model.StatusApproved || *c.CompletionStatus == model.StatusExcused)) {
			continue
		}
		unresolved = true
		if c.ScheduleID == schedule {
			if _, err := tx.ExecContext(ctx, `DELETE FROM point_transactions WHERE idempotency_key=? AND note=?`,
				"waived:"+missedChorePenaltyKey(user, schedule, date), taskPenaltyRefundNote); err != nil {
				return err
			}
		}
	}
	if !unresolved {
		return nil
	}
	key := fmt.Sprintf("waived:points_decay:%d:%s", user, date)
	_, err = tx.ExecContext(ctx, `DELETE FROM point_transactions WHERE user_id=? AND note=? AND
		(idempotency_key=? OR reverses_id IN (SELECT id FROM point_transactions WHERE user_id=? AND reason=? AND note=?))`,
		user, lateDecayRefundNote, key, user, model.ReasonGoalBreak, decayReclaimNote(date))
	return err
}
