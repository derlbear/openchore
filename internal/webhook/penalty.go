package webhook

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
	"github.com/liftedkilt/openchore/internal/store"
)

// DecayChecker (formerly PenaltyChecker) runs periodically to apply penalties for missed required chores.
// We keep the name DecayChecker for now to avoid breaking existing server initialization.
type DecayChecker struct {
	store      *store.Store
	dispatcher *Dispatcher
	interval   time.Duration
}

func NewDecayChecker(s *store.Store, d *Dispatcher) *DecayChecker {
	return &DecayChecker{
		store:      s,
		dispatcher: d,
		interval:   15 * time.Minute,
	}
}

func (pc *DecayChecker) Start(ctx context.Context) {
	ticker := time.NewTicker(pc.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			pc.check(ctx)
		}
	}
}

func (pc *DecayChecker) check(ctx context.Context) {
	users, err := pc.store.ListUsers(ctx)
	if err != nil {
		log.Printf("penalty-checker: failed to list users: %v", err)
		return
	}

	now := time.Now()
	yesterday := now.AddDate(0, 0, -1).Format(model.DateFormat)

	for _, u := range users {
		if u.Paused || u.AdminOnly {
			continue
		}

		chores, err := pc.store.GetScheduledChoresForUser(ctx, u.ID, []string{yesterday}, now)
		if err != nil {
			log.Printf("penalty-checker: failed to get chores for user %d: %v", u.ID, err)
			continue
		}

		closedFamilyDay := false
		for _, c := range chores {
			if c.FamilyTask != nil {
				if !closedFamilyDay && c.FamilyTask.End == yesterday && model.CountsTowardDay(c.Category) {
					closedFamilyDay = true
					if err := pc.store.CloseFamilyTaskDay(ctx, u.ID, yesterday); err != nil {
						log.Printf("penalty-checker: could not close family task day: %v", err)
					}
				}
				continue
			}
			// Penalize any non-bonus chore (required or core) that wasn't
			// completed and has a configured missed-penalty value. Bonus and
			// optional chores never incur a missed-chore penalty.
			// Excused chores are also never penalized.
			if model.CountsTowardDay(c.Category) && !c.Completed && (c.CompletionStatus == nil || *c.CompletionStatus != model.StatusExcused) && c.MissedPenaltyValue > 0 {
				// Check if already penalized to avoid double-dipping
				alreadyPenalized, err := pc.store.HasMissedChorePenalty(ctx, c.ScheduleID, yesterday)
				if err != nil {
					log.Printf("penalty-checker: failed to check existing penalty for user %d, schedule %d: %v", u.ID, c.ScheduleID, err)
					continue
				}
				if alreadyPenalized {
					continue
				}

				err = pc.store.DebitMissedChore(ctx, u.ID, c.ScheduleID, c.MissedPenaltyValue, yesterday)
				if errors.Is(err, store.ErrVacationInactive) {
					continue
				}
				if err != nil {
					log.Printf("penalty-checker: failed to debit penalty for user %d, schedule %d: %v", u.ID, c.ScheduleID, err)
					continue
				}

				pc.dispatcher.Fire(EventChoreMissed, map[string]any{
					"user_id":        u.ID,
					"user_name":      u.Name,
					"chore_title":    c.Title,
					"penalty_amount": c.MissedPenaltyValue,
					"date":           yesterday,
				})
			}
		}
	}
}
