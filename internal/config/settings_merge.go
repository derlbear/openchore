package config

import (
	"database/sql"
	"encoding/json"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"github.com/liftedkilt/openchore/internal/model"
	"github.com/liftedkilt/openchore/internal/store"
)

const TabletSetting = store.TabletPreferencesKey

func ValidIdleSeconds(n int) bool {
	return slices.Contains([]int{0, 15, 20, 30, 60, 120, 300}, n)
}

func ValidColorMode(s string) bool {
	return slices.Contains([]string{"auto", "light", "dark", "system", "time"}, s)
}

var safeSettings = []string{
	"ai_photo_review", "ai_auto_approve", "ai_auto_approve_threshold", "ai_weekly_summary",
	"base_url", "leaderboard_enabled", "tts_voice",
}

func validSetting(key, value string) bool {
	switch key {
	case "ai_photo_review", "ai_auto_approve", "ai_weekly_summary", "leaderboard_enabled":
		return value == "true" || value == "false"
	case "ai_auto_approve_threshold":
		n, err := strconv.ParseFloat(value, 64)
		return err == nil && !math.IsNaN(n) && n >= 0 && n <= 1
	case "base_url":
		if value == "" {
			return true
		}
		u, err := url.Parse(value)
		return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" &&
			u.User == nil && u.RawQuery == "" && u.Fragment == ""
	case "tts_voice":
		return len(value) <= 128
	default:
		return false
	}
}

func (m *merger) setting(key string) (string, error) {
	var value string
	err := m.db.QueryRowContext(m.ctx, "SELECT value FROM app_settings WHERE key=?", key).Scan(&value)
	if err == sql.ErrNoRows {
		err = nil
	}
	return value, err
}

func (m *merger) saveSetting(path, key, value string) error {
	return m.row("app_settings", path, columns{"key": key}, columns{"value": value}, nil)
}

func (m *merger) mergeSettings() error {
	farm, tablet := FarmConfig{}, TabletConfig{}
	if m.cfg.Farm != nil {
		farm = *m.cfg.Farm
	}
	if m.cfg.FamilyTablet != nil {
		tablet = *m.cfg.FamilyTablet
	}
	settings := map[string]string{}
	for _, key := range sortedSettingKeys(m.cfg.Settings) {
		value := m.cfg.Settings[key]
		path := "settings." + key
		switch key {
		case store.SettingPetsEnabled:
			if farm.Enabled != nil {
				return fieldError(path, "duplicate_key")
			}
			if value != "true" && value != "false" {
				return fieldError(path, "invalid_value")
			}
			on := value == "true"
			farm.Enabled = &on
		case store.SettingPetDeathDays:
			if farm.DeathDays != nil {
				return fieldError(path, "duplicate_key")
			}
			n, err := strconv.Atoi(value)
			if err != nil {
				return fieldError(path, "invalid_value")
			}
			farm.DeathDays = &n
		case model.SettingPetMode, model.SettingPetAchievements:
			if farm.Mode != nil {
				return fieldError(path, "duplicate_key")
			}
			if key == model.SettingPetAchievements {
				if value != "true" && value != "false" {
					return fieldError(path, "invalid_value")
				}
				value = model.PetModeClassic
				if m.cfg.Settings[key] == "true" {
					value = model.PetModeProgress
				}
				// Exports of older versions sometimes contained both keys.
				if _, exists := m.cfg.Settings[model.SettingPetMode]; exists {
					continue
				}
			}
			farm.Mode = &value
		case TabletSetting:
			if m.cfg.FamilyTablet != nil {
				return fieldError(path, "duplicate_key")
			}
			read := json.NewDecoder(strings.NewReader(value))
			read.DisallowUnknownFields()
			if !json.Valid([]byte(value)) || read.Decode(&tablet) != nil {
				return fieldError(path, "invalid_value")
			}
		case "admin_passcode", "session_secret", "ai_api_key", "tts_api_key", "discord_webhook_url",
			"ai_base_url", "ai_model", "tts_base_url", "tts_model", "pin_sign_in",
			"public_url", "kiosk_session_ttl", "personal_session_ttl", "start_page",
			"family_streak_activation_day":
			if m.startup && key != "family_streak_activation_day" {
				if key == "admin_passcode" {
					hash, err := bcrypt.GenerateFromPassword([]byte(value), bcrypt.DefaultCost)
					if err != nil {
						return fieldError(path, "invalid_value")
					}
					value = string(hash)
				}
				settings[key] = value
			} else if m.selected["settings"] {
				m.report(path, "unchanged", "startup_only")
			}
		default:
			if !slices.Contains(safeSettings, key) {
				if !m.startup {
					return fieldError(path, "unknown_setting")
				}
			} else if !validSetting(key, value) {
				return fieldError(path, "invalid_value")
			}
			settings[key] = value
		}
	}
	if ai := m.cfg.AI; ai != nil {
		n := m.cfg.node("ai")
		for _, v := range []struct {
			field, key, value string
		}{
			{"photo_review", "ai_photo_review", strconv.FormatBool(ai.PhotoReview)},
			{"auto_approve", "ai_auto_approve", strconv.FormatBool(ai.AutoApprove)},
			{"auto_approve_threshold", "ai_auto_approve_threshold", strconv.FormatFloat(ai.AutoApproveThreshold, 'f', -1, 64)},
			{"weekly_summary", "ai_weekly_summary", strconv.FormatBool(ai.WeeklySummary)},
			{"tts_voice", "tts_voice", ai.TTSVoice},
		} {
			if nodeField(n, v.field) != nil {
				if !validSetting(v.key, v.value) {
					return fieldError("ai."+v.field, "invalid_value")
				}
				settings[v.key] = v.value
			}
		}
	}
	if err := m.mergeFarm(farm); err != nil {
		return err
	}
	if tablet.IdleSeconds != nil && !ValidIdleSeconds(*tablet.IdleSeconds) {
		return fieldError("family_tablet.idle_seconds", "invalid_value")
	}
	if tablet.ColorMode != nil && !ValidColorMode(*tablet.ColorMode) {
		return fieldError("family_tablet.color_mode", "invalid_value")
	}
	if tablet.BackdateDays != nil && !store.ValidBackdateDays(*tablet.BackdateDays) {
		return fieldError("family_tablet.backdate_days", "invalid_value")
	}
	if !m.selected["settings"] {
		return nil
	}
	if !m.startup {
		for _, key := range []string{"auth", "webhooks"} {
			if m.cfg.node(key) != nil {
				m.report(key, "unchanged", "startup_only")
			}
		}
	}
	for _, key := range sortedSettingKeys(settings) {
		if err := m.saveSetting("settings."+key, key, settings[key]); err != nil {
			return err
		}
	}
	if tablet.IdleSeconds != nil || tablet.ColorMode != nil || tablet.BackdateDays != nil {
		raw, err := m.setting(TabletSetting)
		if err != nil {
			return err
		}
		prefs := struct {
			IdleSeconds  int    `json:"idle_seconds"`
			ColorMode    string `json:"color_mode"`
			BackdateDays *int   `json:"backdate_days,omitempty"`
		}{300, "auto", nil}
		if raw != "" && json.Unmarshal([]byte(raw), &prefs) != nil {
			return fieldError("family_tablet", "invalid_existing")
		}
		if tablet.IdleSeconds != nil {
			prefs.IdleSeconds = *tablet.IdleSeconds
		}
		if tablet.ColorMode != nil {
			prefs.ColorMode = *tablet.ColorMode
		}
		if tablet.BackdateDays != nil {
			prefs.BackdateDays = tablet.BackdateDays
		}
		data, err := json.Marshal(prefs)
		if err != nil {
			return err
		}
		return m.saveSetting("family_tablet", TabletSetting, string(data))
	}
	return nil
}

func (m *merger) mergeFarm(farm FarmConfig) error {
	if farm.Mode != nil && !slices.Contains([]string{model.PetModeClassic, model.PetModeSeparate, model.PetModeProgress}, *farm.Mode) {
		return fieldError("farm.mode", "invalid_value")
	}
	if farm.DeathDays != nil && *farm.DeathDays != 0 && (*farm.DeathDays < 2 || *farm.DeathDays > 60) {
		return fieldError("farm.death_days", "invalid_value")
	}
	if !m.selected["farm"] {
		return nil
	}
	// Match the normal farm settings path's safety caps for pet sickness.
	oldEnabled, err := m.setting(store.SettingPetsEnabled)
	if err != nil {
		return err
	}
	oldDeaths, err := m.setting(store.SettingPetDeathDays)
	if err != nil {
		return err
	}
	if farm.Enabled != nil {
		if err := m.saveSetting("farm.enabled", store.SettingPetsEnabled, strconv.FormatBool(*farm.Enabled)); err != nil {
			return err
		}
	}
	oldMode, err := m.setting(model.SettingPetMode)
	if err != nil {
		return err
	}
	legacyMode, err := m.setting(model.SettingPetAchievements)
	if err != nil {
		return err
	}
	modeApplies := farm.Mode != nil && !(m.mode == ModeAdd && oldMode == "" && legacyMode != "")
	if farm.Mode != nil && !modeApplies {
		m.report("farm.mode", "unchanged", "")
	}
	if modeApplies {
		if err := m.saveSetting("farm.mode", model.SettingPetMode, *farm.Mode); err != nil {
			return err
		}
	}
	if farm.DeathDays != nil {
		if err := m.saveSetting("farm.death_days", store.SettingPetDeathDays, strconv.Itoa(*farm.DeathDays)); err != nil {
			return err
		}
	}
	capDays := -1
	if farm.DeathDays != nil && (m.mode != ModeAdd || oldDeaths == "") {
		old := store.ParsePetDeathDays(oldDeaths)
		if *farm.DeathDays > 0 && old == 0 {
			capDays = 0
		} else if *farm.DeathDays > 0 && *farm.DeathDays < old {
			capDays = *farm.DeathDays - 1
		}
	}
	if farm.Enabled != nil && *farm.Enabled && oldEnabled != "true" && (m.mode != ModeAdd || oldEnabled == "") {
		capDays = 0
	}
	if capDays >= 0 {
		if _, err := m.db.ExecContext(m.ctx, "UPDATE pets SET sick_days=? WHERE sick_days>?", capDays, capDays); err != nil {
			return err
		}
	}
	if farm.Enabled != nil && *farm.Enabled && oldEnabled != "true" && (m.mode != ModeAdd || oldEnabled == "") {
		return m.seedFarmRewards()
	}
	if modeApplies && *farm.Mode == model.PetModeSeparate && oldMode != model.PetModeSeparate &&
		(m.mode != ModeAdd || oldMode == "") && oldEnabled == "true" {
		return m.seedFarmRewards()
	}
	return nil
}

func sortedSettingKeys(settings map[string]string) []string {
	keys := make([]string, 0, len(settings))
	for key := range settings {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}
