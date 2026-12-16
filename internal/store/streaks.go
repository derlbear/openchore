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
	var userID int64
	var date string
	err := tx.QueryRowContext(ctx, `SELECT CASE WHEN cc.status = 'excused' THEN cs.assigned_to ELSE cc.completed_by END, cc.completion_date
		FROM chore_completions cc JOIN chore_schedules cs ON cs.id = cc.chore_schedule_id
		JOIN chores c ON c.id = cs.chore_id
		WHERE cc.id = ? AND cc.uncompleted_at IS NULL AND cc.status IN ('approved', 'excused')
		AND c.category IN ('required', 'core')`, id).Scan(&userID, &date)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !award {
		date = time.Now().Format(model.DateFormat)
	}
	return refreshStreakTx(ctx, tx, userID, normalizeDate(date), award)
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
	if award && date <= today {
		reached := current
		if date != today {
			reached, err = streakOn(ctx, tx, userID, date)
			if err != nil {
				return nil, err
			}
		}
		if reached.LastCompletedDate != nil && *reached.LastCompletedDate == date {
			end := date
			if current.StreakStartDate != nil && current.LastCompletedDate != nil && *current.StreakStartDate <= date && date <= *current.LastCompletedDate {
				end = *current.LastCompletedDate
			}
			earned, err = creditStreakMilestone(ctx, tx, userID, reached, end)
			if err != nil {
				return nil, err
			}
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
		  updated_at = CURRENT_TIMESTAMP`, userID, current.CurrentStreak, current.CurrentStreak, current.StreakStartDate, current.LastCompletedDate)
	if err != nil {
		return nil, err
	}
	return earned, nil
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
		chores, err := scheduledChoresForUser(ctx, tx, userID, []string{day}, d)
		if err != nil {
			return streak, err
		}
		required, resolved := 0, 0
		for _, chore := range chores {
			if chore.FamilyTask != nil && day != chore.FamilyTask.End {
				continue
			}
			if model.CountsTowardDay(chore.Category) {
				required++
				if chore.CompletionStatus != nil && (*chore.CompletionStatus == model.StatusApproved || *chore.CompletionStatus == model.StatusExcused) {
					resolved++
				}
			}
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
