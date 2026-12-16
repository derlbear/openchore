CREATE TABLE family_task_plans (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    chore_id INTEGER NOT NULL REFERENCES chores(id) ON DELETE RESTRICT,
    mode TEXT NOT NULL CHECK (mode IN ('individual','fcfs','joint')),
    anchor TEXT NOT NULL,
    weeks INTEGER NOT NULL CHECK (weeks BETWEEN 0 AND 12),
    first_day INTEGER NOT NULL CHECK (first_day >= 0),
    last_day INTEGER NOT NULL CHECK (last_day >= first_day AND last_day < MAX(1, weeks * 7)),
    target INTEGER NOT NULL CHECK (target BETWEEN 1 AND 20),
    active_from TEXT NOT NULL,
    retired_on TEXT
);
CREATE INDEX family_task_plans_chore ON family_task_plans(chore_id);

-- A dedicated schedule per participant links to the existing completion,
-- points, pet points and reports. The dates are projected by the plan.
CREATE TABLE family_task_members (
    schedule_id INTEGER PRIMARY KEY REFERENCES chore_schedules(id) ON DELETE RESTRICT,
    plan_id INTEGER NOT NULL REFERENCES family_task_plans(id) ON DELETE RESTRICT,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    points INTEGER NOT NULL CHECK (points BETWEEN 0 AND 100000),
    UNIQUE(plan_id, user_id)
);
CREATE INDEX family_task_members_user ON family_task_members(user_id, plan_id);

CREATE TABLE family_task_attempts (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    plan_id INTEGER NOT NULL REFERENCES family_task_plans(id) ON DELETE RESTRICT,
    window_start TEXT NOT NULL,
    scope INTEGER NOT NULL,
    slot INTEGER NOT NULL,
    work_date TEXT NOT NULL,
    started_by INTEGER NOT NULL,
    photo_url TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL CHECK (status IN ('waiting','approval','approved','withdrawn','rejected')),
    UNIQUE(plan_id, window_start, scope, slot)
);
CREATE UNIQUE INDEX family_task_attempts_open ON family_task_attempts(plan_id, window_start, scope)
    WHERE status IN ('waiting','approval');

CREATE TABLE family_task_participation (
    attempt_id INTEGER NOT NULL REFERENCES family_task_attempts(id) ON DELETE RESTRICT,
    schedule_id INTEGER NOT NULL REFERENCES family_task_members(schedule_id) ON DELETE RESTRICT,
    points INTEGER NOT NULL CHECK (points >= 0),
    state TEXT NOT NULL CHECK (state IN ('waiting','confirmed','excluded')),
    completion_id INTEGER UNIQUE REFERENCES chore_completions(id) ON DELETE RESTRICT,
    PRIMARY KEY(attempt_id, schedule_id)
);

CREATE TABLE family_task_excuses (
    schedule_id INTEGER NOT NULL REFERENCES family_task_members(schedule_id) ON DELETE RESTRICT,
    window_start TEXT NOT NULL,
    completion_id INTEGER UNIQUE NOT NULL REFERENCES chore_completions(id) ON DELETE RESTRICT,
    PRIMARY KEY(schedule_id, window_start)
);

CREATE TRIGGER family_task_keep_chore BEFORE DELETE ON chores
WHEN EXISTS (SELECT 1 FROM family_task_plans WHERE chore_id=OLD.id)
BEGIN SELECT RAISE(ABORT,'retire the family task plan to retain its history'); END;

CREATE TRIGGER family_task_keep_profile BEFORE DELETE ON users
WHEN EXISTS (SELECT 1 FROM family_task_members WHERE user_id=OLD.id)
BEGIN SELECT RAISE(ABORT,'the profile has family task history'); END;

CREATE TRIGGER family_task_keep_schedule BEFORE DELETE ON chore_schedules
WHEN EXISTS (SELECT 1 FROM family_task_members WHERE schedule_id=OLD.id)
BEGIN SELECT RAISE(ABORT,'the schedule belongs to a family task'); END;

CREATE TRIGGER family_task_schedule_identity BEFORE UPDATE ON chore_schedules
WHEN EXISTS (SELECT 1 FROM family_task_members WHERE schedule_id=OLD.id)
BEGIN SELECT RAISE(ABORT,'the schedule belongs to a family task'); END;
