package backup

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	ErrBusy     = errors.New("backup operation in progress")
	ErrPreview  = errors.New("restore preview unavailable")
	ErrNotEmpty = errors.New("installation is not empty")
	ErrMissing  = errors.New("backup does not exist")
	backupName  = regexp.MustCompile(`^(automatic|before-restore)-[0-9]{8}T[0-9]{6}Z-[0-9a-f]{48}\.zip$`)
	idPattern   = regexp.MustCompile(`^[0-9a-f]{48}$`)
)

type Service struct {
	Codec   Codec
	Root    string
	DBPath  string
	DB      *sql.DB
	Restart func()
	mu      sync.Mutex
	queued  atomic.Bool
	preview *prepared
}

type prepared struct {
	Preview
	owner   string
	dir     string
	expires time.Time
}

type Request struct {
	ID    string `json:"id"`
	Setup bool   `json:"setup"`
}

type Result struct {
	ID    string `json:"id"`
	State string `json:"state"`
}

func randomID() string {
	var b [24]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func (s *Service) Empty(ctx context.Context) (bool, error) {
	var empty bool
	err := s.DB.QueryRowContext(ctx, `SELECT NOT EXISTS(SELECT 1 FROM users)
		AND NOT EXISTS(SELECT 1 FROM chores) AND NOT EXISTS(SELECT 1 FROM rewards)
		AND NOT EXISTS(SELECT 1 FROM chore_completions) AND NOT EXISTS(SELECT 1 FROM point_transactions)
		AND NOT EXISTS(SELECT 1 FROM reward_redemptions) AND NOT EXISTS(SELECT 1 FROM pets)
		AND NOT EXISTS(SELECT 1 FROM pet_graves) AND NOT EXISTS(SELECT 1 FROM family_pet_point_entries)
		AND NOT EXISTS(SELECT 1 FROM streak_rewards) AND NOT EXISTS(SELECT 1 FROM user_streaks)
		AND NOT EXISTS(SELECT 1 FROM api_tokens)`).Scan(&empty)
	if err != nil || !empty || s.Codec.MediaRoot == "" {
		return empty, err
	}
	for _, root := range []string{"uploads", "tts"} {
		dir := filepath.Join(s.Codec.MediaRoot, root)
		entries, err := os.ReadDir(dir)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return false, err
		}
		for _, entry := range entries {
			// A directory created on startup is harmless. The pet image directory
			// may also exist without any files.
			if root == "uploads" && entry.Name() == "pets" && entry.IsDir() {
				files, err := os.ReadDir(filepath.Join(dir, "pets"))
				if err != nil {
					return false, err
				}
				if len(files) == 0 {
					continue
				}
			}
			return false, nil
		}
	}
	return true, nil
}

func (s *Service) Pending() bool { return s.queued.Load() }

func (s *Service) Status(id string) (Result, error) {
	if !idPattern.MatchString(id) {
		return Result{}, ErrMissing
	}
	var result Result
	if readJSON(filepath.Join(s.Root, ".result.json"), &result) == nil && result.ID == id {
		return result, nil
	}
	var req Request
	if readJSON(filepath.Join(s.Root, ".pending", "request.json"), &req) == nil && req.ID == id {
		return Result{ID: id, State: "pending"}, nil
	}
	return Result{}, ErrMissing
}

func (s *Service) Preview(ctx context.Context, input io.Reader, owner string) (Preview, error) {
	if !s.mu.TryLock() {
		return Preview{}, ErrBusy
	}
	defer s.mu.Unlock()
	if s.Pending() {
		return Preview{}, ErrBusy
	}
	if err := os.MkdirAll(s.Root, 0700); err != nil {
		return Preview{}, err
	}
	dir, err := os.MkdirTemp(s.Root, ".preview-")
	if err != nil {
		return Preview{}, err
	}
	retain := false
	defer func() {
		if !retain {
			_ = os.RemoveAll(dir)
		}
	}()
	archive := filepath.Join(dir, "upload.zip")
	f, err := os.OpenFile(archive, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return Preview{}, err
	}
	n, err := io.Copy(f, io.LimitReader(input, MaxZIP+1))
	if err := errors.Join(err, f.Close()); err != nil {
		return Preview{}, err
	}
	if n > MaxZIP {
		return Preview{}, ErrLimit
	}
	p, err := s.Codec.Extract(ctx, archive, dir)
	if err != nil {
		return Preview{}, err
	}
	if err := os.Remove(archive); err != nil {
		return Preview{}, err
	}
	if p.Users == 0 {
		return Preview{}, ErrArchive
	}
	if s.preview != nil {
		_ = os.RemoveAll(s.preview.dir)
	}
	p.ID = randomID()
	s.preview = &prepared{Preview: p, owner: owner, dir: dir, expires: time.Now().Add(20 * time.Minute)}
	retain = true
	p.Files = nil
	return p, nil
}

func (s *Service) Confirm(ctx context.Context, id, owner string, setup bool) error {
	if !s.mu.TryLock() {
		return ErrBusy
	}
	defer s.mu.Unlock()
	if s.Pending() {
		return ErrBusy
	}
	p := s.preview
	if p == nil || p.ID != id || p.owner != owner || setup != (owner == "setup") || time.Now().After(p.expires) {
		return ErrPreview
	}
	if setup {
		empty, err := s.Empty(ctx)
		if err != nil {
			return err
		}
		if !empty {
			return ErrNotEmpty
		}
	}
	if err := writeJSON(p.dir, "request.json", Request{ID: id, Setup: setup}); err != nil {
		return err
	}
	s.queued.Store(true)
	if err := os.Rename(p.dir, filepath.Join(s.Root, ".pending")); err != nil {
		s.queued.Store(false)
		return err
	}
	s.preview = nil
	if err := syncDir(s.Root); err != nil {
		if os.Rename(filepath.Join(s.Root, ".pending"), p.dir) == nil {
			s.preview = p
			s.queued.Store(false)
			return err
		}
		// The pending directory remains authoritative if reverting its rename fails.
	}
	return nil
}

type Saved struct {
	Name      string    `json:"name"`
	Bytes     int64     `json:"bytes"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *Service) List() ([]Saved, error) {
	entries, err := os.ReadDir(s.Root)
	out := []Saved{}
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !backupName.MatchString(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return nil, err
		}
		out = append(out, Saved{entry.Name(), info.Size(), info.ModTime()})
	}
	slices.SortFunc(out, func(a, b Saved) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return out, nil
}

func (s *Service) Open(name string) (*os.File, error) {
	if !backupName.MatchString(name) {
		return nil, ErrMissing
	}
	path := filepath.Join(s.Root, name)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, ErrMissing
	}
	return os.Open(path)
}

func (s *Service) Delete(name string) error {
	if !s.mu.TryLock() {
		return ErrBusy
	}
	defer s.mu.Unlock()
	f, err := s.Open(name)
	if err != nil {
		return err
	}
	f.Close()
	return os.Remove(filepath.Join(s.Root, name))
}

func (s *Service) Download(ctx context.Context) (string, func(), error) {
	if !s.mu.TryLock() {
		return "", nil, ErrBusy
	}
	defer s.mu.Unlock()
	if s.Pending() {
		return "", nil, ErrBusy
	}
	if err := os.MkdirAll(s.Root, 0700); err != nil {
		return "", nil, err
	}
	dir, err := os.MkdirTemp(s.Root, ".download-")
	if err != nil {
		return "", nil, err
	}
	clean := func() { _ = os.RemoveAll(dir) }
	path := filepath.Join(dir, "openchore.zip")
	if err := s.Codec.Create(ctx, s.DB, path); err != nil {
		clean()
		return "", nil, err
	}
	return path, clean, nil
}

const configKey = "family_backup_schedule"

type Schedule struct {
	Frequency string `json:"frequency"`
	Time      string `json:"time"`
	KeepDays  int    `json:"keep_days"`
}

func (p Schedule) Valid() bool {
	hour, err := time.Parse("15:04", p.Time)
	return (p.Frequency == "off" || p.Frequency == "daily" || p.Frequency == "weekly") &&
		err == nil && hour.Format("15:04") == p.Time && p.KeepDays >= 1 && p.KeepDays <= 365
}

func (s *Service) Schedule(ctx context.Context) (Schedule, error) {
	conf := Schedule{Frequency: "off", Time: "03:00", KeepDays: 30}
	var stored string
	err := s.DB.QueryRowContext(ctx, "SELECT value FROM app_settings WHERE key=?", configKey).Scan(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return conf, nil
	}
	if err == nil {
		err = json.Unmarshal([]byte(stored), &conf)
	}
	return conf, err
}

func (s *Service) SetSchedule(ctx context.Context, conf Schedule) error {
	raw, err := json.Marshal(conf)
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO app_settings(key,value) VALUES (?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, configKey, string(raw))
	return err
}

func (s *Service) Run(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			s.tick(ctx, now)
		}
	}
}

func (s *Service) tick(ctx context.Context, now time.Time) {
	if !s.mu.TryLock() {
		return
	}
	defer s.mu.Unlock()
	if s.Pending() {
		return
	}
	if s.preview != nil && now.After(s.preview.expires) {
		_ = os.RemoveAll(s.preview.dir)
		s.preview = nil
	}
	conf, err := s.Schedule(ctx)
	if err != nil || !conf.Valid() || conf.Frequency == "off" || now.Format("15:04") < conf.Time {
		return
	}
	y, m, d := now.Date()
	start := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	if conf.Frequency == "weekly" {
		start = start.AddDate(0, 0, -((int(now.Weekday()) + 6) % 7))
	}
	existing, err := s.List()
	if err != nil {
		return
	}
	var lastSuccess time.Time
	_ = readJSON(filepath.Join(s.Root, ".automatic.json"), &lastSuccess)
	seen := !lastSuccess.Before(start)
	for _, f := range existing {
		if strings.HasPrefix(f.Name, "automatic-") && !f.CreatedAt.Before(start) {
			seen = true
		}
	}
	if !seen {
		if s.save(ctx, s.DB, "automatic") != nil {
			return
		}
		_ = writeJSON(s.Root, ".automatic.json", now)
	}
	for _, f := range existing {
		if strings.HasPrefix(f.Name, "automatic-") && f.CreatedAt.Before(now.AddDate(0, 0, -conf.KeepDays)) {
			_ = os.Remove(filepath.Join(s.Root, f.Name))
		}
	}
}

func (s *Service) save(ctx context.Context, db *sql.DB, prefix string) error {
	if err := os.MkdirAll(s.Root, 0700); err != nil {
		return err
	}
	dir, err := os.MkdirTemp(s.Root, ".save-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "archive.zip")
	if err := s.Codec.Create(ctx, db, path); err != nil {
		return err
	}
	name := prefix + "-" + time.Now().UTC().Format("20060102T150405Z") + "-" + randomID() + ".zip"
	if err := os.Rename(path, filepath.Join(s.Root, name)); err != nil {
		return err
	}
	return syncDir(s.Root)
}
