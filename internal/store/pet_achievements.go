package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/liftedkilt/openchore/internal/model"
)

var ErrPetModeChanged = errors.New("pet reward mode changed")

type PetProgress struct{ approvedTasks, longestStreak, milestones int }

func (s *Store) PetProgress(ctx context.Context, userID int64) (PetProgress, error) {
	return petProgress(ctx, s.db, userID)
}

func petProgress(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, userID int64) (PetProgress, error) {
	var p PetProgress
	err := q.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM (
			SELECT cs.chore_id, cc.completion_date FROM chore_completions cc
			JOIN chore_schedules cs ON cs.id = cc.chore_schedule_id
			JOIN chores c ON c.id = cs.chore_id
			WHERE cc.completed_by = ? AND cs.assigned_to = cc.completed_by
			  AND cc.status = 'approved' AND cc.uncompleted_at IS NULL AND c.source != 'self'
			GROUP BY cs.chore_id, cc.completion_date
		)),
		COALESCE((SELECT longest_streak FROM user_streaks WHERE user_id = ?), 0),
		(SELECT COUNT(*) FROM point_transactions p WHERE p.user_id = ? AND p.reason = 'streak_bonus'
			AND p.amount > 0 AND p.reverses_id IS NULL
			AND NOT EXISTS (SELECT 1 FROM point_transactions r WHERE r.reverses_id = p.id))`, userID, userID, userID).
		Scan(&p.approvedTasks, &p.longestStreak, &p.milestones)
	return p, err
}

func (p PetProgress) Unlock(action string) model.PetUnlock {
	switch action {
	case model.PetActionAccessory, model.PetActionRestyle:
		return model.PetUnlock{Tasks: max(0, 5-p.approvedTasks)}
	case model.PetActionDesign, model.PetActionPicture:
		return model.PetUnlock{Tasks: max(0, 10-p.approvedTasks)}
	case model.PetActionNewAnimal:
		return model.PetUnlock{Tasks: max(0, 20-p.approvedTasks)}
	case model.PetActionCharacter:
		if p.longestStreak < 7 && p.milestones == 0 {
			return model.PetUnlock{StreakDays: 7 - p.longestStreak, Milestones: 1}
		}
	}
	return model.PetUnlock{}
}

type PetLockedError struct{ Unlock model.PetUnlock }

func (*PetLockedError) Error() string { return "pet reward is still locked" }

func redeemPetAchievement(ctx context.Context, tx *sql.Tx, userID, rewardID int64, action, sendID string, stock sql.NullInt64) (*model.RewardRedemption, error) {
	progress, err := petProgress(ctx, tx, userID)
	if err != nil {
		return nil, err
	}
	if unlock := progress.Unlock(action); unlock.Locked() {
		return nil, &PetLockedError{Unlock: unlock}
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO reward_redemptions (reward_id, user_id, points_spent) VALUES (?, ?, 0)`, rewardID, userID)
	if err != nil {
		return nil, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return nil, err
	}
	if stock.Valid {
		if _, err := tx.ExecContext(ctx, `UPDATE rewards SET stock = stock - 1 WHERE id = ?`, rewardID); err != nil {
			return nil, err
		}
	}
	if err := markFriendSendPaid(ctx, tx, sendID, id); err != nil {
		return nil, err
	}
	return &model.RewardRedemption{ID: id, RewardID: rewardID, UserID: userID}, nil
}
