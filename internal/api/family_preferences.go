package api

import (
	"encoding/json"
	"net/http"
	"slices"
)

const familyPreferencesKey = "family_tablet_preferences"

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
		!slices.Contains([]int{0, 15, 20, 30, 60, 120, 300}, *req.IdleSeconds) ||
		!slices.Contains([]string{"auto", "light", "dark", "system", "time"}, req.ColorMode) {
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
