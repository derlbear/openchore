package config

import "gopkg.in/yaml.v3"

// Config represents the top-level YAML configuration file.
type Config struct {
	Origin        string               `yaml:"origin,omitempty"`
	Users         []UserConfig         `yaml:"users,omitempty"`
	Chores        []ChoreConfig        `yaml:"chores,omitempty"`
	Rewards       []RewardConfig       `yaml:"rewards,omitempty"`
	StreakRewards []StreakRewardConfig `yaml:"streak_rewards,omitempty"`
	Settings      map[string]string    `yaml:"settings,omitempty"`
	AI            *AIConfig            `yaml:"ai,omitempty"`
	Webhooks      *WebhooksConfig      `yaml:"webhooks,omitempty"`
	Auth          *AuthConfig          `yaml:"auth,omitempty"`
	Farm          *FarmConfig          `yaml:"farm,omitempty"`
	FamilyTablet  *TabletConfig        `yaml:"family_tablet,omitempty"`
	document      *yaml.Node
}

type FarmConfig struct {
	Enabled   *bool   `yaml:"enabled,omitempty"`
	Mode      *string `yaml:"mode,omitempty"`
	DeathDays *int    `yaml:"death_days,omitempty"`
}

type TabletConfig struct {
	IdleSeconds  *int    `yaml:"idle_seconds,omitempty" json:"idle_seconds"`
	ColorMode    *string `yaml:"color_mode,omitempty" json:"color_mode"`
	BackdateDays *int    `yaml:"backdate_days,omitempty" json:"backdate_days"`
}

// AuthConfig holds runtime authentication settings. Unlike the seed sections
// above it is read on every start, so providers can be added to an existing
// install. String values support ${ENV_VAR} expansion so secrets can stay out
// of the file.
type AuthConfig struct {
	// PublicURL is the externally reachable base URL (e.g.
	// https://chores.example.com), used to build OIDC redirect URIs. When
	// empty, the base_url setting or the request's Host is used.
	PublicURL string `yaml:"public_url,omitempty"`
	// KioskSessionTTL bounds tap/PIN sessions (default 12h).
	KioskSessionTTL string `yaml:"kiosk_session_ttl,omitempty"`
	// PersonalSessionTTL bounds OIDC sessions on personal devices (default 720h).
	PersonalSessionTTL string `yaml:"personal_session_ttl,omitempty"`
	// PinSignIn set to false makes people with a linked account sign in
	// with it instead of their PIN. Profiles without one keep their PIN.
	PinSignIn *bool `yaml:"pin_sign_in,omitempty"`
	// StartPage is where someone who opens OpenChore signed out lands:
	// "picker" (the family picker, default), "wall" (the read-only wall
	// display) or "provider:<id>" (straight to that sign-in provider).
	StartPage string               `yaml:"start_page,omitempty"`
	OIDC      []OIDCProviderConfig `yaml:"oidc,omitempty"`
}

// OIDCProviderConfig describes one OpenID Connect provider (Pocket ID,
// Authelia, Authentik, Keycloak, Zitadel, Google, Microsoft, ...).
type OIDCProviderConfig struct {
	// ID is the stable identifier stored with linked identities and used in
	// the callback URL: /api/auth/oidc/<id>/callback. Do not change it once
	// accounts are linked.
	ID           string   `yaml:"id"`
	Name         string   `yaml:"name"`
	Issuer       string   `yaml:"issuer"`
	ClientID     string   `yaml:"client_id"`
	ClientSecret string   `yaml:"client_secret,omitempty"`
	Scopes       []string `yaml:"scopes,omitempty"`
	// Prompt is passed through as the OIDC prompt parameter. "login" forces
	// the provider to re-authenticate every time, which is recommended when
	// parents sign in on a shared wall tablet.
	Prompt string `yaml:"prompt,omitempty"`
}

// WebhooksConfig holds runtime tunables for the webhook subsystem.
// Currently only governs retention/cleanup of webhook_deliveries rows.
type WebhooksConfig struct {
	// DeliveryRetentionDays is the number of days of webhook delivery history to keep.
	// Rows with created_at older than now - retention are purged. Default: 30.
	// A value <= 0 disables cleanup (retain forever).
	DeliveryRetentionDays int `yaml:"delivery_retention_days,omitempty"`

	// DeliveryCleanupIntervalHours is how often the cleanup goroutine runs.
	// Default: 24 (once per day). Must be > 0 to schedule cleanup.
	DeliveryCleanupIntervalHours int `yaml:"delivery_cleanup_interval_hours,omitempty"`
}

// Retention defaults for webhook_deliveries cleanup.
const (
	DefaultWebhookDeliveryRetentionDays        = 30
	DefaultWebhookDeliveryCleanupIntervalHours = 24
)

// WebhookRetention returns the effective retention duration in days for
// webhook_deliveries rows, falling back to the default when unset.
func (c *Config) WebhookRetentionDays() int {
	if c == nil || c.Webhooks == nil || c.Webhooks.DeliveryRetentionDays == 0 {
		return DefaultWebhookDeliveryRetentionDays
	}
	return c.Webhooks.DeliveryRetentionDays
}

// WebhookCleanupIntervalHours returns the effective interval between cleanup
// runs in hours, falling back to the default when unset.
func (c *Config) WebhookCleanupIntervalHours() int {
	if c == nil || c.Webhooks == nil || c.Webhooks.DeliveryCleanupIntervalHours <= 0 {
		return DefaultWebhookDeliveryCleanupIntervalHours
	}
	return c.Webhooks.DeliveryCleanupIntervalHours
}

// AIConfig seeds the optional AI settings. Which servers to use comes from
// the environment (AI_BASE_URL, TTS_BASE_URL, ...), not from here.
type AIConfig struct {
	PhotoReview          bool    `yaml:"photo_review"`
	AutoApprove          bool    `yaml:"auto_approve"`
	AutoApproveThreshold float64 `yaml:"auto_approve_threshold"`
	WeeklySummary        bool    `yaml:"weekly_summary"`
	TTSVoice             string  `yaml:"tts_voice"`
}

type UserConfig struct {
	AdminOnly *bool  `yaml:"admin_only,omitempty"`
	ID        int64  `yaml:"id,omitempty"`
	Name      string `yaml:"name"`
	Role      string `yaml:"role"`
	// Pin is a 4-8 digit profile PIN, hashed on seed. Admin profiles need
	// a PIN (or a linked account) to sign in.
	Pin string `yaml:"pin,omitempty"`
	Age int    `yaml:"age,omitempty"`
	// Theme is the person's skin: sunroom, blocks or tint. The legacy
	// names default, quest, galaxy and forest are accepted and mapped.
	Theme string `yaml:"theme,omitempty"`
	// Color is a person colour key (coral, mint, butter, sky, rose, leaf,
	// lilac, sand). Empty assigns the next free one.
	Color  string `yaml:"color,omitempty"`
	Avatar string `yaml:"avatar,omitempty"`
	Paused *bool  `yaml:"paused,omitempty"`
}

type ChoreConfig struct {
	FamilyPlans      []FamilyPlanConfig `yaml:"family_plans,omitempty"`
	ID               int64              `yaml:"id,omitempty"`
	Title            string             `yaml:"title"`
	Owner            string             `yaml:"owner,omitempty"`
	OwnerID          int64              `yaml:"owner_id,omitempty"`
	Description      string             `yaml:"description,omitempty"`
	EstimatedMinutes *int               `yaml:"estimated_minutes,omitempty"`
	Icon             string             `yaml:"icon,omitempty"`
	Category         string             `yaml:"category"`
	Points           int                `yaml:"points"`
	MissedPenalty    int                `yaml:"missed_penalty,omitempty"`
	RequiresApproval bool               `yaml:"requires_approval,omitempty"`
	RequiresPhoto    bool               `yaml:"requires_photo,omitempty"`
	AutoComplete     bool               `yaml:"auto_complete,omitempty"`
	PhotoSource      string             `yaml:"photo_source,omitempty"`
	Schedules        []ScheduleConfig   `yaml:"schedules,omitempty"`
}

type FamilyPlanConfig struct {
	ID         int64                `yaml:"id,omitempty"`
	Mode       string               `yaml:"mode"`
	Anchor     string               `yaml:"anchor,omitempty"`
	Weeks      int                  `yaml:"weeks"`
	FirstDay   int                  `yaml:"first_day"`
	LastDay    int                  `yaml:"last_day"`
	Target     int                  `yaml:"target"`
	ActiveFrom string               `yaml:"active_from,omitempty"`
	Members    []FamilyMemberConfig `yaml:"members"`
}

type FamilyMemberConfig struct {
	AssignTo   string `yaml:"assign_to"`
	AssignToID int64  `yaml:"assign_to_id,omitempty"`
	Points     int    `yaml:"points"`
}

type ScheduleConfig struct {
	ID                 int64    `yaml:"id,omitempty"`
	IDs                []int64  `yaml:"ids,omitempty"`
	AssignTo           string   `yaml:"assign_to"`
	AssignToID         int64    `yaml:"assign_to_id,omitempty"`
	AssignmentType     string   `yaml:"assignment_type,omitempty"`
	FCFSGroup          string   `yaml:"fcfs_group,omitempty"`
	Days               []string `yaml:"days,omitempty"`
	SpecificDate       string   `yaml:"specific_date,omitempty"`
	StartDate          string   `yaml:"start_date,omitempty"`
	EndDate            string   `yaml:"end_date,omitempty"`
	RecurrenceInterval *int     `yaml:"recurrence_interval,omitempty"`
	RecurrenceStart    string   `yaml:"recurrence_start,omitempty"`
	AvailableAt        string   `yaml:"available_at,omitempty"`
	DueBy              string   `yaml:"due_by,omitempty"`
	Expiry             string   `yaml:"expiry,omitempty"`
	ExpiryPoints       int      `yaml:"expiry_points,omitempty"`
	PointsMultiplier   float64  `yaml:"points_multiplier,omitempty"`
}

type RewardConfig struct {
	ID             int64                    `yaml:"id,omitempty"`
	Name           string                   `yaml:"name"`
	Description    string                   `yaml:"description,omitempty"`
	Icon           string                   `yaml:"icon,omitempty"`
	Cost           int                      `yaml:"cost"`
	Stock          int                      `yaml:"stock,omitempty"`
	Active         *bool                    `yaml:"active,omitempty"`
	Shareable      *bool                    `yaml:"shareable,omitempty"`
	PetAction      string                   `yaml:"pet_action,omitempty"`
	PetItem        string                   `yaml:"pet_item,omitempty"`
	Limits         *RewardLimitsConfig      `yaml:"limits,omitempty"`
	Assignments    []RewardAssignmentConfig `yaml:"assignments,omitempty"`
	exportedStock  bool
	unlimitedStock bool
}

type RewardLimitsConfig struct {
	AllowedDays []string `yaml:"allowed_days"`
	MaxPerDay   *int     `yaml:"max_per_day,omitempty"`
	MaxPerWeek  *int     `yaml:"max_per_week,omitempty"`
}

type RewardAssignmentConfig struct {
	AssignTo   string `yaml:"assign_to"`
	AssignToID int64  `yaml:"assign_to_id,omitempty"`
	Cost       *int   `yaml:"cost"`
}

type StreakRewardConfig struct {
	ID          int64  `yaml:"id,omitempty"`
	Days        int    `yaml:"days"`
	BonusPoints int    `yaml:"bonus_points"`
	Label       string `yaml:"label"`
}
