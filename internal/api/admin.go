package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/liftedkilt/openchore/internal/config"
	"github.com/liftedkilt/openchore/internal/friends"
	"github.com/liftedkilt/openchore/internal/model"
	"github.com/liftedkilt/openchore/internal/store"
	"github.com/liftedkilt/openchore/internal/webhook"
)

// writableSettings is the allowlist of setting keys that can be written via
// the admin API.  Keys not in this set are rejected with 400.
var writableSettings = map[string]bool{
	"ai_photo_review":            true,
	"ai_auto_approve":            true,
	"ai_auto_approve_threshold":  true,
	"ai_weekly_summary":          true,
	"tts_voice":                  true,
	"base_url":                   true,
	"discord_webhook_url":        true,
	model.SettingPetAchievements: true,
	model.SettingPetMode:         true,
	store.VacationSetting:        true,
}

type AdminHandler struct {
	store      *store.Store
	dispatcher *webhook.Dispatcher
}

func NewAdminHandler(s *store.Store, dispatcher *webhook.Dispatcher) *AdminHandler {
	return &AdminHandler{store: s, dispatcher: dispatcher}
}

// secretSettings are never readable through the settings API.
var secretSettings = map[string]bool{
	legacyPasscodeSetting: true,
	sessionSecretSetting:  true,
	settingAIAPIKey:       true,
	settingTTSAPIKey:      true,
	friends.SettingHubKey: true,
}

func (h *AdminHandler) GetSetting(w http.ResponseWriter, r *http.Request) {
	key := urlParam(r, "key")
	if key == "" {
		writeError(w, http.StatusBadRequest, "key required")
		return
	}
	if secretSettings[key] {
		writeError(w, http.StatusForbidden, "setting is not readable")
		return
	}
	val, err := h.store.GetSetting(r.Context(), key)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get setting")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"key": key, "value": val})
}

func (h *AdminHandler) SetSetting(w http.ResponseWriter, r *http.Request) {
	key := urlParam(r, "key")
	if key == "" {
		writeError(w, http.StatusBadRequest, "key required")
		return
	}
	if !writableSettings[key] {
		writeError(w, http.StatusBadRequest, "unknown setting key")
		return
	}
	var req struct {
		Value string `json:"value"`
	}
	if key == store.VacationSetting {
		r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if key == store.VacationSetting {
		var plan *store.VacationPlan
		if json.Unmarshal([]byte(req.Value), &plan) != nil || plan == nil || !plan.Valid() {
			writeError(w, http.StatusBadRequest, "invalid vacation plan")
			return
		}
	}
	if key == model.SettingPetAchievements && req.Value != "true" && req.Value != "false" {
		writeError(w, http.StatusBadRequest, "invalid pet achievements setting")
		return
	}
	var err error
	if key == model.SettingPetMode {
		switch req.Value {
		case model.PetModeClassic, model.PetModeSeparate, model.PetModeProgress:
			err = h.store.SetPetMode(r.Context(), req.Value)
		default:
			writeError(w, http.StatusBadRequest, "invalid pet mode")
			return
		}
	} else {
		err = h.store.SetSetting(r.Context(), key, req.Value)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update setting")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"key": key, "value": req.Value})
}

func (h *AdminHandler) ExportConfig(w http.ResponseWriter, r *http.Request) {
	sections := config.Sections()
	if q := r.URL.Query().Get("sections"); q != "" {
		sections = strings.Split(q, ",")
	}

	cfg, err := config.Export(r.Context(), h.store, sections)
	if err != nil {
		var field *config.FieldError
		if errors.As(err, &field) {
			writeJSON(w, http.StatusBadRequest, field)
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to export config")
		return
	}

	data, err := config.Marshal(cfg)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to marshal config")
		return
	}

	w.Header().Set("Content-Type", "application/x-yaml")
	w.Header().Set("Content-Disposition", `attachment; filename="config.yaml"`)
	w.Write(data)
}
