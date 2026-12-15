CREATE TABLE family_pet_point_entries (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    amount INTEGER NOT NULL CHECK (amount != 0),
    reason TEXT NOT NULL CHECK (reason IN ('chore_credit','chore_undo','chore_restore','chore_reversal','redeem','refund')),
    completion_id INTEGER,
    normal_entry_id INTEGER UNIQUE,
    redemption_id INTEGER,
    label TEXT NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(redemption_id, reason)
);

CREATE INDEX idx_family_pet_points_user ON family_pet_point_entries (user_id, id);
CREATE INDEX idx_family_pet_points_completion ON family_pet_point_entries (completion_id, user_id);

-- Mirror newly posted task credits only. Triggers run in the originating SQLite
-- transaction. Keeping source IDs without foreign keys preserves the history.
CREATE TRIGGER family_pet_points_credit AFTER INSERT ON point_transactions
WHEN NEW.reason = 'chore_complete' AND NEW.amount > 0 AND NEW.reverses_id IS NULL
  AND (SELECT value FROM app_settings WHERE key = 'family_pet_mode') = 'separate'
  AND (SELECT value FROM app_settings WHERE key = 'pets_enabled') = 'true'
BEGIN
    INSERT INTO family_pet_point_entries (user_id, amount, reason, completion_id, normal_entry_id, label)
    SELECT NEW.user_id, NEW.amount, 'chore_credit', cc.id, NEW.id, c.title
      FROM chore_completions cc JOIN chore_schedules cs ON cs.id = cc.chore_schedule_id
      JOIN chores c ON c.id = cs.chore_id JOIN users u ON u.id = NEW.user_id
     WHERE cc.id = NEW.reference_id AND cc.status = 'approved' AND cc.uncompleted_at IS NULL
       AND cc.completed_by = NEW.user_id AND u.role = 'child';
END;

CREATE TRIGGER family_pet_points_chore_reversal AFTER INSERT ON point_transactions
WHEN NEW.reason = 'chore_complete' AND NEW.reverses_id IS NOT NULL AND NEW.amount < 0
BEGIN
    INSERT INTO family_pet_point_entries (user_id, amount, reason, completion_id, normal_entry_id, label)
    SELECT p.user_id, -p.amount, 'chore_reversal', p.completion_id, NEW.id, p.label
      FROM family_pet_point_entries p JOIN chore_completions cc ON cc.id = p.completion_id
     WHERE p.normal_entry_id = NEW.reverses_id AND p.reason = 'chore_credit' AND cc.uncompleted_at IS NULL;
END;

CREATE TRIGGER family_pet_points_uncheck AFTER UPDATE OF uncompleted_at ON chore_completions
WHEN OLD.uncompleted_at IS NULL AND NEW.uncompleted_at IS NOT NULL
BEGIN
    INSERT INTO family_pet_point_entries (user_id, amount, reason, completion_id, label)
    SELECT user_id, -SUM(amount), 'chore_undo', NEW.id, MAX(label)
      FROM family_pet_point_entries WHERE completion_id = NEW.id GROUP BY user_id HAVING SUM(amount) > 0;
END;

CREATE TRIGGER family_pet_points_restore AFTER UPDATE OF uncompleted_at ON chore_completions
WHEN OLD.uncompleted_at IS NOT NULL AND NEW.uncompleted_at IS NULL AND NEW.status = 'approved'
BEGIN
    INSERT INTO family_pet_point_entries (user_id, amount, reason, completion_id, label)
    SELECT user_id, restorable - current_balance, 'chore_restore', NEW.id, label FROM (
        SELECT p.user_id, MAX(p.label) AS label, SUM(p.amount) AS current_balance,
               SUM(CASE WHEN p.reason = 'chore_credit' AND NOT EXISTS (
                   SELECT 1 FROM point_transactions r WHERE r.reverses_id = p.normal_entry_id
               ) THEN p.amount ELSE 0 END) AS restorable
          FROM family_pet_point_entries p WHERE p.completion_id = NEW.id GROUP BY p.user_id
    ) WHERE restorable > current_balance;
END;

CREATE TRIGGER family_pet_points_refund AFTER DELETE ON reward_redemptions
BEGIN
    INSERT INTO family_pet_point_entries (user_id, amount, reason, redemption_id, label)
    SELECT user_id, -amount, 'refund', OLD.id, label FROM family_pet_point_entries
     WHERE redemption_id = OLD.id AND reason = 'redeem' ON CONFLICT(redemption_id, reason) DO NOTHING;
END;
