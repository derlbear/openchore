CREATE TABLE family_reward_limits (
    reward_id INTEGER PRIMARY KEY REFERENCES rewards(id) ON DELETE CASCADE,
    weekday_mask INTEGER NOT NULL CHECK (weekday_mask BETWEEN 0 AND 127),
    max_per_day INTEGER NOT NULL CHECK (max_per_day >= 0),
    max_per_week INTEGER NOT NULL CHECK (max_per_week >= 0)
);

CREATE INDEX idx_family_reward_redemptions_window ON reward_redemptions (reward_id, user_id, created_at);

INSERT INTO app_settings (key, value)
VALUES ('family_streak_activation_day', date('now', 'localtime'))
ON CONFLICT(key) DO NOTHING;
