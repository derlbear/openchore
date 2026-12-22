ALTER TABLE users ADD COLUMN admin_only INTEGER NOT NULL DEFAULT 0
    CHECK (admin_only=0 OR (admin_only=1 AND role='admin'));

CREATE TABLE family_participation_breaks (
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    start_day TEXT NOT NULL,
    end_day TEXT
);
CREATE INDEX family_participation_breaks_user ON family_participation_breaks(user_id,start_day);

CREATE TRIGGER family_participation_start AFTER UPDATE OF admin_only ON users
WHEN OLD.admin_only=0 AND NEW.admin_only=1
BEGIN
    INSERT INTO family_participation_breaks VALUES(NEW.id,date('now','localtime'),NULL);
END;
CREATE TRIGGER family_participation_end AFTER UPDATE OF admin_only ON users
WHEN OLD.admin_only=1 AND NEW.admin_only=0
BEGIN
    UPDATE family_participation_breaks SET end_day=date('now','localtime') WHERE user_id=NEW.id AND end_day IS NULL;
END;
CREATE TRIGGER family_participation_initial AFTER INSERT ON users
WHEN NEW.admin_only=1
BEGIN
    INSERT INTO family_participation_breaks VALUES(NEW.id,date('now','localtime'),NULL);
END;

CREATE TRIGGER family_participation_no_booking BEFORE INSERT ON point_transactions
WHEN NEW.reverses_id IS NULL AND (SELECT admin_only FROM users WHERE id=NEW.user_id)=1
 AND NEW.reason IN ('chore_complete','streak_bonus','missed_chore','points_decay','expiry_penalty','reward_redeem','admin_adjust')
BEGIN SELECT RAISE(ABORT,'profile does not participate in tasks'); END;
CREATE TRIGGER family_participation_no_completion BEFORE INSERT ON chore_completions
WHEN NEW.status IN ('approved','pending') AND EXISTS (
    SELECT 1 FROM users WHERE admin_only=1 AND id IN (
        NEW.completed_by,(SELECT assigned_to FROM chore_schedules WHERE id=NEW.chore_schedule_id)
    )
)
BEGIN SELECT RAISE(ABORT,'profile does not participate in tasks'); END;
CREATE TRIGGER family_participation_no_approval BEFORE UPDATE OF status,uncompleted_at ON chore_completions
WHEN NEW.status='approved' AND NEW.uncompleted_at IS NULL AND (OLD.status!='approved' OR OLD.uncompleted_at IS NOT NULL)
 AND (SELECT admin_only FROM users WHERE id=NEW.completed_by)=1
BEGIN SELECT RAISE(ABORT,'profile does not participate in tasks'); END;
CREATE TRIGGER family_participation_no_schedule BEFORE INSERT ON chore_schedules
WHEN (SELECT admin_only FROM users WHERE id=NEW.assigned_to)=1
BEGIN SELECT RAISE(ABORT,'profile does not participate in tasks'); END;
CREATE TRIGGER family_participation_no_redemption BEFORE INSERT ON reward_redemptions
WHEN (SELECT admin_only FROM users WHERE id=NEW.user_id)=1
BEGIN SELECT RAISE(ABORT,'profile does not participate in tasks'); END;
