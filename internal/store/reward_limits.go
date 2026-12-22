package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
)

type RewardUnavailableError struct{ Next time.Time }

func (*RewardUnavailableError) Error() string { return "reward is not available right now" }

func (s *Store) GetRewardLimits(ctx context.Context, rewardID int64) (*model.RewardLimits, error) {
	return rewardLimits(ctx, s.db, rewardID)
}

func rewardLimits(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, rewardID int64) (*model.RewardLimits, error) {
	var l model.RewardLimits
	err := q.QueryRowContext(ctx, `SELECT weekday_mask, max_per_day, max_per_week FROM family_reward_limits WHERE reward_id = ?`, rewardID).
		Scan(&l.WeekdayMask, &l.MaxPerDay, &l.MaxPerWeek)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &l, err
}

func saveRewardLimits(ctx context.Context, tx *sql.Tx, rewardID int64, limits model.RewardLimits) error {
	if (limits == model.RewardLimits{}) {
		_, err := tx.ExecContext(ctx, `DELETE FROM family_reward_limits WHERE reward_id = ?`, rewardID)
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO family_reward_limits (reward_id, weekday_mask, max_per_day, max_per_week)
		VALUES (?, ?, ?, ?) ON CONFLICT(reward_id) DO UPDATE SET
		weekday_mask = excluded.weekday_mask, max_per_day = excluded.max_per_day, max_per_week = excluded.max_per_week`,
		rewardID, limits.WeekdayMask, limits.MaxPerDay, limits.MaxPerWeek)
	return err
}

func (s *Store) RewardAvailableAt(ctx context.Context, rewardID, userID int64, limits *model.RewardLimits, now time.Time, otherUsers ...int64) (*time.Time, error) {
	return rewardAvailableFor(ctx, s.db, rewardID, limits, now, append([]int64{userID}, otherUsers...))
}

type rewardQuery interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func rewardAvailableFor(ctx context.Context, q rewardQuery, rewardID int64, limits *model.RewardLimits, now time.Time, users []int64) (*time.Time, error) {
	if limits == nil {
		return nil, nil
	}
	var latest *time.Time
	for _, userID := range users {
		next, err := rewardAvailableAt(ctx, q, rewardID, userID, limits, now)
		if err != nil {
			return nil, err
		}
		if next != nil && (latest == nil || next.After(*latest)) {
			latest = next
		}
	}
	return latest, nil
}

func rewardAvailableAt(ctx context.Context, q rewardQuery, rewardID, userID int64, limits *model.RewardLimits, now time.Time) (*time.Time, error) {
	if limits == nil {
		return nil, nil
	}
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	week := day.AddDate(0, 0, -(int(day.Weekday())+6)%7)
	var usedToday, usedWeek int
	if limits.MaxPerDay > 0 || limits.MaxPerWeek > 0 {
		const sqlTime = "2006-01-02 15:04:05"
		err := q.QueryRowContext(ctx, `SELECT count(CASE WHEN created_at >= ? THEN 1 END), count(*)
			FROM reward_redemptions WHERE reward_id = ? AND user_id = ? AND created_at >= ? AND created_at < ?`,
			day.UTC().Format(sqlTime), rewardID, userID, week.UTC().Format(sqlTime), day.AddDate(0, 0, 1).UTC().Format(sqlTime)).
			Scan(&usedToday, &usedWeek)
		if err != nil {
			return nil, err
		}
	}
	return nextRewardWindow(*limits, day, week.AddDate(0, 0, 7), usedToday, usedWeek), nil
}

func nextRewardWindow(limits model.RewardLimits, day, nextWeek time.Time, usedToday, usedWeek int) *time.Time {
	first := day
	if limits.MaxPerWeek > 0 && usedWeek >= limits.MaxPerWeek {
		first = nextWeek
	} else if limits.MaxPerDay > 0 && usedToday >= limits.MaxPerDay {
		first = day.AddDate(0, 0, 1)
	}
	for limits.WeekdayMask != 0 && limits.WeekdayMask&(1<<first.Weekday()) == 0 {
		first = first.AddDate(0, 0, 1)
	}
	if first.Equal(day) {
		return nil
	}
	return &first
}

func checkRewardAvailability(ctx context.Context, tx *sql.Tx, rewardID int64, limits *model.RewardLimits, now time.Time, users ...int64) error {
	next, err := rewardAvailableFor(ctx, tx, rewardID, limits, now, users)
	if err != nil {
		return err
	}
	if next != nil {
		return &RewardUnavailableError{Next: *next}
	}
	return nil
}
