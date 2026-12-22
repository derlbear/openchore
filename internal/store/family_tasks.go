package store

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
)

var (
	ErrFamilyTaskInvalid   = errors.New("invalid family task")
	ErrFamilyTaskConflict  = errors.New("the task has changed or its time window is closed")
	ErrFamilyTaskForbidden = errors.New("this action is not available for this profile")
)

type FamilyTaskDB interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

const taskPlanColumns = `p.id,p.chore_id,p.mode,p.anchor,p.weeks,p.first_day,p.last_day,p.target,p.active_from,COALESCE(p.retired_on,'')`

func scanPlan(p *model.FamilyTaskPlan) []any {
	return []any{&p.ID, &p.ChoreID, &p.Mode, &p.Anchor, &p.Weeks, &p.FirstDay, &p.LastDay, &p.Target, &p.ActiveFrom, &p.RetiredOn}
}

func FamilyTaskPlans(ctx context.Context, db FamilyTaskDB, choreID int64) ([]model.FamilyTaskPlan, error) {
	rows, err := db.QueryContext(ctx, `SELECT `+taskPlanColumns+`,m.schedule_id,m.user_id,m.points
		FROM family_task_plans p JOIN family_task_members m ON m.plan_id=p.id
		WHERE p.chore_id=? ORDER BY p.id,m.user_id`, choreID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.FamilyTaskPlan{}
	for rows.Next() {
		var p model.FamilyTaskPlan
		var m model.FamilyTaskMember
		if err := rows.Scan(append(scanPlan(&p), &m.ScheduleID, &m.UserID, &m.Points)...); err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].ID != p.ID {
			out = append(out, p)
		}
		out[len(out)-1].Members = append(out[len(out)-1].Members, m)
	}
	return out, rows.Err()
}

func (s *Store) ListFamilyTaskPlans(ctx context.Context, choreID int64) ([]model.FamilyTaskPlan, error) {
	return FamilyTaskPlans(ctx, s.db, choreID)
}

func (s *Store) CreateFamilyTaskPlan(ctx context.Context, p *model.FamilyTaskPlan) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := InsertFamilyTaskPlan(ctx, tx, p); err != nil {
		return err
	}
	return tx.Commit()
}

// InsertFamilyTaskPlan is used by both the administrator API and the YAML
// merger. Its caller owns the transaction.
func InsertFamilyTaskPlan(ctx context.Context, db FamilyTaskDB, p *model.FamilyTaskPlan) error {
	if !p.Valid() {
		return ErrFamilyTaskInvalid
	}
	if _, err := time.Parse(model.DateFormat, p.ActiveFrom); err != nil {
		return ErrFamilyTaskInvalid
	}
	var source string
	if err := db.QueryRowContext(ctx, "SELECT source FROM chores WHERE id=?", p.ChoreID).Scan(&source); err != nil {
		return err
	}
	if source == model.ChoreSourceSelf {
		return ErrFamilyTaskInvalid
	}
	for _, m := range p.Members {
		var role string
		if err := db.QueryRowContext(ctx, "SELECT role FROM users WHERE id=? AND admin_only=0", m.UserID).Scan(&role); err != nil {
			return err
		}
		if role != model.RoleChild {
			return ErrFamilyTaskInvalid
		}
	}
	existing, err := FamilyTaskPlans(ctx, db, p.ChoreID)
	if err != nil {
		return err
	}
	for _, old := range existing {
		if SameFamilyTaskPlan(old, *p) {
			if old.RetiredOn == "" {
				return ErrFamilyTaskConflict
			}
			p.ActiveFrom = max(p.ActiveFrom, old.RetiredOn)
		}
	}
	res, err := db.ExecContext(ctx, `INSERT INTO family_task_plans(chore_id,mode,anchor,weeks,first_day,last_day,target,active_from)
		VALUES(?,?,?,?,?,?,?,?)`, p.ChoreID, p.Mode, p.Anchor, p.Weeks, p.FirstDay, p.LastDay, p.Target, p.ActiveFrom)
	if err != nil {
		return err
	}
	p.ID, err = res.LastInsertId()
	if err != nil {
		return err
	}
	for i := range p.Members {
		m := &p.Members[i]
		// Expired before normal installations existed. This carrier never
		// recurs in ordinary schedule queries.
		res, err := db.ExecContext(ctx, `INSERT INTO chore_schedules(chore_id,assigned_to,specific_date,end_date)
			VALUES (?,?,'0001-01-01','0001-01-01')`, p.ChoreID, m.UserID)
		if err != nil {
			return err
		}
		m.ScheduleID, err = res.LastInsertId()
		if err != nil {
			return err
		}
		if _, err := db.ExecContext(ctx, `INSERT INTO family_task_members(schedule_id,plan_id,user_id,points) VALUES(?,?,?,?)`,
			m.ScheduleID, p.ID, m.UserID, m.Points); err != nil {
			return err
		}
	}
	return nil
}

func SameFamilyTaskPlan(a, b model.FamilyTaskPlan) bool {
	if a.Mode != b.Mode || a.Weeks != b.Weeks || a.FirstDay != b.FirstDay || a.LastDay != b.LastDay || len(a.Members) != len(b.Members) {
		return false
	}
	// Anchors in the same recurrence phase describe the same calendar windows.
	if a.Weeks > 0 {
		x, _ := time.Parse(model.DateFormat, a.Anchor)
		y, _ := time.Parse(model.DateFormat, b.Anchor)
		if int((x.Unix()-y.Unix())/86400)%(a.Weeks*7) != 0 {
			return false
		}
	}
	for _, m := range a.Members {
		if !slices.ContainsFunc(b.Members, func(n model.FamilyTaskMember) bool { return n.UserID == m.UserID }) {
			return false
		}
	}
	return true
}

func (s *Store) RetireFamilyTaskPlan(ctx context.Context, choreID, id int64, today string) error {
	var plan model.FamilyTaskPlan
	if err := s.db.QueryRowContext(ctx, "SELECT "+taskPlanColumns+" FROM family_task_plans p WHERE p.id=? AND p.chore_id=?", id, choreID).Scan(scanPlan(&plan)...); err != nil {
		return err
	}
	if window, ok := plan.Window(today); ok {
		end, _ := time.Parse(model.DateFormat, window.End)
		today = end.AddDate(0, 0, 1).Format(model.DateFormat)
	}
	result, err := s.db.ExecContext(ctx, `UPDATE family_task_plans SET retired_on=?
		WHERE id=? AND chore_id=? AND retired_on IS NULL`, today, id, choreID)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		return sql.ErrNoRows
	}
	return err
}

func (s *Store) FamilyTaskReviews(ctx context.Context) ([]model.FamilyTaskReview, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT a.id,c.title,a.work_date,a.window_start,a.status,a.photo_url,plan.mode,
		p.schedule_id,m.user_id,p.points,u.name,p.state
		FROM family_task_attempts a JOIN family_task_plans plan ON plan.id=a.plan_id JOIN chores c ON c.id=plan.chore_id
		JOIN family_task_participation p ON p.attempt_id=a.id JOIN family_task_members m ON m.schedule_id=p.schedule_id
		JOIN users u ON u.id=m.user_id
		WHERE a.id IN (SELECT id FROM family_task_attempts
			ORDER BY (status NOT IN ('waiting','approval')),id DESC LIMIT 100)
		ORDER BY (a.status NOT IN ('waiting','approval')),a.id DESC,u.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.FamilyTaskReview{}
	for rows.Next() {
		var a model.FamilyTaskReview
		var p model.FamilyTaskReviewMember
		if err := rows.Scan(&a.ID, &a.Title, &a.Date, &a.WindowStart, &a.Status, &a.PhotoURL, &a.Mode, &p.ScheduleID, &p.UserID, &p.Points, &p.Name, &p.State); err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].ID != a.ID {
			out = append(out, a)
		}
		out[len(out)-1].Members = append(out[len(out)-1].Members, p)
	}
	return out, rows.Err()
}

func (s *Store) IsFamilyTaskSchedule(ctx context.Context, id int64) (bool, error) {
	var found bool
	err := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM family_task_members WHERE schedule_id=?)", id).Scan(&found)
	return found, err
}

type projectedTask struct {
	plan model.FamilyTaskPlan
	row  model.ScheduledChore
}

func projectFamilyTasks(ctx context.Context, db FamilyTaskDB, user int64, dates []string, now time.Time, vacation VacationPlan) ([]model.ScheduledChore, error) {
	rows, err := db.QueryContext(ctx, `SELECT `+taskPlanColumns+`,m.schedule_id,m.points,
		c.title,c.description,c.category,c.icon,c.missed_penalty_value,c.estimated_minutes,
		c.requires_approval,c.requires_photo,c.photo_source,c.auto_complete,c.tts_audio_url
		FROM family_task_members m JOIN family_task_plans p ON p.id=m.plan_id JOIN chores c ON c.id=p.chore_id
		WHERE m.user_id=? ORDER BY c.category,c.title,p.id`, user)
	if err != nil {
		return nil, err
	}
	var tasks []projectedTask
	for rows.Next() {
		var t projectedTask
		r := &t.row
		if err := rows.Scan(append(scanPlan(&t.plan), &r.ScheduleID, &r.PointsValue, &r.Title, &r.Description, &r.Category, &r.Icon,
			&r.MissedPenaltyValue, &r.EstimatedMinutes, &r.RequiresApproval, &r.RequiresPhoto, &r.PhotoSource, &r.AutoComplete, &r.TTSAudioURL)...); err != nil {
			rows.Close()
			return nil, err
		}
		r.ChoreID = t.plan.ChoreID
		r.AssignmentType = t.plan.Mode
		tasks = append(tasks, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var result []model.ScheduledChore
	for _, date := range dates {
		for _, t := range tasks {
			w, ok := t.plan.Window(date)
			if !ok || !vacation.Active(t.plan.ChoreID, date) {
				continue
			}
			w = vacation.window(t.plan.ChoreID, w)
			r := t.row
			r.Date = date
			r.Available = date == now.Format(model.DateFormat)
			progress, excused, err := familyProgress(ctx, db, t.plan, r.ScheduleID, user, w, date)
			if err != nil {
				return nil, err
			}
			r.FamilyTask = &progress
			r.Backdated = progress.Backdated
			r.Completed = excused || progress.Done >= progress.Target
			if r.Completed {
				status := model.StatusApproved
				if excused {
					status = model.StatusExcused
				}
				r.CompletionStatus = &status
			}
			// Only the deadline day is eligible for the normal missed-task checker.
			if date != w.End || progress.AttemptID != 0 {
				r.MissedPenaltyValue = 0
			}
			result = append(result, r)
		}
	}
	return result, nil
}

func familyProgress(ctx context.Context, db FamilyTaskDB, p model.FamilyTaskPlan, schedule, user int64, w model.TaskWindow, date string) (model.FamilyTaskProgress, bool, error) {
	progress := model.FamilyTaskProgress{PlanID: p.ID, Start: w.Start, End: w.End, Target: p.Target, Joint: p.Mode == model.TaskJoint, Flexible: p.FirstDay != p.LastDay}
	scope := taskScope(p.Mode, user)
	var excused bool
	if err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM family_task_excuses WHERE schedule_id=? AND window_start=?)", schedule, w.Start).Scan(&excused); err != nil {
		return progress, false, err
	}
	var shared int
	err := db.QueryRowContext(ctx, `SELECT COALESCE(MAX(a.slot),0)+1,
		COALESCE(SUM(a.status='approved' AND a.work_date<=?),0),
		COALESCE(SUM(a.status='approved' AND a.work_date<=? AND EXISTS(
			SELECT 1 FROM family_task_participation m WHERE m.attempt_id=a.id AND m.schedule_id=? AND m.state='confirmed')),0),
		COALESCE(MAX(CASE WHEN a.status='approved' AND a.work_date<=? THEN a.id END),0),
		COALESCE(MAX(a.family_backdated AND a.work_date<=? AND a.status IN ('waiting','approval','approved')),0)
		FROM family_task_attempts a WHERE a.plan_id=? AND a.window_start=? AND a.scope=?`,
		date, date, schedule, date, date, p.ID, w.Start, scope).Scan(&progress.NextSlot, &shared, &progress.Done, &progress.LastAttemptID, &progress.Backdated)
	if err != nil {
		return progress, false, err
	}
	if p.Mode == model.TaskFirstCome {
		progress.Done = shared
	}
	// A parent's exclusion is an excuse for that participant's share of an
	// approved group attempt; it never becomes a paid completion.
	if p.Mode == model.TaskJoint && shared >= p.Target && progress.Done < p.Target {
		excused = true
	}
	err = db.QueryRowContext(ctx, `SELECT a.id,a.status,
		COUNT(m.schedule_id) FILTER (WHERE m.state='confirmed'),
		COUNT(m.schedule_id) FILTER (WHERE m.state!='excluded'),
		COALESCE(MAX(m.schedule_id=? AND m.state='waiting'),0),a.started_by=?
		FROM family_task_attempts a JOIN family_task_participation m ON m.attempt_id=a.id
		WHERE a.plan_id=? AND a.window_start=? AND a.scope=? AND a.work_date<=? AND a.status IN ('waiting','approval')
		GROUP BY a.id`, schedule, user, p.ID, w.Start, scope, date).
		Scan(&progress.AttemptID, &progress.Waiting, &progress.Confirmed, &progress.Participants, &progress.CanConfirm, &progress.CanCancel)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	if err == nil && progress.LastAttemptID != 0 {
		err = db.QueryRowContext(ctx, "SELECT started_by=? FROM family_task_attempts WHERE id=?", user, progress.LastAttemptID).Scan(&progress.CanUndo)
	}
	if err == nil {
		var target int
		err = db.QueryRowContext(ctx, `SELECT COALESCE(SUM(p.points),0),COALESCE(SUM(
			(SELECT SUM(pt.amount) FROM point_transactions pt WHERE pt.reason='chore_complete' AND pt.reference_id=p.completion_id)
		),0) FROM family_task_participation p JOIN chore_completions cc ON cc.id=p.completion_id
		WHERE p.schedule_id=? AND p.state='confirmed' AND cc.uncompleted_at IS NULL AND cc.completion_date=?`,
			schedule, date).Scan(&target, &progress.DayPoints)
		progress.HeldDayPoints = max(0, target-progress.DayPoints)
	}
	return progress, excused, err
}

func taskScope(mode string, user int64) int64 {
	if mode == model.TaskIndividual {
		return user
	}
	return 0
}
