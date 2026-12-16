package backup

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	Format      = 1
	MaxZIP      = 512 << 20
	maxExpanded = 2 << 30
	maxFiles    = 20000
	dbEntry     = "database.sqlite"
)

var (
	ErrArchive  = errors.New("invalid backup archive")
	ErrLimit    = errors.New("backup exceeds a size limit")
	ErrVersion  = errors.New("incompatible migration versions")
	versionName = regexp.MustCompile(`^[A-Za-z0-9._+-]{1,128}$`)
	mediaName   = regexp.MustCompile(`^media/(uploads/([0-9]{1,20}_upload\.(?i:jpg|jpeg|jpe|jfif|png|gif|webp)|pets/[0-9a-f]{24}\.png)|tts/chore_[0-9]{1,19}\.mp3)$`)
)

type Entry struct {
	Path   string `json:"path"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

type Manifest struct {
	Format      int       `json:"format"`
	Application string    `json:"application"`
	CreatedAt   time.Time `json:"created_at"`
	Migrations  Versions  `json:"migrations"`
	Files       []Entry   `json:"files"`
}

type Preview struct {
	Manifest
	Users       int    `json:"users"`
	Chores      int    `json:"chores"`
	Completions int    `json:"completions"`
	ID          string `json:"id"`
}

type Codec struct {
	Version   string
	Versions  Versions
	MediaRoot string
	// VerifySchema compares the archive database schema with the shipped migrations.
	VerifySchema func(context.Context, *sql.DB, Versions) error
}

func maxEntry(name string) int64 {
	if name == dbEntry {
		return MaxZIP
	}
	return 32 << 20
}

func validContent(name string, header []byte) bool {
	if name == dbEntry {
		return bytes.HasPrefix(header, []byte("SQLite format 3\x00"))
	}
	if strings.HasSuffix(name, ".mp3") {
		return bytes.HasPrefix(header, []byte("ID3")) || (len(header) > 2 && header[0] == 0xff && header[1]&0xe0 == 0xe0)
	}
	mime := http.DetectContentType(header)
	if strings.Contains(name, "/pets/") {
		return mime == "image/png"
	}
	switch mime {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
		return true
	}
	return false
}

func (c Codec) Create(ctx context.Context, db *sql.DB, output string) error {
	work, err := os.MkdirTemp(filepath.Dir(output), ".snapshot-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	snapshot := filepath.Join(work, dbEntry)
	media.RLock()
	defer media.RUnlock()
	if err := Snapshot(ctx, db, snapshot); err != nil {
		return err
	}
	info, err := os.Stat(snapshot)
	if err != nil {
		return err
	}
	if info.Size() > MaxZIP {
		return ErrLimit
	}
	if err := portable(ctx, snapshot, ""); err != nil {
		return err
	}
	f, err := os.OpenFile(output, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	good := false
	defer func() {
		f.Close()
		if !good {
			_ = os.Remove(output)
		}
	}()
	limit := &sizeWriter{w: f, remaining: MaxZIP}
	z := zip.NewWriter(limit)
	m := Manifest{Format: Format, Application: c.Version, CreatedAt: time.Now().UTC(), Migrations: c.Versions}
	var expanded int64
	add := func(path, name string) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		stat, err := in.Stat()
		if err != nil {
			return err
		}
		if !stat.Mode().IsRegular() {
			return ErrArchive
		}
		r := bufio.NewReader(in)
		header, _ := r.Peek(512)
		if !validContent(name, header) {
			return ErrArchive
		}
		if stat.Size() > maxEntry(name) || stat.Size() > maxExpanded-expanded || len(m.Files) >= maxFiles {
			return ErrLimit
		}
		w, err := z.Create(name)
		if err != nil {
			return err
		}
		hash := sha256.New()
		n, err := io.Copy(io.MultiWriter(w, hash), io.LimitReader(r, stat.Size()+1))
		if err != nil {
			return err
		}
		if n != stat.Size() {
			return ErrArchive
		}
		expanded += n
		m.Files = append(m.Files, Entry{Path: name, Bytes: n, SHA256: hex.EncodeToString(hash.Sum(nil))})
		return nil
	}
	if err := add(snapshot, dbEntry); err != nil {
		return err
	}
	for _, root := range []string{"uploads", "tts"} {
		dir := filepath.Join(c.MediaRoot, root)
		if err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if errors.Is(err, os.ErrNotExist) && path == dir {
				return nil
			}
			if err != nil {
				return err
			}
			if path == dir && !d.IsDir() {
				return ErrArchive
			}
			if d.IsDir() {
				if path != dir && (root != "uploads" || path != filepath.Join(dir, "pets")) {
					return filepath.SkipDir
				}
				return nil
			}
			rel, err := filepath.Rel(c.MediaRoot, path)
			if err != nil {
				return err
			}
			name := "media/" + filepath.ToSlash(rel)
			if !mediaName.MatchString(name) {
				return nil
			}
			if !d.Type().IsRegular() {
				return ErrArchive
			}
			return add(path, name)
		}); err != nil {
			return err
		}
	}
	w, err := z.Create("manifest.json")
	if err != nil {
		return err
	}
	if err := json.NewEncoder(w).Encode(m); err != nil {
		return err
	}
	if err := z.Close(); err != nil {
		return err
	}
	if err := errors.Join(f.Sync(), f.Close()); err != nil {
		return err
	}
	good = true
	return nil
}

type sizeWriter struct {
	w         io.Writer
	remaining int64
}

func (w *sizeWriter) Write(p []byte) (int, error) {
	if int64(len(p)) > w.remaining {
		return 0, ErrLimit
	}
	n, err := w.w.Write(p)
	w.remaining -= int64(n)
	return n, err
}

func readArchive(archive *os.File) (Manifest, map[string]*zip.File, error) {
	info, err := archive.Stat()
	if err != nil {
		return Manifest{}, nil, err
	}
	if info.Size() > MaxZIP {
		return Manifest{}, nil, ErrLimit
	}
	z, err := zip.NewReader(archive, info.Size())
	if err != nil {
		return Manifest{}, nil, ErrArchive
	}
	if len(z.File) > maxFiles+1 {
		return Manifest{}, nil, ErrLimit
	}
	entries := make(map[string]*zip.File)
	var metadata *zip.File
	for _, f := range z.File {
		if !f.Mode().IsRegular() || (f.Method != zip.Store && f.Method != zip.Deflate) {
			return Manifest{}, nil, ErrArchive
		}
		if f.Name == "manifest.json" {
			if metadata != nil {
				return Manifest{}, nil, ErrArchive
			}
			metadata = f
			continue
		}
		if (f.Name != dbEntry && !mediaName.MatchString(f.Name)) || entries[f.Name] != nil {
			return Manifest{}, nil, ErrArchive
		}
		entries[f.Name] = f
	}
	if metadata == nil || entries[dbEntry] == nil || metadata.UncompressedSize64 > 4<<20 {
		return Manifest{}, nil, ErrArchive
	}
	r, err := metadata.Open()
	if err != nil {
		return Manifest{}, nil, ErrArchive
	}
	raw, err := io.ReadAll(io.LimitReader(r, 4<<20+1))
	r.Close()
	var m Manifest
	if err != nil || len(raw) > 4<<20 || json.Unmarshal(raw, &m) != nil || m.CreatedAt.IsZero() ||
		!versionName.MatchString(m.Application) || len(m.Files) != len(entries) {
		return Manifest{}, nil, ErrArchive
	}
	seen := make(map[string]bool, len(m.Files))
	var total int64
	for _, expected := range m.Files {
		f := entries[expected.Path]
		if f == nil || seen[expected.Path] || expected.Bytes < 1 || uint64(expected.Bytes) != f.UncompressedSize64 {
			return Manifest{}, nil, ErrArchive
		}
		if expected.Bytes > maxEntry(f.Name) || expected.Bytes > maxExpanded-total {
			return Manifest{}, nil, ErrLimit
		}
		seen[expected.Path] = true
		total += expected.Bytes
	}
	return m, entries, nil
}

func (c Codec) extractArchive(ctx context.Context, archive *os.File, dir string) (Preview, error) {
	m, entries, err := readArchive(archive)
	if err != nil {
		return Preview{}, err
	}
	if m.Format != Format || !c.Versions.Supports(m.Migrations) {
		return Preview{}, ErrVersion
	}
	p := Preview{Manifest: m}
	for _, expected := range m.Files {
		if err := extract(ctx, entries[expected.Path], dir, expected); err != nil {
			return Preview{}, err
		}
	}
	path := filepath.Join(dir, dbEntry)
	db, err := sql.Open("sqlite", SQLiteURI(path, url.Values{"mode": {"ro"}, "_pragma": {"trusted_schema(OFF)"}}))
	if err != nil {
		return Preview{}, ErrArchive
	}
	defer db.Close()
	versions, err := ReadVersions(ctx, db)
	if err != nil || versions != m.Migrations {
		return Preview{}, ErrVersion
	}
	var integrity string
	if err := db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&integrity); err != nil || integrity != "ok" {
		return Preview{}, ErrArchive
	}
	if c.VerifySchema != nil && c.VerifySchema(ctx, db, versions) != nil {
		return Preview{}, ErrArchive
	}
	invalid, err := db.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return Preview{}, ErrArchive
	}
	violations := invalid.Next()
	closeErr := invalid.Close()
	if violations || closeErr != nil || invalid.Err() != nil {
		return Preview{}, ErrArchive
	}
	for _, column := range []struct {
		table string
		out   *int
	}{{"users", &p.Users}, {"chores", &p.Chores}, {"chore_completions", &p.Completions}} {
		if err := db.QueryRowContext(ctx, "SELECT count(*) FROM "+column.table).Scan(column.out); err != nil {
			return Preview{}, ErrArchive
		}
	}
	return p, nil
}

func extract(ctx context.Context, f *zip.File, dir string, expected Entry) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	source, err := f.Open()
	if err != nil {
		return ErrArchive
	}
	defer source.Close()
	r := bufio.NewReader(source)
	header, _ := r.Peek(512)
	if !validContent(f.Name, header) {
		return ErrArchive
	}
	path := filepath.Join(dir, filepath.FromSlash(f.Name))
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	target, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(target, hash), io.LimitReader(r, expected.Bytes+1))
	closeErr := target.Close()
	if err != nil || n != expected.Bytes || hex.EncodeToString(hash.Sum(nil)) != expected.SHA256 {
		return ErrArchive
	}
	return closeErr
}
