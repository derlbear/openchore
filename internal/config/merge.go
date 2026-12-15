package config

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

var sections = []string{"users", "chores", "rewards", "streak_rewards", "farm", "settings"}

func Sections() []string { return slices.Clone(sections) }

const (
	ModeAdd    = "add"
	ModeUpdate = "update"
)

type Change struct {
	Path   string `json:"path"`
	Status string `json:"status"`
	Code   string `json:"code,omitempty"`
}

type Preview struct {
	Token   string   `json:"token,omitempty"`
	Changes []Change `json:"changes"`
}

type columns map[string]any

type merger struct {
	ctx      context.Context
	db       *sql.Conn
	cfg      *Config
	selected map[string]bool
	changes  []Change
	local    string
	mode     string
	adminID  int64
	startup  bool
	preview  bool
	claimed  map[string]bool
}

func itemPath(path string, index int) string {
	return path + "[" + strconv.Itoa(index+1) + "]"
}

func (m *merger) report(path, status, code string) {
	m.changes = append(m.changes, Change{Path: path, Status: status, Code: code})
}

func (m *merger) conflict(path, code string) {
	m.report(path, "conflict", code)
}

// withOptional copies a field only if YAML supplied it. Defaults belong to inserts.
func withOptional(values columns, n *yaml.Node, field, column string, value any) {
	if nodeField(n, field) != nil {
		values[column] = value
	}
}

func optionalInt(n *int) any {
	if n == nil {
		return nil
	}
	return int64(*n)
}

func optionalText(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func flag(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// locate uses export IDs only within their originating installation or a previously
// bound foreign origin. On first contact a unique natural key is required.
func (m *merger) locate(table, path string, sourceID int64, natural string, args ...any) (int64, bool, error) {
	var id int64
	exists := false
	if sourceID > 0 {
		switch {
		case m.local == m.cfg.Origin:
			id = sourceID
		default:
			err := m.db.QueryRowContext(m.ctx, `SELECT local_id FROM family_config_bindings WHERE origin=? AND kind=? AND source_id=?`,
				m.cfg.Origin, table, sourceID).Scan(&id)
			if err != nil && err != sql.ErrNoRows {
				return 0, false, err
			}
		}
		if id != 0 {
			if err := m.db.QueryRowContext(m.ctx, "SELECT EXISTS(SELECT 1 FROM "+table+" WHERE id=?)", id).Scan(&exists); err != nil {
				return 0, false, err
			}
			if !exists {
				m.conflict(path, "missing_identity")
				return 0, false, nil
			}
		}
	}
	rows, err := m.db.QueryContext(m.ctx, "SELECT id FROM "+table+" WHERE "+natural+" ORDER BY id LIMIT 2", args...)
	if err != nil {
		return 0, false, err
	}
	var hits []int64
	for rows.Next() {
		var hit int64
		if err := rows.Scan(&hit); err != nil {
			rows.Close()
			return 0, false, err
		}
		hits = append(hits, hit)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, false, err
	}
	stableMatch := exists && len(hits) == 1 && hits[0] == id
	if exists && len(hits) > 1 {
		if err := m.db.QueryRowContext(m.ctx, "SELECT EXISTS(SELECT 1 FROM "+table+" WHERE id=? AND "+natural+")",
			append([]any{id}, args...)...).Scan(&stableMatch); err != nil {
			return 0, false, err
		}
	}
	if m.startup && !exists && sourceID > 0 && len(hits) > 0 &&
		!slices.ContainsFunc(hits, func(hit int64) bool { return !m.claimed[table+":"+strconv.FormatInt(hit, 10)] }) {
		// During bootstrap, distinct source IDs can share a display name.
		hits = nil
	}
	if (len(hits) > 1 || (len(hits) == 1 && exists)) && !stableMatch {
		m.conflict(path, "ambiguous_match")
		return 0, false, nil
	}
	if !exists && len(hits) == 1 {
		id = hits[0]
	}
	if sourceID > 0 && m.local != m.cfg.Origin && id != 0 {
		var bound int64
		err := m.db.QueryRowContext(m.ctx, `SELECT source_id FROM family_config_bindings WHERE origin=? AND kind=? AND local_id=?`,
			m.cfg.Origin, table, id).Scan(&bound)
		if err != nil && err != sql.ErrNoRows {
			return 0, false, err
		}
		if bound != 0 && bound != sourceID {
			m.conflict(path, "ambiguous_match")
			return 0, false, nil
		}
	}
	if id > 0 && m.claimed[table+":"+strconv.FormatInt(id, 10)] {
		m.conflict(path, "duplicate_entry")
		return 0, false, nil
	}
	return id, true, nil
}

// save issues INSERTs or targeted UPDATEs against fixed application-owned columns.
// Neither the SQL identifiers nor where clauses are taken from the YAML file.
func (m *merger) save(table string, key, values, defaults columns, exists bool) (int64, string, error) {
	if exists && (m.mode == ModeAdd || len(values) == 0) {
		return 0, "unchanged", nil
	}
	names := slices.Sorted(maps.Keys(values))
	if exists {
		var checks []string
		var args []any
		for _, name := range names {
			checks = append(checks, name+" IS ?")
			args = append(args, values[name])
		}
		where, keyArgs := whereColumns(key)
		var same bool
		if err := m.db.QueryRowContext(m.ctx, "SELECT "+strings.Join(checks, " AND ")+" FROM "+table+" WHERE "+where,
			append(args, keyArgs...)...).Scan(&same); err != nil {
			return 0, "", err
		}
		if same {
			return 0, "unchanged", nil
		}
		assignments := make([]string, len(names))
		for i, name := range names {
			assignments[i] = name + "=?"
		}
		_, err := m.db.ExecContext(m.ctx, "UPDATE "+table+" SET "+strings.Join(assignments, ",")+" WHERE "+where, append(args, keyArgs...)...)
		return 0, "changed", err
	}
	insert := make(columns)
	maps.Copy(insert, defaults)
	maps.Copy(insert, values)
	maps.Copy(insert, key)
	names = slices.Sorted(maps.Keys(insert))
	args := make([]any, 0, len(names))
	params := make([]string, 0, len(names))
	for _, name := range names {
		args = append(args, insert[name])
		params = append(params, "?")
	}
	res, err := m.db.ExecContext(m.ctx, "INSERT INTO "+table+"("+strings.Join(names, ",")+") VALUES ("+strings.Join(params, ",")+")", args...)
	if err != nil {
		return 0, "", err
	}
	id, err := res.LastInsertId()
	return id, "new", err
}

func whereColumns(key columns) (string, []any) {
	var clauses []string
	var args []any
	for _, name := range slices.Sorted(maps.Keys(key)) {
		clauses = append(clauses, name+" IS ?")
		args = append(args, key[name])
	}
	return strings.Join(clauses, " AND "), args
}

func (m *merger) entity(table, path string, id, sourceID int64, values, defaults columns) (int64, error) {
	key := columns{}
	if id > 0 {
		key["id"] = id
	}
	inserted, status, err := m.save(table, key, values, defaults, id > 0)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", path, err)
	}
	if id == 0 {
		id = inserted
	}
	m.claimed[table+":"+strconv.FormatInt(id, 10)] = true
	if sourceID > 0 && m.cfg.Origin != m.local {
		if _, err := m.db.ExecContext(m.ctx, `INSERT INTO family_config_bindings(origin,kind,source_id,local_id) VALUES(?,?,?,?)
			ON CONFLICT(origin,kind,source_id) DO NOTHING`, m.cfg.Origin, table, sourceID, id); err != nil {
			return 0, err
		}
	}
	m.report(path, status, "")
	return id, nil
}

func (m *merger) row(table, path string, key, values, defaults columns) error {
	where, args := whereColumns(key)
	var exists bool
	if err := m.db.QueryRowContext(m.ctx, "SELECT EXISTS(SELECT 1 FROM "+table+" WHERE "+where+")", args...).Scan(&exists); err != nil {
		return err
	}
	_, status, err := m.save(table, key, values, defaults, exists)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	m.report(path, status, "")
	return nil
}

func (m *merger) userID(name string, sourceID int64) (int64, error) {
	var id int64
	if sourceID > 0 {
		if m.cfg.Origin == m.local {
			err := m.db.QueryRowContext(m.ctx, "SELECT COALESCE(MAX(id),0) FROM users WHERE id=?", sourceID).Scan(&id)
			return id, err
		}
		var bound int64
		err := m.db.QueryRowContext(m.ctx, `SELECT local_id FROM family_config_bindings WHERE origin=? AND kind='users' AND source_id=?`,
			m.cfg.Origin, sourceID).Scan(&bound)
		if err == nil {
			err = m.db.QueryRowContext(m.ctx, "SELECT COALESCE(MAX(id),0) FROM users WHERE id=?", bound).Scan(&id)
			return id, err
		}
		if err != sql.ErrNoRows {
			return 0, err
		}
	}
	err := m.db.QueryRowContext(m.ctx, `SELECT COALESCE(CASE WHEN COUNT(*)=1 THEN MIN(id) END,0)
		FROM users WHERE name=? COLLATE NOCASE`, name).Scan(&id)
	return id, err
}
