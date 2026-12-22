package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
)

type taskAction struct {
	ctx                        context.Context
	tx                         *sql.Tx
	plan                       model.FamilyTaskPlan
	window                     model.TaskWindow
	member                     model.FamilyTaskMember
	action                     model.FamilyTaskAction
	today                      string
	admin                      bool
	category                   string
	approval, photo, automatic bool
}

func (s *Store) ActOnFamilyTask(ctx context.Context, schedule, caller int64, admin bool, input model.FamilyTaskAction, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Acquire the write lock before reading slots, confirmations or points.
	if _, err := tx.ExecContext(ctx, "UPDATE family_task_members SET points=points WHERE schedule_id=?", schedule); err != nil {
		return err
	}
	a := taskAction{ctx: ctx, tx: tx, action: input, today: now.Format(model.DateFormat), admin: admin}
	var paused bool
	err = tx.QueryRowContext(ctx, `SELECT `+taskPlanColumns+`,m.schedule_id,m.user_id,m.points,
		c.category,c.requires_approval,c.requires_photo,c.auto_complete,(u.paused OR u.admin_only)
		FROM family_task_members m JOIN family_task_plans p ON p.id=m.plan_id JOIN chores c ON c.id=p.chore_id
		JOIN users u ON u.id=m.user_id
		WHERE m.schedule_id=?`, schedule).Scan(append(scanPlan(&a.plan), &a.member.ScheduleID, &a.member.UserID, &a.member.Points,
		&a.category, &a.approval, &a.photo, &a.automatic, &paused)...)
	if err != nil {
		return err
	}
	if input.Action == "submit" || input.Action == "confirm" {
		var inactive bool
		if err := tx.QueryRowContext(ctx, "SELECT admin_only FROM users WHERE id=?", a.member.UserID).Scan(&inactive); err != nil {
			return err
		}
		if inactive {
			return ErrFamilyTaskForbidden
		}
	}
	if !admin && (caller != a.member.UserID || a.automatic || paused) {
		return ErrFamilyTaskForbidden
	}
	if a.action.Date == "" {
		a.action.Date = a.today
	}
	allowed, err := canCompleteOn(ctx, tx, a.action.Date, now, admin)
	if err != nil {
		return err
	}
	if !allowed {
		return ErrFamilyTaskConflict
	}
	dates, err := participationDates(ctx, tx, a.member.UserID, []string{a.action.Date})
	if err != nil {
		return err
	}
	if len(dates) == 0 && (input.Action == "submit" || input.Action == "confirm") {
		return ErrFamilyTaskForbidden
	}
	var ok bool
	a.window, ok = a.plan.Window(a.action.Date)
	if !ok || a.action.WindowStart != a.window.Start {
		return ErrFamilyTaskConflict
	}
	vacation, err := readVacation(ctx, tx)
	if err != nil {
		return err
	}
	if input.Action == "submit" && !vacation.Active(a.plan.ChoreID, a.action.Date) {
		return ErrVacationInactive
	}
	a.window = vacation.window(a.plan.ChoreID, a.window)
	switch input.Action {
	case "submit":
		err = a.submit()
	case "confirm", "approve", "exclude", "include", "reject", "undo":
		err = a.changeAttempt()
	case "excuse", "unexcuse":
		if !admin {
			return ErrFamilyTaskForbidden
		}
		err = a.changeExcuse()
	default:
		return ErrFamilyTaskInvalid
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (a taskAction) submit() error {
	if a.photo && a.action.PhotoURL == "" && !a.admin {
		return ErrFamilyTaskInvalid
	}
	progress, excused, err := familyProgress(a.ctx, a.tx, a.plan, a.member.ScheduleID, a.member.UserID, a.window, a.window.End)
	if err != nil {
		return err
	}
	if progress.AttemptID != 0 || progress.Done >= progress.Target || excused || progress.NextSlot != a.action.Slot {
		return ErrFamilyTaskConflict
	}
	scope := taskScope(a.plan.Mode, a.member.UserID)
	res, err := a.tx.ExecContext(a.ctx, `INSERT INTO family_task_attempts(plan_id,window_start,scope,slot,work_date,started_by,status,photo_url,family_backdated)
		VALUES(?,?,?,?,?,?,'waiting',?,?)`, a.plan.ID, a.window.Start, scope, progress.NextSlot, a.action.Date, a.member.UserID, a.action.PhotoURL, a.action.Date < a.today)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	if _, err := a.tx.ExecContext(a.ctx, `INSERT INTO family_task_participation(attempt_id,schedule_id,points,state)
		SELECT ?,m.schedule_id,m.points,CASE WHEN m.user_id=? THEN 'confirmed' WHEN e.completion_id IS NOT NULL OR EXISTS (SELECT 1 FROM users u WHERE u.id=m.user_id AND u.admin_only=1) THEN 'excluded' ELSE 'waiting' END
		FROM family_task_members m LEFT JOIN family_task_excuses e ON e.schedule_id=m.schedule_id AND e.window_start=?
		WHERE m.plan_id=? AND (?='joint' OR m.schedule_id=?)`,
		id, a.member.UserID, a.window.Start, a.plan.ID, a.plan.Mode, a.member.ScheduleID); err != nil {
		return err
	}
	return a.advance(id, a.action.Date, a.admin)
}

func (a taskAction) changeAttempt() error {
	var state, workDate string
	var started, scope int64
	id := a.action.AttemptID
	err := a.tx.QueryRowContext(a.ctx, `SELECT status,work_date,started_by,scope FROM family_task_attempts
		WHERE id=? AND plan_id=? AND window_start=?`, id, a.plan.ID, a.window.Start).Scan(&state, &workDate, &started, &scope)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrFamilyTaskConflict
	}
	if err != nil {
		return err
	}
	if scope != taskScope(a.plan.Mode, a.member.UserID) || state == "withdrawn" || state == "rejected" {
		return ErrFamilyTaskConflict
	}
	switch a.action.Action {
	case "confirm":
		if state != "waiting" {
			return ErrFamilyTaskConflict
		}
		res, err := a.tx.ExecContext(a.ctx, `UPDATE family_task_participation SET state='confirmed'
			WHERE attempt_id=? AND schedule_id=? AND state='waiting'`, id, a.member.ScheduleID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return ErrFamilyTaskConflict
		}
		return a.advance(id, workDate, false)
	case "approve", "reject":
		if !a.admin {
			return ErrFamilyTaskForbidden
		}
		if state != "approval" && state != "waiting" {
			return ErrFamilyTaskConflict
		}
		if a.action.Action == "reject" {
			_, err := a.tx.ExecContext(a.ctx, "UPDATE family_task_attempts SET status='rejected' WHERE id=?", id)
			return err
		}
		if _, err := a.tx.ExecContext(a.ctx, "UPDATE family_task_participation SET state='confirmed' WHERE attempt_id=? AND state='waiting'", id); err != nil {
			return err
		}
		return a.advance(id, workDate, true)
	case "exclude", "include":
		if !a.admin || a.plan.Mode != model.TaskJoint {
			return ErrFamilyTaskForbidden
		}
		return a.correct(id, workDate, state, a.action.Action == "include")
	case "undo":
		if !a.admin && started != a.member.UserID {
			return ErrFamilyTaskForbidden
		}
		return undoFamilyAttempt(a.ctx, a.tx, id, a.today)
	}
	return ErrFamilyTaskInvalid
}

func (a taskAction) correct(id int64, date, status string, include bool) error {
	var schedule int64
	var prior string
	var completion sql.NullInt64
	err := a.tx.QueryRowContext(a.ctx, `SELECT p.schedule_id,p.state,p.completion_id FROM family_task_participation p
		JOIN family_task_members m ON m.schedule_id=p.schedule_id WHERE attempt_id=? AND m.user_id=?`,
		id, a.action.MemberID).Scan(&schedule, &prior, &completion)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrFamilyTaskInvalid
	}
	if err != nil {
		return err
	}
	if (include && prior != "excluded") || (!include && prior == "excluded") {
		return ErrFamilyTaskConflict
	}
	next := "excluded"
	if include {
		next = "confirmed"
	}
	if !include && completion.Valid {
		if err := reverseFamilyCompletion(a.ctx, a.tx, completion.Int64); err != nil {
			return err
		}
	}
	if _, err := a.tx.ExecContext(a.ctx, "UPDATE family_task_participation SET state=?,completion_id=NULL WHERE attempt_id=? AND schedule_id=?", next, id, schedule); err != nil {
		return err
	}
	if status == "approved" {
		if include {
			if err := a.writeCompletions(id, date); err != nil {
				return err
			}
		} else {
			var remaining bool
			if err := a.tx.QueryRowContext(a.ctx, "SELECT EXISTS(SELECT 1 FROM family_task_participation WHERE attempt_id=? AND state='confirmed')", id).Scan(&remaining); err != nil {
				return err
			}
			if !remaining {
				return undoFamilyAttempt(a.ctx, a.tx, id, a.today)
			}
		}
		return a.refresh(a.action.MemberID, date, include)
	}
	return a.advance(id, date, false)
}

type taskCredit struct {
	user, schedule int64
	points         int
	photo          string
}

func (a taskAction) advance(id int64, date string, force bool) error {
	if _, err := a.tx.ExecContext(a.ctx, `UPDATE family_task_participation SET state='excluded' WHERE attempt_id=? AND completion_id IS NULL AND schedule_id IN (SELECT m.schedule_id FROM family_task_members m JOIN users u ON u.id=m.user_id WHERE u.admin_only=1)`, id); err != nil {
		return err
	}
	var waiting, confirmed int
	if err := a.tx.QueryRowContext(a.ctx, `SELECT COUNT(*) FILTER(WHERE state='waiting'),COUNT(*) FILTER(WHERE state='confirmed')
		FROM family_task_participation WHERE attempt_id=?`, id).Scan(&waiting, &confirmed); err != nil {
		return err
	}
	if waiting != 0 {
		return nil
	}
	state := "approved"
	if confirmed == 0 {
		state = "withdrawn"
	} else if a.approval && !force {
		state = "approval"
	}
	if _, err := a.tx.ExecContext(a.ctx, "UPDATE family_task_attempts SET status=? WHERE id=?", state, id); err != nil {
		return err
	}
	if state != "approved" {
		return nil
	}
	if err := a.writeCompletions(id, date); err != nil {
		return err
	}
	rows, err := a.tx.QueryContext(a.ctx, `SELECT m.user_id FROM family_task_members m WHERE m.plan_id=?
		AND (?='fcfs' OR m.schedule_id IN(SELECT schedule_id FROM family_task_participation WHERE attempt_id=?))`, a.plan.ID, a.plan.Mode, id)
	if err != nil {
		return err
	}
	users, err := readTaskUsers(rows)
	if err != nil {
		return err
	}
	for _, u := range users {
		if err := a.refresh(u, date, true); err != nil {
			return err
		}
	}
	return nil
}

func readTaskUsers(rows *sql.Rows) ([]int64, error) {
	defer rows.Close()
	var users []int64
	for rows.Next() {
		var u int64
		if err := rows.Scan(&u); err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

func (a taskAction) writeCompletions(id int64, date string) error {
	rows, err := a.tx.QueryContext(a.ctx, `SELECT m.user_id,p.schedule_id,p.points,a.photo_url FROM family_task_participation p
		JOIN family_task_members m ON m.schedule_id=p.schedule_id JOIN family_task_attempts a ON a.id=p.attempt_id
		WHERE a.id=? AND p.state='confirmed' AND p.completion_id IS NULL ORDER BY p.schedule_id`, id)
	if err != nil {
		return err
	}
	var entries []taskCredit
	for rows.Next() {
		var p taskCredit
		if err := rows.Scan(&p.user, &p.schedule, &p.points, &p.photo); err != nil {
			rows.Close()
			return err
		}
		entries = append(entries, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, p := range entries {
		res, err := a.tx.ExecContext(a.ctx, `INSERT INTO chore_completions(chore_schedule_id,completed_by,status,completion_date,photo_url,family_backdated)
			SELECT ?,?,'approved',?,?,family_backdated FROM family_task_attempts WHERE id=?`, p.schedule, p.user, date, p.photo, id)
		if err != nil {
			return err
		}
		completion, err := res.LastInsertId()
		if err != nil {
			return err
		}
		if _, err := a.tx.ExecContext(a.ctx, "UPDATE family_task_participation SET completion_id=? WHERE attempt_id=? AND schedule_id=?", completion, id, p.schedule); err != nil {
			return err
		}
	}
	return nil
}

func (a taskAction) refresh(user int64, date string, award bool) error {
	dailyGate := a.plan.FirstDay == a.plan.LastDay && model.CountsTowardDay(a.category)
	if err := reconcileTaskPoints(a.ctx, a.tx, user, date, dailyGate); err != nil {
		return err
	}
	if a.window.End != date && a.window.End <= a.today {
		if err := reconcileTaskPoints(a.ctx, a.tx, user, a.window.End, dailyGate); err != nil {
			return err
		}
	}
	if !model.CountsTowardDay(a.category) {
		return nil
	}
	if a.window.End <= a.today {
		chores, err := scheduledChoresForUser(a.ctx, a.tx, user, []string{a.window.End}, time.Now())
		if err != nil {
			return err
		}
		for _, c := range chores {
			if c.FamilyTask != nil && c.FamilyTask.PlanID == a.plan.ID && c.Completed {
				if err := waiveFamilyPenalty(a.ctx, a.tx, c.ScheduleID, user, a.window.End); err != nil {
					return err
				}
				break
			}
		}
		if award && a.window.End < a.today {
			if err := refundResolvedDayDecay(a.ctx, a.tx, user, a.window.End); err != nil {
				return err
			}
		}
	}
	streakDate := a.today
	if award && a.window.End <= a.today {
		streakDate = a.window.End
	}
	_, err := refreshStreakTx(a.ctx, a.tx, user, streakDate, award && a.window.End <= a.today)
	return err
}

func reverseFamilyCompletion(ctx context.Context, tx *sql.Tx, id int64) error {
	var user int64
	var points int
	err := tx.QueryRowContext(ctx, `SELECT cc.completed_by, COALESCE(SUM(pt.amount),0) FROM chore_completions cc
		LEFT JOIN point_transactions pt ON pt.reference_id=cc.id AND pt.reason='chore_complete'
		WHERE cc.id=? AND cc.uncompleted_at IS NULL GROUP BY cc.id`, id).Scan(&user, &points)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE chore_completions SET uncompleted_at=CURRENT_TIMESTAMP WHERE id=?", id); err != nil {
		return err
	}
	if points != 0 {
		if _, err := tx.ExecContext(ctx, `INSERT INTO point_transactions(user_id,amount,reason,reference_id) VALUES(?,?,'chore_uncomplete',?)`, user, -points, id); err != nil {
			return err
		}
	}
	return reverseAutoContributeTx(ctx, tx, user, id)
}

func undoFamilyAttempt(ctx context.Context, tx *sql.Tx, id int64, today string) error {
	var backdated bool
	var chore int64
	var window model.TaskWindow
	if err := tx.QueryRowContext(ctx, `SELECT a.family_backdated,p.chore_id,a.window_start,date(a.window_start, '+'||(p.last_day-p.first_day)||' days')
		FROM family_task_attempts a JOIN family_task_plans p ON p.id=a.plan_id WHERE a.id=?`, id).
		Scan(&backdated, &chore, &window.Start, &window.End); err != nil {
		return err
	}
	vacation, err := readVacation(ctx, tx)
	if err != nil {
		return err
	}
	deadline := vacation.window(chore, window).End
	rows, err := tx.QueryContext(ctx, `SELECT completion_id FROM family_task_participation WHERE attempt_id=? AND completion_id IS NOT NULL`, id)
	if err != nil {
		return err
	}
	ids, err := readTaskUsers(rows)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE family_task_attempts SET status='withdrawn' WHERE id=?", id); err != nil {
		return err
	}
	for _, completion := range ids {
		if err := reverseFamilyCompletion(ctx, tx, completion); err != nil {
			return err
		}
	}
	rows, err = tx.QueryContext(ctx, `SELECT m.user_id FROM family_task_members m JOIN family_task_attempts a ON a.plan_id=m.plan_id
		WHERE a.id=? AND (a.scope=0 OR m.user_id=a.scope)`, id)
	if err != nil {
		return err
	}
	users, err := readTaskUsers(rows)
	if err != nil {
		return err
	}
	for _, u := range users {
		if backdated && deadline >= window.Start && deadline < today {
			var schedule int64
			if err := tx.QueryRowContext(ctx, `SELECT m.schedule_id FROM family_task_members m
				JOIN family_task_attempts a ON a.plan_id=m.plan_id WHERE a.id=? AND m.user_id=?`, id, u).Scan(&schedule); err != nil {
				return err
			}
			if err := undoBackdatedRefunds(ctx, tx, schedule, u, deadline); err != nil {
				return err
			}
		}
		if _, err := refreshStreakTx(ctx, tx, u, today, false); err != nil {
			return err
		}
	}
	return nil
}

func (a taskAction) changeExcuse() error {
	var id int64
	err := a.tx.QueryRowContext(a.ctx, "SELECT completion_id FROM family_task_excuses WHERE schedule_id=? AND window_start=?", a.member.ScheduleID, a.window.Start).Scan(&id)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if a.action.Action == "unexcuse" {
		if id == 0 {
			return ErrFamilyTaskConflict
		}
		if _, err := a.tx.ExecContext(a.ctx, "UPDATE chore_completions SET uncompleted_at=CURRENT_TIMESTAMP WHERE id=?", id); err != nil {
			return err
		}
		if _, err := a.tx.ExecContext(a.ctx, "DELETE FROM family_task_excuses WHERE schedule_id=? AND window_start=?", a.member.ScheduleID, a.window.Start); err != nil {
			return err
		}
	} else {
		if id != 0 {
			return ErrFamilyTaskConflict
		}
		res, err := a.tx.ExecContext(a.ctx, `INSERT INTO chore_completions(chore_schedule_id,completed_by,status,completion_date) VALUES(?,?,'excused',?)`,
			a.member.ScheduleID, a.member.UserID, a.window.End)
		if err != nil {
			return err
		}
		id, err = res.LastInsertId()
		if err != nil {
			return err
		}
		if _, err := a.tx.ExecContext(a.ctx, `INSERT INTO family_task_excuses(schedule_id,window_start,completion_id) VALUES(?,?,?)`,
			a.member.ScheduleID, a.window.Start, id); err != nil {
			return err
		}
		var attempt int64
		err = a.tx.QueryRowContext(a.ctx, `SELECT a.id FROM family_task_attempts a JOIN family_task_participation p ON p.attempt_id=a.id
			WHERE a.plan_id=? AND a.window_start=? AND a.status IN ('waiting','approval') AND p.schedule_id=?`, a.plan.ID, a.window.Start, a.member.ScheduleID).Scan(&attempt)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if attempt != 0 {
			if _, err := a.tx.ExecContext(a.ctx, "UPDATE family_task_participation SET state='excluded' WHERE attempt_id=? AND schedule_id=?", attempt, a.member.ScheduleID); err != nil {
				return err
			}
			if err := a.advance(attempt, a.action.Date, false); err != nil {
				return err
			}
		}
		if err := waiveFamilyPenalty(a.ctx, a.tx, a.member.ScheduleID, a.member.UserID, a.window.End); err != nil {
			return err
		}
	}
	return a.refresh(a.member.UserID, a.action.Date, a.action.Action == "excuse")
}
