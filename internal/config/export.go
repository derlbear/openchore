package config

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"

	"gopkg.in/yaml.v3"

	"github.com/liftedkilt/openchore/internal/model"
	"github.com/liftedkilt/openchore/internal/store"
)

// Export reads the chosen sections from a single SQLite snapshot.
func Export(ctx context.Context, s *store.Store, selection []string) (*Config, error) {
	wanted, err := selectedSections(selection)
	if err != nil {
		return nil, err
	}
	db, err := s.ConfigConnection(ctx)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, "BEGIN"); err != nil {
		return nil, err
	}
	defer rollback(ctx, db)
	e := exporter{ctx: ctx, db: db, cfg: &Config{}, names: map[int64]string{}, selected: wanted}
	if err := db.QueryRowContext(ctx, "SELECT id FROM family_config_origin WHERE singleton=1").Scan(&e.cfg.Origin); err != nil {
		return nil, err
	}
	for _, read := range []func() error{e.users, e.chores, e.rewards, e.streaks, e.settings} {
		if err := read(); err != nil {
			return nil, err
		}
	}
	return e.cfg, nil
}

type exporter struct {
	ctx      context.Context
	db       *sql.Conn
	cfg      *Config
	names    map[int64]string
	selected map[string]bool
}

func (e exporter) each(query string, scan func(*sql.Rows) error, args ...any) error {
	rows, err := e.db.QueryContext(e.ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (e exporter) users() error {
	if !e.selected["users"] && !e.selected["chores"] && !e.selected["rewards"] && !e.selected["farm"] {
		return nil
	}
	return e.each(`SELECT id,name,role,COALESCE(age,0),theme,color,avatar_url,paused,admin_only FROM users ORDER BY id`, func(rows *sql.Rows) error {
		var u UserConfig
		if err := rows.Scan(&u.ID, &u.Name, &u.Role, &u.Age, &u.Theme, &u.Color, &u.Avatar, &u.Paused, &u.AdminOnly); err != nil {
			return err
		}
		e.names[u.ID] = u.Name
		if e.selected["users"] {
			e.cfg.Users = append(e.cfg.Users, u)
		}
		return nil
	})
}

func (e exporter) chores() error {
	if !e.selected["chores"] {
		return nil
	}
	if err := e.each(`SELECT id,title,description,icon,category,points_value,missed_penalty_value,estimated_minutes,
		requires_approval,requires_photo,auto_complete,photo_source,CASE WHEN source='self' THEN created_by ELSE 0 END
		FROM chores ORDER BY id`, func(rows *sql.Rows) error {
		var c ChoreConfig
		if err := rows.Scan(&c.ID, &c.Title, &c.Description, &c.Icon, &c.Category, &c.Points, &c.MissedPenalty, &c.EstimatedMinutes,
			&c.RequiresApproval, &c.RequiresPhoto, &c.AutoComplete, &c.PhotoSource, &c.OwnerID); err != nil {
			return err
		}
		c.Owner = e.names[c.OwnerID]
		e.cfg.Chores = append(e.cfg.Chores, c)
		return nil
	}); err != nil {
		return err
	}
	for i := range e.cfg.Chores {
		c := &e.cfg.Chores[i]
		if err := e.schedules(c); err != nil {
			return fmt.Errorf("exporting schedules: %w", err)
		}
		plans, err := store.FamilyTaskPlans(e.ctx, e.db, c.ID)
		if err != nil {
			return err
		}
		for _, p := range plans {
			if p.RetiredOn != "" {
				continue
			}
			item := FamilyPlanConfig{ID: p.ID, Mode: p.Mode, Anchor: p.Anchor, Weeks: p.Weeks, FirstDay: p.FirstDay, LastDay: p.LastDay, Target: p.Target, ActiveFrom: p.ActiveFrom}
			for _, m := range p.Members {
				item.Members = append(item.Members, FamilyMemberConfig{AssignTo: e.names[m.UserID], AssignToID: m.UserID, Points: m.Points})
			}
			c.FamilyPlans = append(c.FamilyPlans, item)
		}
	}
	return nil
}

func (e exporter) schedules(c *ChoreConfig) error {
	type weeklyGroup struct {
		index int
		days  []int
	}
	groups := map[string]*weeklyGroup{}
	err := e.each(`SELECT id,assigned_to,assignment_type,COALESCE(fcfs_group_id,''),day_of_week,
		COALESCE(CAST(specific_date AS TEXT),''),COALESCE(available_at,''),COALESCE(due_by,''),
		expiry_penalty,expiry_penalty_value,points_multiplier,COALESCE(CAST(start_date AS TEXT),''),
		COALESCE(CAST(end_date AS TEXT),''),recurrence_interval,COALESCE(CAST(recurrence_start AS TEXT),'')
		FROM chore_schedules WHERE chore_id=? AND id NOT IN (SELECT schedule_id FROM family_task_members)
		ORDER BY day_of_week,id`, func(rows *sql.Rows) error {
		var sc ScheduleConfig
		var day *int
		if err := rows.Scan(&sc.ID, &sc.AssignToID, &sc.AssignmentType, &sc.FCFSGroup, &day, &sc.SpecificDate,
			&sc.AvailableAt, &sc.DueBy, &sc.Expiry, &sc.ExpiryPoints, &sc.PointsMultiplier,
			&sc.StartDate, &sc.EndDate, &sc.RecurrenceInterval, &sc.RecurrenceStart); err != nil {
			return err
		}
		sc.AssignTo = e.names[sc.AssignToID]
		if day != nil && sc.SpecificDate == "" && sc.RecurrenceInterval == nil && sc.FCFSGroup == "" {
			id := sc.ID
			sc.ID = 0
			key, err := json.Marshal(sc)
			if err != nil {
				return err
			}
			group := groups[string(key)]
			if group == nil || slices.Contains(group.days, *day) {
				group = &weeklyGroup{index: len(c.Schedules)}
				groups[string(key)] = group
				c.Schedules = append(c.Schedules, sc)
			}
			group.days = append(group.days, *day)
			entry := &c.Schedules[group.index]
			entry.Days = CollapseDays(group.days)
			entry.IDs = append(entry.IDs, id)
		} else {
			if day != nil {
				sc.Days = []string{intToDayName[*day]}
			}
			c.Schedules = append(c.Schedules, sc)
		}
		return nil
	}, c.ID)
	for i := range c.Schedules {
		sc := &c.Schedules[i]
		if len(sc.IDs) == 1 {
			sc.ID, sc.IDs = sc.IDs[0], nil
		}
	}
	return err
}

func (e exporter) rewards() error {
	if !e.selected["rewards"] && !e.selected["farm"] {
		return nil
	}
	if err := e.each(`SELECT id,name,description,icon,cost,stock,active,shareable,pet_action,pet_item FROM rewards ORDER BY id`, func(rows *sql.Rows) error {
		var r RewardConfig
		var stock *int
		if err := rows.Scan(&r.ID, &r.Name, &r.Description, &r.Icon, &r.Cost, &stock, &r.Active, &r.Shareable, &r.PetAction, &r.PetItem); err != nil {
			return err
		}
		if (r.PetAction == "" && !e.selected["rewards"]) || (r.PetAction != "" && !e.selected["farm"]) {
			return nil
		}
		r.exportedStock, r.unlimitedStock = true, stock == nil
		if stock != nil {
			r.Stock = *stock
		}
		e.cfg.Rewards = append(e.cfg.Rewards, r)
		return nil
	}); err != nil {
		return err
	}
	for i := range e.cfg.Rewards {
		r := &e.cfg.Rewards[i]
		var mask, day, week int
		err := e.db.QueryRowContext(e.ctx, "SELECT weekday_mask,max_per_day,max_per_week FROM family_reward_limits WHERE reward_id=?", r.ID).Scan(&mask, &day, &week)
		if err != nil && err != sql.ErrNoRows {
			return err
		}
		var days []int
		for d := range 7 {
			if mask&(1<<d) != 0 {
				days = append(days, d)
			}
		}
		r.Limits = &RewardLimitsConfig{AllowedDays: CollapseDays(days), MaxPerDay: &day, MaxPerWeek: &week}
		if err := e.each("SELECT user_id,custom_cost FROM reward_assignments WHERE reward_id=? ORDER BY user_id", func(rows *sql.Rows) error {
			var a RewardAssignmentConfig
			if err := rows.Scan(&a.AssignToID, &a.Cost); err != nil {
				return err
			}
			a.AssignTo = e.names[a.AssignToID]
			r.Assignments = append(r.Assignments, a)
			return nil
		}, r.ID); err != nil {
			return err
		}
	}
	return nil
}

func (e exporter) streaks() error {
	if !e.selected["streak_rewards"] {
		return nil
	}
	return e.each("SELECT id,streak_days,bonus_points,label FROM streak_rewards ORDER BY streak_days", func(rows *sql.Rows) error {
		var r StreakRewardConfig
		if err := rows.Scan(&r.ID, &r.Days, &r.BonusPoints, &r.Label); err != nil {
			return err
		}
		e.cfg.StreakRewards = append(e.cfg.StreakRewards, r)
		return nil
	})
}

func (e exporter) settings() error {
	if !e.selected["settings"] && !e.selected["farm"] {
		return nil
	}
	e.cfg.Settings = map[string]string{}
	var on bool
	var mode, legacyMode string
	var deaths int
	idle, color, backdate := 300, "auto", store.DefaultBackdateDays
	tablet := TabletConfig{IdleSeconds: &idle, ColorMode: &color, BackdateDays: &backdate}
	if err := e.each("SELECT key,value FROM app_settings", func(rows *sql.Rows) error {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return err
		}
		switch key {
		case store.SettingPetsEnabled:
			on = value == "true"
		case model.SettingPetMode:
			mode = value
		case model.SettingPetAchievements:
			legacyMode = value
		case store.SettingPetDeathDays:
			deaths = store.ParsePetDeathDays(value)
		case TabletSetting:
			if e.selected["settings"] {
				return json.Unmarshal([]byte(value), &tablet)
			}
		default:
			if e.selected["settings"] && slices.Contains(safeSettings, key) && validSetting(key, value) {
				e.cfg.Settings[key] = value
			}
		}
		return nil
	}); err != nil {
		return err
	}
	if e.selected["farm"] {
		if mode == "" {
			mode = model.PetModeClassic
			if legacyMode == "true" {
				mode = model.PetModeProgress
			}
		}
		e.cfg.Farm = &FarmConfig{Enabled: &on, Mode: &mode, DeathDays: &deaths}
	}
	if e.selected["settings"] {
		e.cfg.FamilyTablet = &tablet
	}
	return nil
}

// Marshal serializes a Config to YAML.
func Marshal(cfg *Config) ([]byte, error) { return yaml.Marshal(cfg) }

func (r RewardConfig) MarshalYAML() (any, error) {
	type reward RewardConfig
	if !r.exportedStock || (r.Stock != 0 && !r.unlimitedStock) {
		return reward(r), nil
	}
	var node yaml.Node
	if err := node.Encode(reward(r)); err != nil {
		return nil, err
	}
	tag, value := "!!int", strconv.Itoa(r.Stock)
	if r.unlimitedStock {
		tag, value = "!!null", "null"
	}
	node.Content = append(node.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "stock"},
		&yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: value})
	return &node, nil
}
