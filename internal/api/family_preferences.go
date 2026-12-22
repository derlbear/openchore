package api

import (
	"encoding/json"
	"net/http"

	"github.com/liftedkilt/openchore/internal/config"
	"github.com/liftedkilt/openchore/internal/store"
)

const familyPreferencesKey = config.TabletSetting

type familyPreferences struct {
	IdleSeconds  int    `json:"idle_seconds"`
	ColorMode    string `json:"color_mode"`
	BackdateDays int    `json:"backdate_days"`
}

func (h *AdminHandler) readFamilyPreferences(r *http.Request) (familyPreferences, error) {
	value, err := h.store.GetSetting(r.Context(), familyPreferencesKey)
	prefs := familyPreferences{IdleSeconds: 300, ColorMode: "auto", BackdateDays: store.DefaultBackdateDays}
	if err == nil && value != "" {
		err = json.Unmarshal([]byte(value), &prefs)
	}
	return prefs, err
}

func (h *AdminHandler) FamilyPreferences(w http.ResponseWriter, r *http.Request) {
	prefs, err := h.readFamilyPreferences(r)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to read family preferences")
		return
	}
	writeJSON(w, http.StatusOK, prefs)
}

func (h *AdminHandler) SaveFamilyPreferences(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IdleSeconds  *int   `json:"idle_seconds"`
		ColorMode    string `json:"color_mode"`
		BackdateDays *int   `json:"backdate_days"`
	}
	if decodeJSON(r, &req) != nil || req.IdleSeconds == nil ||
		!config.ValidIdleSeconds(*req.IdleSeconds) || !config.ValidColorMode(req.ColorMode) ||
		(req.BackdateDays != nil && !store.ValidBackdateDays(*req.BackdateDays)) {
		writeError(w, http.StatusBadRequest, "invalid family preferences")
		return
	}
	prefs, err := h.readFamilyPreferences(r)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to read family preferences")
		return
	}
	prefs.IdleSeconds, prefs.ColorMode = *req.IdleSeconds, req.ColorMode
	if req.BackdateDays != nil {
		prefs.BackdateDays = *req.BackdateDays
	}
	value, err := json.Marshal(prefs)
	if err != nil || h.store.SetSetting(r.Context(), familyPreferencesKey, string(value)) != nil {
		writeError(w, http.StatusInternalServerError, "failed to save family preferences")
		return
	}
	writeJSON(w, http.StatusOK, prefs)
}
