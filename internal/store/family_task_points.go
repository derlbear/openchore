package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
)

func DailyTaskGates(chores []model.ScheduledChore) (core, bonus bool) {
	core, bonus = true, true
	for _, chore := range chores {
		if !model.CountsTowardDay(chore.Category) || (chore.FamilyTask != nil && chore.FamilyTask.Flexible) {
			continue
		}
		if chore.Completed && chore.CompletionStatus != nil && (*chore.CompletionStatus == model.StatusApproved || *chore.CompletionStatus == model.StatusExcused) {
			continue
		}
		bonus = false
		if chore.Category == model.CategoryRequired {
			core = false
		}
	}
	return
}

func releaseFamilyTaskPoints(ctx context.Context, tx *sql.Tx, completion int64) error {
	var user int64
	var date string
	err := tx.QueryRowContext(ctx, `SELECT cc.completed_by,cc.completion_date FROM chore_completions cc
		JOIN chore_schedules cs ON cs.id=cc.chore_schedule_id
		JOIN chores c ON c.id=cs.chore_id
		WHERE cc.id=? AND cc.status IN ('approved','excused') AND c.category IN ('required','core')
		AND EXISTS(SELECT 1 FROM family_task_participation p JOIN chore_completions fc ON fc.id=p.completion_id
			WHERE fc.completed_by=cc.completed_by AND fc.completion_date=cc.completion_date
			AND fc.status='approved' AND fc.uncompleted_at IS NULL)`, completion).Scan(&user, &date)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return reconcileTaskPoints(ctx, tx, user, normalizeDate(date), false)
}

func reconcileTaskPoints(ctx context.Context, tx *sql.Tx, user int64, date string, includeOrdinary bool) error {
	chores, err := scheduledChoresForUser(ctx, tx, user, []string{date}, time.Now())
	if err != nil {
		return err
	}
	core, bonus := DailyTaskGates(chores)
	rows, err := tx.QueryContext(ctx, `SELECT cc.id,c.category,
		COALESCE(p.points,CAST(c.points_value*cs.points_multiplier AS INTEGER)),p.completion_id IS NOT NULL,
		COALESCE((SELECT SUM(pt.amount) FROM point_transactions pt WHERE pt.reference_id=cc.id
		  AND pt.reason IN ('chore_complete','expiry_penalty')),0)
		FROM chore_completions cc JOIN chore_schedules cs ON cs.id=cc.chore_schedule_id
		JOIN chores c ON c.id=cs.chore_id LEFT JOIN family_task_participation p ON p.completion_id=cc.id
		WHERE cc.completed_by=? AND cc.completion_date=? AND cc.status='approved' AND cc.uncompleted_at IS NULL
		  AND (p.completion_id IS NOT NULL OR (? AND cs.assigned_to=cc.completed_by AND c.category IN ('core','bonus')))`, user, date, includeOrdinary)
	if err != nil {
		return err
	}
	type award struct {
		id    int64
		delta int
	}
	var awards []award
	for rows.Next() {
		var id int64
		var category string
		var target, existing int
		var advanced bool
		if err := rows.Scan(&id, &category, &target, &advanced, &existing); err != nil {
			rows.Close()
			return err
		}
		if (category == model.CategoryCore && !core) || (category == model.CategoryBonus && !bonus) {
			continue
		}
		if target > existing && (advanced || existing >= 0) {
			awards = append(awards, award{id, target - existing})
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, entry := range awards {
		if err := creditChorePointsTx(ctx, tx, user, entry.id, entry.delta); err != nil {
			return err
		}
	}
	return nil
}

const taskPenaltyRefundNote = "Penalty waived: task window resolved"

func waiveFamilyPenalty(ctx context.Context, tx *sql.Tx, schedule, user int64, date string) error {
	key := missedChorePenaltyKey(user, schedule, date)
	_, err := tx.ExecContext(ctx, `INSERT INTO point_transactions(user_id,amount,reason,reference_id,note,idempotency_key,reverses_id)
		SELECT user_id,-amount,'admin_adjust',reference_id,?,?,id
		FROM point_transactions WHERE idempotency_key=? AND reason='missed_chore'
		ON CONFLICT DO NOTHING`, taskPenaltyRefundNote, "waived:"+key, key)
	return err
}

func (s *Store) CloseFamilyTaskDay(ctx context.Context, user int64, date string) error {
	if date >= time.Now().Format(model.DateFormat) {
		return ErrFamilyTaskConflict
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "UPDATE family_task_members SET points=points WHERE user_id=?", user); err != nil {
		return err
	}
	chores, err := scheduledChoresForUser(ctx, tx, user, []string{date}, time.Now())
	if err != nil {
		return err
	}
	for _, chore := range chores {
		if chore.FamilyTask == nil || chore.FamilyTask.End != date || !model.CountsTowardDay(chore.Category) ||
			chore.Completed || chore.FamilyTask.AttemptID != 0 || chore.MissedPenaltyValue <= 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO point_transactions(user_id,amount,reason,reference_id,note,idempotency_key)
			VALUES (?,?,'missed_chore',?,'Task window expired',?) ON CONFLICT DO NOTHING`,
			user, -chore.MissedPenaltyValue, chore.ScheduleID, missedChorePenaltyKey(user, chore.ScheduleID, date)); err != nil {
			return err
		}
	}
	_, err = refreshStreakTx(ctx, tx, user, date, true)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// UndoFamilyTaskPoints makes the points-history Undo entry point share the
// same transaction and group semantics as the task view.
func (s *Store) UndoFamilyTaskPoints(ctx context.Context, completion int64, today string) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "UPDATE family_task_participation SET points=points WHERE completion_id=?", completion); err != nil {
		return false, err
	}
	var id int64
	var status string
	err = tx.QueryRowContext(ctx, `SELECT p.attempt_id,a.status FROM family_task_participation p
		JOIN family_task_attempts a ON a.id=p.attempt_id WHERE p.completion_id=?`, completion).Scan(&id, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if status != "approved" {
		return true, ErrFamilyTaskConflict
	}
	if err := undoFamilyAttempt(ctx, tx, id, today); err != nil {
		return true, err
	}
	return true, tx.Commit()
}
