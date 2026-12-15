package api

import (
	"encoding/json"
	"github.com/liftedkilt/openchore/internal/config"
	"net/http"
)

const familyPreferencesKey = config.TabletSetting

type familyPreferences struct {
	IdleSeconds int    `json:"idle_seconds"`
	ColorMode   string `json:"color_mode"`
}

func (h *AdminHandler) FamilyPreferences(w http.ResponseWriter, r *http.Request) {
	value, err := h.store.GetSetting(r.Context(), familyPreferencesKey)
	prefs := familyPreferences{IdleSeconds: 300, ColorMode: "auto"}
	if err != nil || (value != "" && json.Unmarshal([]byte(value), &prefs) != nil) {
		writeError(w, http.StatusInternalServerError, "failed to read family preferences")
		return
	}
	writeJSON(w, http.StatusOK, prefs)
}

func (h *AdminHandler) SaveFamilyPreferences(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IdleSeconds *int   `json:"idle_seconds"`
		ColorMode   string `json:"color_mode"`
	}
	if decodeJSON(r, &req) != nil || req.IdleSeconds == nil ||
		!config.ValidIdleSeconds(*req.IdleSeconds) || !config.ValidColorMode(req.ColorMode) {
		writeError(w, http.StatusBadRequest, "invalid family preferences")
		return
	}
	prefs := familyPreferences{IdleSeconds: *req.IdleSeconds, ColorMode: req.ColorMode}
	value, err := json.Marshal(prefs)
	if err != nil || h.store.SetSetting(r.Context(), familyPreferencesKey, string(value)) != nil {
		writeError(w, http.StatusInternalServerError, "failed to save family preferences")
		return
	}
	writeJSON(w, http.StatusOK, prefs)
}
