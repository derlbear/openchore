package model

import (
	"slices"
	"time"
)

const (
	TaskIndividual = "individual"
	TaskFirstCome  = "fcfs"
	TaskJoint      = "joint"
)

type FamilyTaskMember struct {
	ScheduleID int64 `json:"schedule_id,omitempty"`
	UserID     int64 `json:"user_id"`
	Points     int   `json:"points"`
}

type FamilyTaskPlan struct {
	ID         int64              `json:"id"`
	ChoreID    int64              `json:"chore_id"`
	Mode       string             `json:"mode"`
	Anchor     string             `json:"anchor"`
	Weeks      int                `json:"weeks"`
	FirstDay   int                `json:"first_day"`
	LastDay    int                `json:"last_day"`
	Target     int                `json:"target"`
	ActiveFrom string             `json:"active_from"`
	RetiredOn  string             `json:"retired_on,omitempty"`
	Members    []FamilyTaskMember `json:"members"`
}

func (p FamilyTaskPlan) Valid() bool {
	if !slices.Contains([]string{TaskIndividual, TaskFirstCome, TaskJoint}, p.Mode) ||
		p.Weeks < 0 || p.Weeks > 12 || p.FirstDay < 0 || p.LastDay < p.FirstDay ||
		p.LastDay >= max(1, p.Weeks*7) || p.Target < 1 || p.Target > 20 {
		return false
	}
	anchor, err := time.Parse(DateFormat, p.Anchor)
	if err != nil || (p.Weeks != 0 && anchor.Weekday() != time.Monday) {
		return false
	}
	if len(p.Members) == 0 || len(p.Members) > 50 || (p.Mode != TaskIndividual && len(p.Members) < 2) {
		return false
	}
	seen := map[int64]bool{}
	for _, m := range p.Members {
		if m.UserID <= 0 || m.Points < 0 || m.Points > 100000 || seen[m.UserID] {
			return false
		}
		seen[m.UserID] = true
	}
	return true
}

type TaskWindow struct{ Start, End string }

// Date labels are civil dates in the configured server timezone. UTC is used
// for arithmetic on the labels, so a DST day still counts as exactly one day.
func (p FamilyTaskPlan) Window(date string) (TaskWindow, bool) {
	d, err := time.Parse(DateFormat, date)
	a, startErr := time.Parse(DateFormat, p.Anchor)
	if err != nil || startErr != nil || date < p.ActiveFrom || (p.RetiredOn != "" && date >= p.RetiredOn) || d.Before(a) {
		return TaskWindow{}, false
	}
	period := max(1, p.Weeks*7)
	offset := int((d.Unix()-a.Unix())/86400) % period
	if offset < p.FirstDay || offset > p.LastDay {
		return TaskWindow{}, false
	}
	return TaskWindow{
		Start: d.AddDate(0, 0, p.FirstDay-offset).Format(DateFormat),
		End:   d.AddDate(0, 0, p.LastDay-offset).Format(DateFormat),
	}, true
}

type FamilyTaskProgress struct {
	Backdated     bool   `json:"-"`
	PlanID        int64  `json:"plan_id"`
	Start         string `json:"start"`
	End           string `json:"end"`
	Done          int    `json:"done"`
	Target        int    `json:"target"`
	NextSlot      int    `json:"next_slot"`
	AttemptID     int64  `json:"attempt_id,omitempty"`
	LastAttemptID int64  `json:"last_attempt_id,omitempty"`
	CanUndo       bool   `json:"can_undo,omitempty"`
	CanCancel     bool   `json:"can_cancel,omitempty"`
	DayPoints     int    `json:"day_points"`
	HeldDayPoints int    `json:"held_day_points"`
	Confirmed     int    `json:"confirmed,omitempty"`
	Participants  int    `json:"participants,omitempty"`
	CanConfirm    bool   `json:"can_confirm,omitempty"`
	Waiting       string `json:"waiting,omitempty"`
	Joint         bool   `json:"joint"`
	Flexible      bool   `json:"flexible"`
}

type FamilyTaskAction struct {
	Action      string `json:"action"`
	Date        string `json:"date"`
	WindowStart string `json:"window_start"`
	Slot        int    `json:"slot,omitempty"`
	AttemptID   int64  `json:"attempt_id,omitempty"`
	MemberID    int64  `json:"member_id,omitempty"`
	PhotoURL    string `json:"photo_url,omitempty"`
}

type FamilyTaskReview struct {
	Mode        string                   `json:"mode"`
	ID          int64                    `json:"id"`
	Title       string                   `json:"title"`
	Date        string                   `json:"date"`
	WindowStart string                   `json:"window_start"`
	Status      string                   `json:"status"`
	PhotoURL    string                   `json:"photo_url,omitempty"`
	Members     []FamilyTaskReviewMember `json:"members"`
}

type FamilyTaskReviewMember struct {
	FamilyTaskMember
	Name  string `json:"name"`
	State string `json:"state"`
}
