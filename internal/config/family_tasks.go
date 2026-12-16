package config

import (
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
	"github.com/liftedkilt/openchore/internal/store"
)

func (m *merger) mergeFamilyPlan(path string, chore int64, c FamilyPlanConfig) error {
	now := time.Now()
	today := now.Format(model.DateFormat)
	effective := c.ActiveFrom
	if effective == "" {
		effective = today
	}
	if _, err := time.Parse(model.DateFormat, effective); err != nil {
		return fieldError(path+".active_from", "invalid_value")
	}
	p := model.FamilyTaskPlan{ChoreID: chore, Mode: c.Mode, Anchor: c.Anchor, Weeks: c.Weeks, FirstDay: c.FirstDay, LastDay: c.LastDay, Target: c.Target, ActiveFrom: effective}
	if p.Anchor == "" {
		p.Anchor = now.AddDate(0, 0, -((int(now.Weekday()) + 6) % 7)).Format(model.DateFormat)
	}
	if !m.idValid(c.ID) {
		return fieldError(path+".id", "invalid_value")
	}
	for i, member := range c.Members {
		field := itemPath(path+".members", i)
		if !m.idValid(member.AssignToID) || !nameValid(member.AssignTo) || member.Points < 0 || member.Points > 100000 {
			return fieldError(field, "invalid_value")
		}
		p.Members = append(p.Members, model.FamilyTaskMember{UserID: int64(i + 1), Points: member.Points})
	}
	if !p.Valid() {
		return fieldError(path, "invalid_value")
	}
	if !m.selected["chores"] || chore == 0 {
		return nil
	}
	for i, member := range c.Members {
		id, err := m.userID(member.AssignTo, member.AssignToID)
		if err != nil {
			return err
		}
		if id == 0 {
			m.conflict(itemPath(path+".members", i), "unknown_user")
			return nil
		}
		p.Members[i].UserID = id
	}
	if !p.Valid() {
		return fieldError(path+".members", "invalid_value")
	}
	plans, err := store.FamilyTaskPlans(m.ctx, m.db, chore)
	if err != nil {
		return err
	}
	var natural int64
	for _, old := range plans {
		if old.RetiredOn == "" && store.SameFamilyTaskPlan(old, p) {
			if natural != 0 {
				m.conflict(path, "ambiguous_match")
				return nil
			}
			natural = old.ID
		}
	}
	id, ok, err := m.locate("family_task_plans", path, c.ID, "id=?", natural)
	if err != nil || !ok {
		return err
	}
	status := "unchanged"
	if id == 0 {
		// An imported configuration must not create misses before it was active
		// on this installation.
		p.ActiveFrom = max(p.ActiveFrom, today)
		if err := store.InsertFamilyTaskPlan(m.ctx, m.db, &p); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		id, status = p.ID, "new"
	} else {
		idx := slices.IndexFunc(plans, func(p model.FamilyTaskPlan) bool { return p.ID == id })
		if idx < 0 || plans[idx].RetiredOn != "" {
			m.conflict(path, "protected_schedule")
			return nil
		}
		old := plans[idx]
		if m.mode != ModeAdd && (!store.SameFamilyTaskPlan(old, p) || old.Target != p.Target || !sameMemberPoints(old, p)) {
			var hasHistory bool
			if err := m.db.QueryRowContext(m.ctx, `SELECT EXISTS(SELECT 1 FROM family_task_attempts WHERE plan_id=?)
				OR EXISTS(SELECT 1 FROM family_task_excuses e JOIN family_task_members m ON m.schedule_id=e.schedule_id WHERE m.plan_id=?)`,
				id, id).Scan(&hasHistory); err != nil {
				return err
			}
			sameMembers := len(old.Members) == len(p.Members)
			for _, member := range p.Members {
				sameMembers = sameMembers && slices.ContainsFunc(old.Members, func(o model.FamilyTaskMember) bool { return o.UserID == member.UserID })
			}
			if hasHistory || !sameMembers {
				m.conflict(path, "protected_schedule")
				return nil
			}
			if _, err := m.db.ExecContext(m.ctx, `UPDATE family_task_plans SET mode=?,anchor=?,weeks=?,first_day=?,last_day=?,target=? WHERE id=?`,
				p.Mode, p.Anchor, p.Weeks, p.FirstDay, p.LastDay, p.Target, id); err != nil {
				return err
			}
			for _, member := range p.Members {
				if _, err := m.db.ExecContext(m.ctx, "UPDATE family_task_members SET points=? WHERE plan_id=? AND user_id=?", member.Points, id, member.UserID); err != nil {
					return err
				}
			}
			status = "changed"
		}
	}
	m.claimed["family_task_plans:"+strconv.FormatInt(id, 10)] = true
	if c.ID > 0 && m.cfg.Origin != m.local {
		if _, err := m.db.ExecContext(m.ctx, `INSERT INTO family_config_bindings(origin,kind,source_id,local_id) VALUES(?,'family_task_plans',?,?)
			ON CONFLICT(origin,kind,source_id) DO NOTHING`, m.cfg.Origin, c.ID, id); err != nil {
			return err
		}
	}
	m.report(path, status, "")
	return nil
}

func sameMemberPoints(a, b model.FamilyTaskPlan) bool {
	for _, m := range a.Members {
		if !slices.ContainsFunc(b.Members, func(n model.FamilyTaskMember) bool { return m.UserID == n.UserID && m.Points == n.Points }) {
			return false
		}
	}
	return true
}
