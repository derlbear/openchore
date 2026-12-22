package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
)

const VacationSetting = "family_vacation"

var ErrVacationInactive = errors.New("task is inactive under the vacation schedule")

type VacationPeriod struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

type VacationPlan struct {
	Periods []VacationPeriod `json:"periods"`
	Rules   map[int64]string `json:"rules"`
}

func (v VacationPlan) Valid() bool {
	for _, p := range v.Periods {
		start, startErr := time.Parse(model.DateFormat, p.Start)
		end, endErr := time.Parse(model.DateFormat, p.End)
		if startErr != nil || endErr != nil || p.Start != start.Format(model.DateFormat) ||
			p.End != end.Format(model.DateFormat) || end.Before(start) {
			return false
		}
	}
	for chore, mode := range v.Rules {
		if chore <= 0 || (mode != "always" && mode != "regular" && mode != "vacation") {
			return false
		}
	}
	return true
}

func (v VacationPlan) Active(chore int64, date string) bool {
	mode := v.Rules[chore]
	if mode == "" || mode == "always" {
		return true
	}
	for _, period := range v.Periods {
		if period.Start <= date && date <= period.End {
			return mode == "vacation"
		}
	}
	return mode == "regular"
}

// Keep the window's identity while closing partially active windows on their
// last eligible day. Inactive days never add slots or start a new window.
func (v VacationPlan) window(chore int64, w model.TaskWindow) model.TaskWindow {
	if v.Active(chore, w.End) {
		return w
	}
	end, _ := time.Parse(model.DateFormat, w.End)
	for w.End >= w.Start && !v.Active(chore, w.End) {
		end = end.AddDate(0, 0, -1)
		w.End = end.Format(model.DateFormat)
	}
	return w
}

func readVacation(ctx context.Context, db FamilyTaskDB) (VacationPlan, error) {
	v := VacationPlan{Periods: []VacationPeriod{}, Rules: map[int64]string{}}
	var data string
	err := db.QueryRowContext(ctx, "SELECT value FROM app_settings WHERE key=?", VacationSetting).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return v, nil
	}
	if err != nil {
		return v, err
	}
	err = json.Unmarshal([]byte(data), &v)
	return v, err
}

func (s *Store) Vacation(ctx context.Context) (VacationPlan, error) {
	return readVacation(ctx, s.db)
}

func checkVacationCompletion(ctx context.Context, tx *sql.Tx, scheduleID int64, date string) error {
	v, err := readVacation(ctx, tx)
	if err != nil || len(v.Rules) == 0 {
		return err
	}
	var chore int64
	if err := tx.QueryRowContext(ctx, "SELECT chore_id FROM chore_schedules WHERE id=?", scheduleID).Scan(&chore); err != nil {
		return err
	}
	if !v.Active(chore, date) {
		return ErrVacationInactive
	}
	return nil
}
