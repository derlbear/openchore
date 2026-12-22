package config

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/liftedkilt/openchore/internal/store"
)

var (
	ErrStalePreview = errors.New("configuration changed since preview")
	ErrConflicts    = errors.New("configuration contains conflicts")
	ErrBackup       = errors.New("could not create local database backup")
)

var previewKey = sync.OnceValue(func() []byte {
	key := make([]byte, 32)
	rand.Read(key)
	return key
})

func selectedSections(selection []string) (map[string]bool, error) {
	set := make(map[string]bool)
	for _, section := range selection {
		if !slices.Contains(sections, section) || set[section] {
			return nil, fieldError("sections", "invalid_value")
		}
		set[section] = true
	}
	if len(set) == 0 {
		return nil, fieldError("sections", "invalid_value")
	}
	return set, nil
}

func (m *merger) run() error {
	if m.cfg.Origin != "" && !originPattern.MatchString(m.cfg.Origin) {
		return fieldError("origin", "invalid_value")
	}
	if err := m.db.QueryRowContext(m.ctx, "SELECT id FROM family_config_origin WHERE singleton=1").Scan(&m.local); err != nil {
		return err
	}
	m.changes = []Change{}
	m.claimed = map[string]bool{}
	if err := m.mergeUsers(); err != nil {
		return err
	}
	if err := m.db.QueryRowContext(m.ctx, "SELECT COALESCE(MIN(id), 0) FROM users WHERE role='admin'").Scan(&m.adminID); err != nil {
		return err
	}
	for _, merge := range []func() error{m.mergeChores, m.mergeRewards, m.mergeStreaks, m.mergeSettings} {
		if err := merge(); err != nil {
			return err
		}
	}
	return nil
}

func hasConflicts(changes []Change) bool {
	return slices.ContainsFunc(changes, func(c Change) bool { return c.Status == "conflict" })
}

// InspectImport validates the complete file and simulates selected writes in a
// rolled-back transaction. Preview entries contain only paths and status codes.
func InspectImport(ctx context.Context, s *store.Store, data []byte, selection []string, mode string) (Preview, error) {
	m, err := prepareMerge(ctx, s, data, selection, mode)
	if err != nil {
		return Preview{}, err
	}
	defer m.db.Close()
	return m.inspect(data)
}

func prepareMerge(ctx context.Context, s *store.Store, data []byte, selection []string, mode string) (*merger, error) {
	if mode != ModeUpdate && mode != ModeAdd {
		return nil, fieldError("mode", "invalid_value")
	}
	selected, err := selectedSections(selection)
	if err != nil {
		return nil, err
	}
	cfg, err := Parse(data)
	if err != nil {
		return nil, err
	}
	conn, err := s.ConfigConnection(ctx)
	if err != nil {
		return nil, err
	}
	return &merger{ctx: ctx, db: conn, cfg: cfg, selected: selected, mode: mode}, nil
}

func (m *merger) inspect(data []byte) (Preview, error) {
	if _, err := m.db.ExecContext(m.ctx, "BEGIN IMMEDIATE"); err != nil {
		return Preview{}, err
	}
	defer rollback(m.ctx, m.db)
	token, err := m.token(data)
	if err != nil {
		return Preview{}, err
	}
	m.preview = true
	err = m.run()
	m.preview = false
	if err != nil {
		return Preview{}, err
	}
	if hasConflicts(m.changes) {
		token = ""
	}
	return Preview{Token: token, Changes: m.changes}, nil
}

// ConfirmImport verifies the exact preview, makes a local snapshot, rechecks
// the revision under the SQLite write lock, then commits the merge.
func ConfirmImport(ctx context.Context, s *store.Store, data []byte, selection []string, mode, token string) (Preview, error) {
	m, err := prepareMerge(ctx, s, data, selection, mode)
	if err != nil {
		return Preview{}, err
	}
	defer m.db.Close()
	var before int64
	if err := m.db.QueryRowContext(ctx, "PRAGMA data_version").Scan(&before); err != nil {
		return Preview{}, err
	}
	p, err := m.inspect(data)
	if err != nil {
		return Preview{}, err
	}
	if hasConflicts(p.Changes) {
		return Preview{}, ErrConflicts
	}
	if token == "" || !hmac.Equal([]byte(token), []byte(p.Token)) {
		return Preview{}, ErrStalePreview
	}
	backup, err := localBackup(ctx, m.db)
	if err != nil {
		return Preview{}, ErrBackup
	}
	committed := false
	defer func() {
		if !committed {
			_ = os.Remove(backup)
			_ = os.Remove(filepath.Dir(backup))
		}
	}()
	if _, err := m.db.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return Preview{}, err
	}
	defer rollback(ctx, m.db)
	var after int64
	if err := m.db.QueryRowContext(ctx, "PRAGMA data_version").Scan(&after); err != nil {
		return Preview{}, err
	}
	now, err := m.token(data)
	if err != nil {
		return Preview{}, err
	}
	if before != after || !hmac.Equal([]byte(token), []byte(now)) {
		return Preview{}, ErrStalePreview
	}
	if err := m.run(); err != nil {
		return Preview{}, err
	}
	if hasConflicts(m.changes) {
		return Preview{}, ErrConflicts
	}
	if _, err := m.db.ExecContext(ctx, "COMMIT"); err != nil {
		return Preview{}, err
	}
	committed = true
	return Preview{Changes: m.changes}, nil
}

func rollback(ctx context.Context, db *sql.Conn) {
	_, _ = db.ExecContext(context.WithoutCancel(ctx), "ROLLBACK")
}

func localBackup(ctx context.Context, db *sql.Conn) (string, error) {
	var dbPath string
	if err := db.QueryRowContext(ctx, "SELECT file FROM pragma_database_list WHERE name='main'").Scan(&dbPath); err != nil {
		return "", err
	}
	if dbPath == "" {
		return "", ErrBackup
	}
	// A private directory next to the file places the backup on the data volume.
	dir, err := os.MkdirTemp(filepath.Dir(dbPath), "config-backup-")
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "openchore.db")
	if _, err = db.ExecContext(ctx, "VACUUM main INTO ?", path); err == nil {
		err = os.Chmod(path, 0600)
	}
	if err == nil {
		var file *os.File
		if file, err = os.OpenFile(path, os.O_RDWR, 0600); err == nil {
			err = errors.Join(file.Sync(), file.Close())
		}
	}
	if err != nil {
		_ = os.Remove(path)
		_ = os.Remove(dir)
		return "", err
	}
	return path, nil
}

// A fingerprint of configuration rows includes current stock and relations.
// Runtime ledgers, PIN hashes and credentials are excluded from the revision.
func (m *merger) token(data []byte) (string, error) {
	mac := hmac.New(sha256.New, previewKey())
	enc := json.NewEncoder(mac)
	if err := enc.Encode([]any{data, m.mode, m.selected}); err != nil {
		return "", err
	}
	for _, query := range []string{
		"SELECT * FROM family_config_origin",
		"SELECT * FROM family_config_bindings ORDER BY origin, kind, source_id",
		"SELECT id,name,avatar_url,role,age,theme,color,paused,admin_only FROM users ORDER BY id",
		"SELECT * FROM chores ORDER BY id",
		"SELECT * FROM chore_schedules ORDER BY id",
		"SELECT * FROM rewards ORDER BY id",
		"SELECT * FROM reward_assignments ORDER BY id",
		"SELECT * FROM family_reward_limits ORDER BY reward_id",
		"SELECT * FROM family_task_plans ORDER BY id",
		"SELECT * FROM family_task_members ORDER BY schedule_id",
		"SELECT * FROM streak_rewards ORDER BY id",
		"SELECT key,value FROM app_settings WHERE key IN (" +
			"'family_tablet_preferences','pets_enabled','pets_death_days','family_pet_mode','family_pet_achievements'," +
			"'ai_photo_review','ai_auto_approve','ai_auto_approve_threshold','ai_weekly_summary','base_url','leaderboard_enabled','tts_voice') ORDER BY key",
	} {
		if err := m.hashRows(query, enc); err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(mac.Sum(nil)), nil
}

func (m *merger) hashRows(query string, enc *json.Encoder) error {
	if err := enc.Encode(query); err != nil {
		return err
	}
	rows, err := m.db.QueryContext(m.ctx, query)
	if err != nil {
		return err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return err
	}
	values, ptrs := make([]any, len(names)), make([]any, len(names))
	for i := range values {
		ptrs[i] = &values[i]
	}
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return err
		}
		if err := enc.Encode(values); err != nil {
			return err
		}
	}
	return rows.Err()
}

// Apply seeds a fresh install with the same merge rules. A populated database
// continues to ignore config.yaml on startup.
func Apply(ctx context.Context, s *store.Store, cfg *Config) error {
	db, err := s.ConfigConnection(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return err
	}
	defer rollback(ctx, db)
	var populated bool
	if err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM users)").Scan(&populated); err != nil || populated {
		return err
	}
	if cfg.document == nil {
		data, err := Marshal(cfg)
		if err != nil {
			return err
		}
		cfg, err = Parse(data)
		if err != nil {
			return err
		}
	}
	selected, _ := selectedSections(Sections())
	m := merger{ctx: ctx, db: db, cfg: cfg, selected: selected, mode: ModeUpdate, startup: true}
	if err := m.run(); err != nil {
		return err
	}
	for _, entry := range m.changes {
		if entry.Status == "conflict" {
			return fmt.Errorf("%w: %s", ErrConflicts, fieldError(entry.Path, entry.Code))
		}
	}
	_, err = db.ExecContext(ctx, "COMMIT")
	return err
}
