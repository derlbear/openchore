package config

import (
	"database/sql"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
	"gopkg.in/yaml.v3"

	"github.com/liftedkilt/openchore/internal/model"
)

func nameValid(s string) bool {
	return s != "" && s == strings.TrimSpace(s) && utf8.RuneCountInString(s) <= 255
}

func (m *merger) idValid(id int64) bool { return id >= 0 && (id == 0 || m.cfg.Origin != "") }

func (m *merger) mergeUsers() error {
	for i, u := range m.cfg.Users {
		path := itemPath("users", i)
		n := nodeItem(m.cfg.node("users"), i)
		theme, validTheme := normalizeTheme(u.Theme)
		switch {
		case !m.idValid(u.ID):
			return fieldError(path+".id", "invalid_value")
		case !nameValid(u.Name):
			return fieldError(path+".name", "invalid_value")
		case u.Role != "" && u.Role != model.RoleAdmin && u.Role != model.RoleChild:
			return fieldError(path+".role", "invalid_value")
		case !validTheme:
			return fieldError(path+".theme", "unknown_theme")
		case u.Color != "" && !model.ValidPersonColor(u.Color):
			return fieldError(path+".color", "unknown_color")
		case u.Age < 0 || u.Age > 150:
			return fieldError(path+".age", "invalid_value")
		case u.Pin != "" && !validPin(u.Pin):
			return fieldError(path+".pin", "invalid_pin")
		}
		if !m.selected["users"] {
			continue
		}
		id, ok, err := m.locate("users", path, u.ID, "name=? COLLATE NOCASE", u.Name)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		values := columns{"name": u.Name}
		withOptional(values, n, "theme", "theme", theme)
		withOptional(values, n, "color", "color", u.Color)
		withOptional(values, n, "avatar", "avatar_url", u.Avatar)
		var age any
		if u.Age > 0 {
			age = int64(u.Age)
		}
		withOptional(values, n, "age", "age", age)
		if u.Paused != nil {
			values["paused"] = flag(*u.Paused)
		}
		role := u.Role
		defaults := columns{}
		if id == 0 {
			if u.Role != "" {
				defaults["role"] = u.Role
			}
			if u.Color == "" {
				colors, err := m.userColors()
				if err != nil {
					return err
				}
				values["color"] = model.NextPersonColor(colors)
			}
			if u.Pin != "" && !m.preview {
				hash, err := bcrypt.GenerateFromPassword([]byte(u.Pin), bcrypt.DefaultCost)
				if err != nil {
					return fieldError(path+".pin", "invalid_pin")
				}
				defaults["pin_hash"], defaults["pin_length"] = string(hash), len(u.Pin)
			}
		} else if m.mode != ModeAdd {
			if err := m.db.QueryRowContext(m.ctx, "SELECT role FROM users WHERE id=?", id).Scan(&role); err != nil {
				return err
			}
			if u.Role != "" && role != u.Role {
				m.conflict(path+".role", "protected_role")
				continue
			}
		}
		if u.AdminOnly != nil && (id == 0 || m.mode != ModeAdd) {
			if *u.AdminOnly && role != model.RoleAdmin {
				return fieldError(path+".admin_only", "invalid_value")
			}
			values["admin_only"] = flag(*u.AdminOnly)
		}
		if _, err := m.entity("users", path, id, u.ID, values, defaults); err != nil {
			return err
		}
	}
	return nil
}

func (m *merger) userColors() ([]string, error) {
	rows, err := m.db.QueryContext(m.ctx, "SELECT color FROM users WHERE color <> ''")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var colors []string
	for rows.Next() {
		var color string
		if err := rows.Scan(&color); err != nil {
			return nil, err
		}
		colors = append(colors, color)
	}
	return colors, rows.Err()
}

func (m *merger) mergeChores() error {
	for i, c := range m.cfg.Chores {
		path, n := itemPath("chores", i), nodeItem(m.cfg.node("chores"), i)
		switch {
		case !m.idValid(c.ID):
			return fieldError(path+".id", "invalid_value")
		case !nameValid(c.Title):
			return fieldError(path+".title", "invalid_value")
		case (c.Owner != "" && !nameValid(c.Owner)) || (c.Owner == "" && c.OwnerID != 0):
			return fieldError(path+".owner", "invalid_value")
		case !m.idValid(c.OwnerID):
			return fieldError(path+".owner_id", "invalid_value")
		case c.Owner != "" && (c.Category != model.CategoryOptional || c.Points != 0 || c.MissedPenalty != 0 ||
			c.RequiresApproval || c.RequiresPhoto || c.AutoComplete):
			return fieldError(path+".owner", "invalid_value")
		case c.Category != "" && !model.ValidCategory(c.Category):
			return fieldError(path+".category", "invalid_value")
		case c.Points < 0:
			return fieldError(path+".points", "invalid_value")
		case c.MissedPenalty < 0:
			return fieldError(path+".missed_penalty", "invalid_value")
		case c.EstimatedMinutes != nil && *c.EstimatedMinutes < 0:
			return fieldError(path+".estimated_minutes", "invalid_value")
		case !slices.Contains([]string{"", model.PhotoSourceChild, model.PhotoSourceExternal, model.PhotoSourceBoth}, c.PhotoSource):
			return fieldError(path+".photo_source", "invalid_value")
		}
		var choreID int64
		var owner int64
		if m.selected["chores"] {
			var err error
			if c.Owner != "" {
				owner, err = m.userID(c.Owner, c.OwnerID)
				if err != nil {
					return err
				}
				if owner == 0 {
					m.conflict(path+".owner", "unknown_user")
				}
			}
			var id int64
			var ok bool
			switch {
			case c.Owner == "":
				id, ok, err = m.locate("chores", path, c.ID, "title=? COLLATE NOCASE AND source<>?", c.Title, model.ChoreSourceSelf)
			case owner != 0:
				id, ok, err = m.locate("chores", path, c.ID, "title=? COLLATE NOCASE AND source=? AND created_by=?", c.Title, model.ChoreSourceSelf, owner)
			}
			if err != nil {
				return err
			}
			if ok {
				values := columns{"title": c.Title}
				withOptional(values, n, "description", "description", c.Description)
				withOptional(values, n, "icon", "icon", c.Icon)
				withOptional(values, n, "points", "points_value", int64(c.Points))
				withOptional(values, n, "missed_penalty", "missed_penalty_value", int64(c.MissedPenalty))
				withOptional(values, n, "estimated_minutes", "estimated_minutes", optionalInt(c.EstimatedMinutes))
				withOptional(values, n, "requires_approval", "requires_approval", flag(c.RequiresApproval))
				withOptional(values, n, "requires_photo", "requires_photo", flag(c.RequiresPhoto))
				withOptional(values, n, "auto_complete", "auto_complete", flag(c.AutoComplete))
				if c.Category != "" {
					values["category"] = c.Category
				}
				if c.PhotoSource != "" {
					values["photo_source"] = c.PhotoSource
				}
				defaults := columns{"created_by": m.adminID}
				if owner != 0 {
					defaults["source"], defaults["created_by"] = model.ChoreSourceSelf, owner
				}
				if id == 0 && owner == 0 && m.adminID == 0 {
					return fieldError(path, "admin_required")
				}
				if id != 0 {
					var existingOwner int64
					if err := m.db.QueryRowContext(m.ctx, "SELECT CASE WHEN source=? THEN created_by ELSE 0 END FROM chores WHERE id=?", model.ChoreSourceSelf, id).Scan(&existingOwner); err != nil {
						return err
					}
					if owner != existingOwner {
						m.conflict(path+".owner", "protected_owner")
						continue
					}
				}
				choreID, err = m.entity("chores", path, id, c.ID, values, defaults)
				if err != nil {
					return err
				}
			}
		}
		for j, sc := range c.Schedules {
			if err := m.mergeSchedule(itemPath(path+".schedules", j), nodeItem(nodeField(n, "schedules"), j), choreID, owner, sc); err != nil {
				return err
			}
		}
		for j, plan := range c.FamilyPlans {
			if err := m.mergeFamilyPlan(itemPath(path+".family_plans", j), choreID, plan); err != nil {
				return err
			}
		}
	}
	return nil
}

func validDays(input []string) ([]int, bool) {
	for _, day := range input {
		if len(ExpandDays([]string{day})) == 0 {
			return nil, false
		}
	}
	days := ExpandDays(input)
	slices.Sort(days)
	return slices.Compact(days), true
}

func (m *merger) mergeSchedule(path string, n *yaml.Node, chore, owner int64, sc ScheduleConfig) error {
	days, valid := validDays(sc.Days)
	if !valid {
		return fieldError(path+".days", "invalid_value")
	}
	if len(days) == 0 {
		days = []int{-1}
	}
	if !m.idValid(sc.ID) || (sc.ID > 0 && (len(days) != 1 || len(sc.IDs) > 0)) ||
		(len(sc.IDs) != 0 && len(sc.IDs) != len(days)) {
		return fieldError(path+".id", "invalid_value")
	}
	for _, id := range sc.IDs {
		if id <= 0 || !m.idValid(id) {
			return fieldError(path+".ids", "invalid_value")
		}
	}
	if !nameValid(sc.AssignTo) {
		return fieldError(path+".assign_to", "invalid_value")
	}
	if !m.idValid(sc.AssignToID) {
		return fieldError(path+".assign_to_id", "invalid_value")
	}
	kind := sc.AssignmentType
	if kind == "" {
		kind = "individual"
	}
	if !slices.Contains([]string{"individual", "family", "fcfs"}, kind) ||
		(sc.FCFSGroup != "" && (kind != "fcfs" || !nameValid(sc.FCFSGroup))) {
		return fieldError(path+".assignment_type", "invalid_value")
	}
	if !slices.Contains([]string{"", model.ExpiryBlock, model.ExpiryNoPoints, model.ExpiryPenalty}, sc.Expiry) {
		return fieldError(path+".expiry", "invalid_value")
	}
	if sc.ExpiryPoints < 0 || (sc.Expiry == model.ExpiryPenalty && nodeField(n, "expiry_points") != nil && sc.ExpiryPoints == 0) {
		return fieldError(path+".expiry_points", "invalid_value")
	}
	if sc.PointsMultiplier < 0 || math.IsNaN(sc.PointsMultiplier) || math.IsInf(sc.PointsMultiplier, 0) {
		return fieldError(path+".points_multiplier", "invalid_value")
	}
	for _, field := range []struct{ name, value, layout string }{
		{"specific_date", sc.SpecificDate, model.DateFormat}, {"start_date", sc.StartDate, model.DateFormat},
		{"end_date", sc.EndDate, model.DateFormat}, {"recurrence_start", sc.RecurrenceStart, model.DateFormat},
		{"available_at", sc.AvailableAt, "15:04"}, {"due_by", sc.DueBy, "15:04"},
	} {
		if field.value != "" {
			parsed, err := time.Parse(field.layout, field.value)
			if err != nil || parsed.Format(field.layout) != field.value {
				return fieldError(path+"."+field.name, "invalid_value")
			}
		}
	}
	if sc.StartDate != "" && sc.EndDate != "" && sc.StartDate > sc.EndDate {
		return fieldError(path+".end_date", "invalid_value")
	}
	if sc.RecurrenceInterval != nil && *sc.RecurrenceInterval < 1 {
		return fieldError(path+".recurrence_interval", "invalid_value")
	}
	if sc.ID == 0 && len(sc.IDs) == 0 && days[0] == -1 && sc.SpecificDate == "" && sc.RecurrenceInterval == nil {
		return fieldError(path+".days", "missing_schedule_date")
	}
	if !m.selected["chores"] || chore == 0 {
		return nil
	}
	user, err := m.userID(sc.AssignTo, sc.AssignToID)
	if err != nil {
		return err
	}
	if user == 0 {
		m.conflict(path+".assign_to", "unknown_user")
		return nil
	}
	if owner != 0 && (owner != user || kind != "individual") {
		m.conflict(path+".assign_to", "protected_schedule")
		return nil
	}
	for i, d := range days {
		var day any
		if d >= 0 {
			day = int64(d)
		}
		sourceID := sc.ID
		if len(sc.IDs) > 0 {
			sourceID = sc.IDs[i]
		}
		rowPath := path
		if len(days) > 1 {
			rowPath += "." + intToDayName[d]
		}
		if err := m.scheduleRow(rowPath, n, sc, kind, chore, user, day, sourceID); err != nil {
			return err
		}
	}
	return nil
}

func (m *merger) scheduleRow(path string, n *yaml.Node, sc ScheduleConfig, kind string, chore, user int64, day any, sourceID int64) error {
	date, start := optionalText(sc.SpecificDate), optionalText(sc.RecurrenceStart)
	natural := `chore_id=? AND assigned_to=? AND assignment_type=? AND day_of_week IS ?
		AND specific_date IS ? AND recurrence_interval IS ? AND recurrence_start IS ?`
	args := []any{chore, user, kind, day, date, optionalInt(sc.RecurrenceInterval), start}
	var count int
	var first int64
	if err := m.db.QueryRowContext(m.ctx, "SELECT COUNT(*),COALESCE(MIN(id),0) FROM chore_schedules WHERE "+natural, args...).Scan(&count, &first); err != nil {
		return err
	}
	if count > 1 || (first != 0 && m.claimed[fmt.Sprintf("chore_schedules:%d", first)]) {
		// A fully described time slot distinguishes otherwise identical days.
		// An underspecified legacy slot still reports an ambiguous match.
		if nodeField(n, "available_at") != nil || nodeField(n, "due_by") != nil ||
			nodeField(n, "start_date") != nil || nodeField(n, "end_date") != nil {
			natural += " AND available_at IS ? AND due_by IS ? AND start_date IS ? AND end_date IS ?"
			args = append(args, optionalText(sc.AvailableAt), optionalText(sc.DueBy), optionalText(sc.StartDate), optionalText(sc.EndDate))
		}
	}
	id, ok, err := m.locate("chore_schedules", path, sourceID, natural, args...)
	if err != nil || !ok {
		return err
	}
	expiry := model.ExpiryBlock
	var expiryPoints int
	var oldDay, oldInterval sql.NullInt64
	var oldDate, oldRecurrenceStart string
	if id > 0 {
		var oldChore, oldUser int64
		var oldKind, oldGroup string
		if err := m.db.QueryRowContext(m.ctx, `SELECT chore_id,assigned_to,assignment_type,COALESCE(fcfs_group_id,''),
			expiry_penalty,expiry_penalty_value,day_of_week,COALESCE(CAST(specific_date AS TEXT),''),
			recurrence_interval,COALESCE(CAST(recurrence_start AS TEXT),'') FROM chore_schedules WHERE id=?`, id).
			Scan(&oldChore, &oldUser, &oldKind, &oldGroup, &expiry, &expiryPoints, &oldDay, &oldDate, &oldInterval, &oldRecurrenceStart); err != nil {
			return err
		}
		if oldChore != chore || oldUser != user || (nodeField(n, "assignment_type") != nil && oldKind != kind) ||
			(nodeField(n, "fcfs_group") != nil && oldGroup != sc.FCFSGroup) {
			m.conflict(path, "protected_schedule")
			return nil
		}
	} else {
		if sc.FCFSGroup != "" {
			var reused bool
			if err := m.db.QueryRowContext(m.ctx, "SELECT EXISTS(SELECT 1 FROM chore_schedules WHERE fcfs_group_id=? AND chore_id<>?)", sc.FCFSGroup, chore).Scan(&reused); err != nil {
				return err
			}
			if reused {
				m.conflict(path+".fcfs_group", "ambiguous_match")
				return nil
			}
		}
	}
	values := columns{}
	withOptional(values, n, "available_at", "available_at", optionalText(sc.AvailableAt))
	withOptional(values, n, "due_by", "due_by", optionalText(sc.DueBy))
	withOptional(values, n, "start_date", "start_date", optionalText(sc.StartDate))
	withOptional(values, n, "end_date", "end_date", optionalText(sc.EndDate))
	withOptional(values, n, "specific_date", "specific_date", date)
	withOptional(values, n, "recurrence_start", "recurrence_start", start)
	withOptional(values, n, "recurrence_interval", "recurrence_interval", optionalInt(sc.RecurrenceInterval))
	withOptional(values, n, "expiry_points", "expiry_penalty_value", int64(sc.ExpiryPoints))
	withOptional(values, n, "days", "day_of_week", day)
	if sc.Expiry != "" {
		values["expiry_penalty"] = sc.Expiry
	}
	if sc.PointsMultiplier > 0 {
		values["points_multiplier"] = sc.PointsMultiplier
	}
	if id == 0 || m.mode != ModeAdd {
		if sc.Expiry != "" {
			expiry = sc.Expiry
		}
		if nodeField(n, "expiry_points") != nil {
			expiryPoints = sc.ExpiryPoints
		}
		if expiry == model.ExpiryPenalty && expiryPoints <= 0 {
			return fieldError(path+".expiry_points", "invalid_value")
		}
		if nodeField(n, "days") != nil {
			oldDay.Valid = day != nil
		}
		if nodeField(n, "specific_date") != nil {
			oldDate = sc.SpecificDate
		}
		if nodeField(n, "recurrence_interval") != nil {
			oldInterval.Valid = sc.RecurrenceInterval != nil
		}
		if nodeField(n, "recurrence_start") != nil {
			oldRecurrenceStart = sc.RecurrenceStart
		}
		if !oldDay.Valid && oldDate == "" && !oldInterval.Valid {
			return fieldError(path+".days", "missing_schedule_date")
		}
		if oldInterval.Valid && oldRecurrenceStart == "" {
			return fieldError(path+".recurrence_start", "invalid_value")
		}
	}
	defaults := columns{"chore_id": chore, "assigned_to": user, "assignment_type": kind, "fcfs_group_id": optionalText(sc.FCFSGroup)}
	if _, err := m.entity("chore_schedules", path, id, sourceID, values, defaults); err != nil {
		return err
	}
	return nil
}

func (m *merger) mergeStreaks() error {
	for i, sr := range m.cfg.StreakRewards {
		path, n := itemPath("streak_rewards", i), nodeItem(m.cfg.node("streak_rewards"), i)
		if !m.idValid(sr.ID) || sr.Days <= 0 || sr.BonusPoints < 0 {
			return fieldError(path, "invalid_value")
		}
		if !m.selected["streak_rewards"] {
			continue
		}
		id, ok, err := m.locate("streak_rewards", path, sr.ID, "streak_days=?", sr.Days)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		values := columns{"streak_days": int64(sr.Days)}
		withOptional(values, n, "bonus_points", "bonus_points", int64(sr.BonusPoints))
		withOptional(values, n, "label", "label", sr.Label)
		if _, err := m.entity("streak_rewards", path, id, sr.ID, values, columns{"bonus_points": 0}); err != nil {
			return fmt.Errorf("saving milestone: %w", err)
		}
	}
	return nil
}
