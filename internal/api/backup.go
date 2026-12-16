package api

import (
	"crypto/subtle"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/liftedkilt/openchore/internal/backup"
)

type backupHandler struct {
	service  *backup.Service
	setupKey string
}

func (h backupHandler) routes(r chi.Router) {
	r.With(h.admin).Get("/backup/download", h.download)
	r.With(h.admin).Get("/backup/saved", h.list)
	r.With(h.admin).Post("/backup/saved", h.saveManual)
	r.With(h.admin).Get("/backup/saved/{name}", h.saved)
	r.With(h.admin).Post("/backup/saved/{name}/preview", h.previewSaved)
	r.With(h.admin).Delete("/backup/saved/{name}", h.remove)
	r.With(h.admin).Get("/backup/schedule", h.schedule)
	r.With(h.admin).Put("/backup/schedule", h.setSchedule)
	r.With(h.admin).Post("/backup/preview", h.preview(false))
	r.With(h.admin).Post("/backup/confirm", h.confirm(false))
}

func (h backupHandler) public(r chi.Router) {
	r.With(h.setupOnly).Post("/setup/restore/preview", h.preview(true))
	r.With(h.setupOnly).Post("/setup/restore/confirm", h.confirm(true))
	r.Get("/backup/status", h.status)
}

func (h backupHandler) admin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if SessionClaimsFromContext(r.Context()) == nil {
			writeError(w, http.StatusForbidden, "administrator session required")
			return
		}
		if h.service == nil {
			backupError(w, backup.ErrBusy)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h backupHandler) setupOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if h.service == nil || len(h.setupKey) < 24 ||
			subtle.ConstantTimeCompare([]byte(h.setupKey), []byte(r.Header.Get("X-OpenChore-Restore-Key"))) != 1 {
			writeJSON(w, http.StatusForbidden, map[string]string{"code": "setup_key"})
			return
		}
		empty, err := h.service.Empty(r.Context())
		if err != nil {
			backupError(w, err)
			return
		}
		if !empty {
			backupError(w, backup.ErrNotEmpty)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func backupOwner(r *http.Request, setup bool) string {
	if setup {
		return "setup"
	}
	c := SessionClaimsFromContext(r.Context())
	return fmt.Sprintf("%d:%d:%d:%d:%s:%s", c.UserID, c.Version, c.IssuedAt, c.Expires, c.Method, c.Provider)
}

func (h backupHandler) preview(setup bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		controller := http.NewResponseController(w)
		if controller.SetReadDeadline(time.Now().Add(5*time.Minute)) == nil {
			defer controller.SetReadDeadline(time.Time{})
		}
		r.Body = http.MaxBytesReader(w, r.Body, backup.MaxZIP)
		p, err := h.service.Preview(r.Context(), r.Body, backupOwner(r, setup))
		if err != nil {
			backupError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, p)
	}
}

func (h backupHandler) confirm(setup bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var req struct {
			ID      string `json:"id"`
			Confirm bool   `json:"confirm"`
		}
		if decodeJSON(r, &req) != nil || !req.Confirm {
			backupError(w, backup.ErrPreview)
			return
		}
		if h.service.Restart == nil {
			backupError(w, backup.ErrBusy)
			return
		}
		if err := h.service.Confirm(r.Context(), req.ID, backupOwner(r, setup), setup); err != nil {
			backupError(w, err)
			return
		}
		writeJSON(w, http.StatusAccepted, backup.Result{ID: req.ID, State: "pending"})
		h.service.Restart()
	}
}

func (h backupHandler) status(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if h.service == nil {
		backupError(w, backup.ErrMissing)
		return
	}
	result, err := h.service.Status(r.Header.Get("X-OpenChore-Restore-ID"))
	if err != nil {
		backupError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h backupHandler) download(w http.ResponseWriter, r *http.Request) {
	path, cleanup, err := h.service.Download(r.Context())
	if err != nil {
		backupError(w, err)
		return
	}
	defer cleanup()
	f, err := os.Open(path)
	if err != nil {
		backupError(w, err)
		return
	}
	defer f.Close()
	serveBackup(w, r, f, "openchore-backup.zip")
}

func (h backupHandler) list(w http.ResponseWriter, r *http.Request) {
	list, err := h.service.List()
	if err != nil {
		backupError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h backupHandler) saveManual(w http.ResponseWriter, r *http.Request) {
	if err := h.service.SaveManual(r.Context()); err != nil {
		backupError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h backupHandler) previewSaved(w http.ResponseWriter, r *http.Request) {
	p, err := h.service.PreviewSaved(r.Context(), chi.URLParam(r, "name"), backupOwner(r, false))
	if err != nil {
		backupError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (h backupHandler) saved(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	f, err := h.service.Open(name)
	if err != nil {
		backupError(w, err)
		return
	}
	defer f.Close()
	serveBackup(w, r, f, name)
}

func serveBackup(w http.ResponseWriter, r *http.Request, f *os.File, name string) {
	info, err := f.Stat()
	if err != nil {
		backupError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, name, info.ModTime(), f)
}

func (h backupHandler) remove(w http.ResponseWriter, r *http.Request) {
	if err := h.service.Delete(chi.URLParam(r, "name")); err != nil {
		backupError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h backupHandler) schedule(w http.ResponseWriter, r *http.Request) {
	value, err := h.service.Schedule(r.Context())
	if err != nil {
		backupError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func (h backupHandler) setSchedule(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var value backup.Schedule
	if decodeJSON(r, &value) != nil || !value.Valid() {
		writeJSON(w, http.StatusBadRequest, map[string]string{"code": "schedule"})
		return
	}
	if err := h.service.SetSchedule(r.Context(), value); err != nil {
		backupError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func backupError(w http.ResponseWriter, err error) {
	status, code := http.StatusInternalServerError, "error"
	var max *http.MaxBytesError
	switch {
	case errors.Is(err, backup.ErrLimit), errors.As(err, &max):
		status, code = http.StatusRequestEntityTooLarge, "limit"
	case errors.Is(err, backup.ErrArchive):
		status, code = http.StatusBadRequest, "archive"
	case errors.Is(err, backup.ErrVersion):
		status, code = http.StatusBadRequest, "version"
	case errors.Is(err, backup.ErrBusy):
		status, code = http.StatusServiceUnavailable, "busy"
	case errors.Is(err, backup.ErrPreview):
		status, code = http.StatusConflict, "preview"
	case errors.Is(err, backup.ErrNotEmpty):
		status, code = http.StatusConflict, "not_empty"
	case errors.Is(err, backup.ErrMissing):
		status, code = http.StatusNotFound, "missing"
	}
	writeJSON(w, status, map[string]string{"code": code})
}
