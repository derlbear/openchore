package api

import (
	"database/sql"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
	"github.com/liftedkilt/openchore/internal/store"
)

func familyTaskError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrFamilyTaskForbidden):
		writeError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, store.ErrFamilyTaskInvalid):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, store.ErrFamilyTaskConflict), errors.Is(err, store.ErrVacationInactive):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, sql.ErrNoRows):
		writeError(w, http.StatusNotFound, "task or participant not found")
	default:
		writeError(w, http.StatusInternalServerError, "could not save family task")
	}
}

func (h *ChoreHandler) FamilyPlans(w http.ResponseWriter, r *http.Request) {
	id, err := urlParamInt64(r, "id")
	if err != nil {
		familyTaskError(w, store.ErrFamilyTaskInvalid)
		return
	}
	plans, err := h.store.ListFamilyTaskPlans(r.Context(), id)
	if err != nil {
		familyTaskError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, plans)
}

func (h *ChoreHandler) CreateFamilyPlan(w http.ResponseWriter, r *http.Request) {
	id, err := urlParamInt64(r, "id")
	var plan model.FamilyTaskPlan
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	if err != nil || decodeJSON(r, &plan) != nil {
		familyTaskError(w, store.ErrFamilyTaskInvalid)
		return
	}
	today := time.Now()
	plan.ChoreID = id
	if plan.ActiveFrom == "" {
		plan.ActiveFrom = today.Format(model.DateFormat)
	}
	if plan.ActiveFrom < today.Format(model.DateFormat) {
		familyTaskError(w, store.ErrFamilyTaskInvalid)
		return
	}
	plan.RetiredOn = ""
	if plan.Anchor == "" {
		plan.Anchor = today.AddDate(0, 0, -((int(today.Weekday()) + 6) % 7)).Format(model.DateFormat)
	}
	if err := h.store.CreateFamilyTaskPlan(r.Context(), &plan); err != nil {
		familyTaskError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, plan)
}

func (h *ChoreHandler) RetireFamilyPlan(w http.ResponseWriter, r *http.Request) {
	chore, err := urlParamInt64(r, "id")
	id, planErr := urlParamInt64(r, "planID")
	if err != nil || planErr != nil {
		familyTaskError(w, store.ErrFamilyTaskInvalid)
		return
	}
	if err := h.store.RetireFamilyTaskPlan(r.Context(), chore, id, time.Now().Format(model.DateFormat)); err != nil {
		familyTaskError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ChoreHandler) FamilyTaskAction(w http.ResponseWriter, r *http.Request) {
	schedule, err := urlParamInt64(r, "scheduleID")
	var input model.FamilyTaskAction
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err != nil || decodeJSON(r, &input) != nil {
		familyTaskError(w, store.ErrFamilyTaskInvalid)
		return
	}
	if input.PhotoURL != "" {
		path, err := resolveUploadPath(input.PhotoURL)
		if err != nil || input.PhotoURL != "/uploads/"+filepath.Base(path) {
			familyTaskError(w, store.ErrFamilyTaskInvalid)
			return
		}
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			familyTaskError(w, store.ErrFamilyTaskInvalid)
			return
		}
	}
	user := UserFromContext(r.Context())
	if user == nil {
		familyTaskError(w, store.ErrFamilyTaskForbidden)
		return
	}
	if err := h.store.ActOnFamilyTask(r.Context(), schedule, user.ID, user.Role == model.RoleAdmin, input, time.Now()); err != nil {
		familyTaskError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ChoreHandler) FamilyTaskReviews(w http.ResponseWriter, r *http.Request) {
	reviews, err := h.store.FamilyTaskReviews(r.Context())
	if err != nil {
		familyTaskError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, reviews)
}

func (h *ChoreHandler) rejectFamilyCarrier(w http.ResponseWriter, r *http.Request, schedule int64) bool {
	found, err := h.store.IsFamilyTaskSchedule(r.Context(), schedule)
	if err != nil {
		familyTaskError(w, err)
		return true
	}
	if found {
		writeError(w, http.StatusConflict, "use the family task action for this schedule")
		return true
	}
	return false
}
