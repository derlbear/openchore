package backup

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type swap struct {
	Live   string
	New    string
	Old    string
	HadOld bool
}

type journal struct {
	DBStage    string
	MediaStage string
	Items      []swap
}

// ApplyPending runs before the HTTP server and background jobs start. A journal
// left by an interrupted swap is rolled back before the old database is opened.
func (s *Service) ApplyPending(ctx context.Context, open func(string) (*sql.DB, error), migrate func(*sql.DB) error) error {
	pending := filepath.Join(s.Root, ".pending")
	var req Request
	if err := readJSON(filepath.Join(pending, "request.json"), &req); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	if !idPattern.MatchString(req.ID) {
		return ErrArchive
	}
	var j journal
	if err := readJSON(filepath.Join(pending, "journal.json"), &j); err == nil {
		if _, err := os.Stat(filepath.Join(pending, "committed")); err == nil {
			return s.finish(pending, req.ID, "done", j)
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := undo(j); err != nil {
			return err
		}
		return s.finish(pending, req.ID, "failed", j)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	// Any crash while preparing files leaves the live data untouched.
	j = journal{
		DBStage:    filepath.Join(filepath.Dir(s.DBPath), ".openchore-db-"+req.ID),
		MediaStage: filepath.Join(s.Codec.MediaRoot, ".openchore-media-"+req.ID),
	}
	if err := s.prepare(ctx, pending, req, j, open, migrate); err != nil {
		return s.finish(pending, req.ID, "failed", j)
	}
	for _, spec := range []struct {
		live, name, stage string
		replacement       bool
	}{
		{s.DBPath, "main", j.DBStage, true},
		{s.DBPath + "-wal", "wal", j.DBStage, false},
		{s.DBPath + "-shm", "shm", j.DBStage, false},
		{s.DBPath + "-journal", "journal", j.DBStage, false},
		{filepath.Join(s.Codec.MediaRoot, "uploads"), "uploads", j.MediaStage, true},
		{filepath.Join(s.Codec.MediaRoot, "tts"), "tts", j.MediaStage, true},
	} {
		i := swap{Live: spec.live, Old: filepath.Join(spec.stage, "old-"+spec.name)}
		if spec.replacement {
			i.New = filepath.Join(spec.stage, "new-"+spec.name)
		}
		if _, err := os.Lstat(i.Live); err == nil {
			i.HadOld = true
		} else if !errors.Is(err, os.ErrNotExist) {
			return s.finish(pending, req.ID, "failed", j)
		}
		j.Items = append(j.Items, i)
	}
	if err := writeJSON(pending, "journal.json", j); err != nil {
		return err
	}
	return s.apply(pending, req.ID, j, os.Rename)
}

func (s *Service) apply(pending, id string, j journal, rename func(string, string) error) error {
	for _, item := range j.Items {
		if err := replace(item, rename); err != nil {
			if err := undo(j); err != nil {
				return err
			}
			return s.finish(pending, id, "failed", j)
		}
	}
	if err := writeJSON(pending, "committed", true); err != nil {
		return err
	}
	return s.finish(pending, id, "done", j)
}

func (s *Service) prepare(ctx context.Context, pending string, req Request, j journal, open func(string) (*sql.DB, error), migrate func(*sql.DB) error) error {
	// The setup endpoint also checks before accepting the archive. Check again
	// offline in case a setup request was already in flight.
	current, err := open(s.DBPath)
	if err != nil {
		return err
	}
	s.DB = current
	err = func() error {
		defer current.Close()
		if req.Setup {
			empty, err := s.Empty(ctx)
			if err != nil {
				return err
			}
			if !empty {
				return ErrNotEmpty
			}
		}
		return s.save(ctx, current, "before-restore")
	}()
	s.DB = nil
	if err != nil {
		return err
	}
	for _, stage := range []string{j.DBStage, j.MediaStage} {
		if err := os.RemoveAll(stage); err != nil {
			return err
		}
		if err := os.MkdirAll(stage, 0700); err != nil {
			return err
		}
	}
	output := filepath.Join(j.DBStage, "new-main")
	if err := copyFile(filepath.Join(pending, dbEntry), output); err != nil {
		return err
	}
	newDB, err := open(output)
	if err != nil {
		return err
	}
	err = migrate(newDB)
	closeErr := newDB.Close()
	if err := errors.Join(err, closeErr); err != nil {
		return err
	}
	if err := portable(ctx, output, randomID()); err != nil {
		return err
	}
	for _, root := range []string{"uploads", "tts"} {
		dest := filepath.Join(j.MediaStage, "new-"+root)
		if err := os.Mkdir(dest, 0750); err != nil {
			return err
		}
		src := filepath.Join(pending, "media", root)
		if err := filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
			if errors.Is(err, os.ErrNotExist) && path == src {
				return nil
			}
			if err != nil {
				return err
			}
			if path == src {
				return nil
			}
			rel, err := filepath.Rel(src, path)
			if err != nil {
				return err
			}
			dst := filepath.Join(dest, rel)
			if d.IsDir() {
				return os.Mkdir(dst, 0750)
			}
			if err := copyFile(path, dst); err != nil {
				return err
			}
			return syncDir(filepath.Dir(dst))
		}); err != nil {
			return err
		}
		if err := syncDir(dest); err != nil {
			return err
		}
	}
	return errors.Join(syncDir(j.MediaStage), syncDir(j.DBStage))
}

func replace(i swap, rename func(string, string) error) error {
	if i.HadOld {
		if err := rename(i.Live, i.Old); err != nil {
			return err
		}
	}
	if i.New != "" {
		if err := rename(i.New, i.Live); err != nil {
			return err
		}
	}
	return errors.Join(syncDir(filepath.Dir(i.Live)), syncDir(filepath.Dir(i.Old)))
}

func undo(j journal) error {
	for i := len(j.Items) - 1; i >= 0; i-- {
		item := j.Items[i]
		_, oldErr := os.Lstat(item.Old)
		if oldErr == nil {
			if err := os.RemoveAll(item.Live); err != nil {
				return err
			}
			if err := os.Rename(item.Old, item.Live); err != nil {
				return err
			}
		} else if !errors.Is(oldErr, os.ErrNotExist) {
			return oldErr
		} else if !item.HadOld && item.New != "" {
			if _, err := os.Lstat(item.New); errors.Is(err, os.ErrNotExist) {
				if err := os.RemoveAll(item.Live); err != nil {
					return err
				}
			} else if err != nil {
				return err
			}
		}
		if err := errors.Join(syncDir(filepath.Dir(item.Live)), syncDir(filepath.Dir(item.Old))); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) finish(pending, id, state string, j journal) error {
	if err := writeJSON(s.Root, ".result.json", Result{ID: id, State: state}); err != nil {
		return err
	}
	retired := filepath.Join(s.Root, ".finished-"+id)
	if err := os.Rename(pending, retired); err != nil {
		return err
	}
	if err := syncDir(s.Root); err != nil {
		return err
	}
	for _, path := range []string{j.DBStage, j.MediaStage, retired} {
		if path != "" {
			_ = os.RemoveAll(path)
		}
	}
	return nil
}

func copyFile(source, dest string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Sync(), out.Close())
}

func readJSON(path string, out any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

func writeJSON(root, name string, v any) error {
	file, err := os.CreateTemp(root, ".metadata-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(v)
	if err := errors.Join(err, file.Sync(), file.Close()); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), filepath.Join(root, name)); err != nil {
		return err
	}
	return syncDir(root)
}

func syncDir(path string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	return errors.Join(f.Sync(), f.Close())
}

func (s *Service) CleanTemporary() {
	entries, _ := os.ReadDir(s.Root)
	for _, e := range entries {
		for _, prefix := range []string{".preview-", ".snapshot-", ".download-", ".save-", ".finished-"} {
			if e.IsDir() && strings.HasPrefix(e.Name(), prefix) {
				_ = os.RemoveAll(filepath.Join(s.Root, e.Name()))
			}
		}
	}
}
