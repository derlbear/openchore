ALTER TABLE chore_completions ADD COLUMN family_backdated INTEGER NOT NULL DEFAULT 0 CHECK (family_backdated IN (0, 1));
ALTER TABLE family_task_attempts ADD COLUMN family_backdated INTEGER NOT NULL DEFAULT 0 CHECK (family_backdated IN (0, 1));
