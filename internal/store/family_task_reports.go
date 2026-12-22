package store

import (
	"context"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
)

type familyMiss struct {
	user  int64
	name  string
	chore model.ScheduledChore
}

// Misses have no completion row. Count the unfulfilled quota only at the
// window's deadline, excluding windows still awaiting a decision.
func (s *Store) familyMisses(ctx context.Context, start, end string) ([]familyMiss, error) {
	now := time.Now()
	today := now.Format(model.DateFormat)
	first, err := time.Parse(model.DateFormat, start)
	if err != nil {
		return nil, err
	}
	var earliest string
	err = s.db.QueryRowContext(ctx, "SELECT COALESCE(MIN(active_from),?) FROM family_task_plans", today).Scan(&earliest)
	if err != nil {
		return nil, err
	}
	if start < earliest {
		first, _ = time.Parse(model.DateFormat, earliest)
	}
	var dates []string
	for at := first; ; at = at.AddDate(0, 0, 1) {
		date := at.Format(model.DateFormat)
		if date > end || date >= today {
			break
		}
		dates = append(dates, date)
	}
	if len(dates) == 0 {
		return nil, nil
	}
	users, err := s.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	var out []familyMiss
	vacation, err := s.Vacation(ctx)
	if err != nil {
		return nil, err
	}
	for _, user := range users {
		if user.AdminOnly {
			continue
		}
		active, err := participationDates(ctx, s.db, user.ID, dates)
		if err != nil {
			return nil, err
		}
		chores, err := projectFamilyTasks(ctx, s.db, user.ID, active, now, vacation)
		if err != nil {
			return nil, err
		}
		for _, c := range chores {
			if model.CountsTowardDay(c.Category) && c.Date == c.FamilyTask.End && !c.Completed && c.FamilyTask.AttemptID == 0 {
				out = append(out, familyMiss{user.ID, user.Name, c})
			}
		}
	}
	return out, nil
}
