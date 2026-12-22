package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
)

func (s *Store) RecalculateStreak(ctx context.Context, userID int64, date string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := refreshStreakTx(ctx, tx, userID, date, false); err != nil {
		return err
	}
	return tx.Commit()
}

// recordCompletionStreakTx runs on the same connection as the completion write.
// Restoring an already approved completion updates the streak without making a new award.
func recordCompletionStreakTx(ctx context.Context, tx *sql.Tx, id int64, award bool) (*model.StreakReward, error) {
	var userID, schedule, assignee int64
	var date, status string
	var backdated bool
	err := tx.QueryRowContext(ctx, `SELECT CASE WHEN cc.status = 'excused' THEN cs.assigned_to ELSE cc.completed_by END,
		cc.completion_date, cc.family_backdated, cc.status, cs.id, cs.assigned_to
		FROM chore_completions cc JOIN chore_schedules cs ON cs.id = cc.chore_schedule_id
		JOIN chores c ON c.id = cs.chore_id
		WHERE cc.id = ? AND cc.uncompleted_at IS NULL AND cc.status IN ('approved', 'excused')
		AND c.category IN ('required', 'core')`, id).Scan(&userID, &date, &backdated, &status, &schedule, &assignee)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	date = normalizeDate(date)
	if backdated && status == model.StatusApproved {
		if userID == assignee {
			if err := waiveFamilyPenalty(ctx, tx, schedule, userID, date); err != nil {
				return nil, err
			}
		}
		if err := reconcileTaskPoints(ctx, tx, userID, date, true); err != nil {
			return nil, err
		}
		if err := refundResolvedDayDecay(ctx, tx, userID, date); err != nil {
			return nil, err
		}
	}
	if !award {
		date = time.Now().Format(model.DateFormat)
	}
	return refreshStreakTx(ctx, tx, userID, date, award)
}

func refreshStreakTx(ctx context.Context, tx *sql.Tx, userID int64, date string, award bool) (*model.StreakReward, error) {
	today := date
	if award {
		today = time.Now().Format(model.DateFormat)
	}
	current, err := streakOn(ctx, tx, userID, today)
	if err != nil {
		return nil, err
	}
	var earned *model.StreakReward
	longest := current.CurrentStreak
	if award && date <= today {
		reached := current
		if date != today {
			reached, err = streakOn(ctx, tx, userID, date)
			if err != nil {
				return nil, err
			}
		}
		if reached.LastCompletedDate != nil && *reached.LastCompletedDate == date {
			var runLength int
			earned, runLength, err = creditRepairedRun(ctx, tx, userID, reached, today)
			if err != nil {
				return nil, err
			}
			longest = max(longest, runLength)
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO user_streaks
		(user_id, current_streak, longest_streak, streak_start_date, last_completed_date)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET
		  current_streak = excluded.current_streak,
		  longest_streak = MAX(user_streaks.longest_streak, excluded.longest_streak),
		  streak_start_date = excluded.streak_start_date,
		  last_completed_date = excluded.last_completed_date,
		  updated_at = CURRENT_TIMESTAMP`, userID, current.CurrentStreak, longest, current.StreakStartDate, current.LastCompletedDate)
	if err != nil {
		return nil, err
	}
	return earned, nil
}

// Consider only milestones on or after the date that was completed. A
// later already-completed day can now reach a milestone across the gap.
func creditRepairedRun(ctx context.Context, tx *sql.Tx, user int64, reached model.UserStreak, today string) (*model.StreakReward, int, error) {
	first, err := time.Parse(model.DateFormat, *reached.LastCompletedDate)
	if err != nil {
		return nil, 0, err
	}
	days := []string{*reached.LastCompletedDate}
	for i := 1; i <= 365; i++ {
		day := first.AddDate(0, 0, i)
		date := day.Format(model.DateFormat)
		if date > today {
			break
		}
		required, resolved, err := streakDay(ctx, tx, user, day)
		if err != nil {
			return nil, 0, err
		}
		if resolved < required {
			break
		}
		if required > 0 {
			days = append(days, date)
		}
	}
	var earned *model.StreakReward
	for i, date := range days {
		milestone := reached
		milestone.CurrentStreak += i
		milestone.LastCompletedDate = &date
		reward, err := creditStreakMilestone(ctx, tx, user, milestone, days[len(days)-1])
		if err != nil {
			return nil, 0, err
		}
		if reward != nil {
			earned = reward
		}
	}
	return earned, reached.CurrentStreak + len(days) - 1, nil
}

func streakDay(ctx context.Context, tx *sql.Tx, userID int64, day time.Time) (required, resolved int, err error) {
	date := day.Format(model.DateFormat)
	chores, err := scheduledChoresForUser(ctx, tx, userID, []string{date}, day)
	if err != nil {
		return 0, 0, err
	}
	for _, chore := range chores {
		if !model.CountsTowardDay(chore.Category) || (chore.FamilyTask != nil && date != chore.FamilyTask.End) {
			continue
		}
		required++
		if chore.CompletionStatus != nil && (*chore.CompletionStatus == model.StatusApproved || *chore.CompletionStatus == model.StatusExcused) {
			resolved++
		}
	}
	return required, resolved, nil
}

func streakOn(ctx context.Context, tx *sql.Tx, userID int64, date string) (model.UserStreak, error) {
	last, err := time.Parse(model.DateFormat, date)
	if err != nil {
		return model.UserStreak{}, err
	}
	var streak model.UserStreak
	for i := 0; i <= 365; i++ {
		d := last.AddDate(0, 0, -i)
		day := d.Format(model.DateFormat)
		required, resolved, err := streakDay(ctx, tx, userID, d)
		if err != nil {
			return streak, err
		}
		if required == 0 {
			continue
		}
		if resolved != required {
			if i == 0 {
				continue
			}
			break
		}
		streak.CurrentStreak++
		streak.StreakStartDate = &day
		if streak.LastCompletedDate == nil {
			streak.LastCompletedDate = &day
		}
	}
	return streak, nil
}

func creditStreakMilestone(ctx context.Context, tx *sql.Tx, userID int64, streak model.UserStreak, end string) (*model.StreakReward, error) {
	var reward model.StreakReward
	err := tx.QueryRowContext(ctx, `SELECT id, streak_days, bonus_points, label FROM streak_rewards
		WHERE streak_days = ? AND ? >= (SELECT value FROM app_settings WHERE key = 'family_streak_activation_day')`,
		streak.CurrentStreak, *streak.LastCompletedDate).Scan(&reward.ID, &reward.StreakDays, &reward.BonusPoints, &reward.Label)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	prefix := fmt.Sprintf("family:streak:%d:%d:", userID, reward.StreakDays)
	res, err := tx.ExecContext(ctx, `INSERT INTO point_transactions (user_id, amount, reason, reference_id, note, idempotency_key)
		SELECT ?, ?, ?, ?, ?, ? WHERE NOT EXISTS (
		  SELECT 1 FROM point_transactions WHERE idempotency_key BETWEEN ? AND ?
		) ON CONFLICT DO NOTHING`, userID, reward.BonusPoints, model.ReasonStreakBonus, reward.ID, reward.Label,
		prefix+*streak.LastCompletedDate, prefix+*streak.StreakStartDate, prefix+end)
	if err != nil {
		return nil, err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return nil, err
	}
	return &reward, nil
}
