package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/liftedkilt/openchore/internal/config"
)

func (h *AdminHandler) PreviewConfigImport(w http.ResponseWriter, r *http.Request) {
	h.configImport(w, r, false)
}

func (h *AdminHandler) ConfirmConfigImport(w http.ResponseWriter, r *http.Request) {
	h.configImport(w, r, true)
}

func (h *AdminHandler) configImport(w http.ResponseWriter, r *http.Request, confirm bool) {
	w.Header().Set("Cache-Control", "no-store")
	if SessionClaimsFromContext(r.Context()) == nil {
		writeError(w, http.StatusForbidden, "an administrator session is required")
		return
	}
	var req struct {
		YAML     string   `json:"yaml"`
		Sections []string `json:"sections"`
		Mode     string   `json:"mode"`
		Token    string   `json:"token"`
	}
	// JSON escapes can expand a byte to six characters.
	r.Body = http.MaxBytesReader(w, r.Body, 6*config.MaxYAMLBytes+8192)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&req)
	if err == nil {
		var extra json.RawMessage
		if trailing := decoder.Decode(&extra); !errors.Is(trailing, io.EOF) {
			err = trailing
			if err == nil {
				err = errors.New("invalid request")
			}
		}
	}
	var limit *http.MaxBytesError
	if errors.As(err, &limit) || len(req.YAML) > config.MaxYAMLBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, config.FieldError{Path: "yaml", Code: "too_large"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, config.FieldError{Path: "yaml", Code: "invalid_request"})
		return
	}
	var result config.Preview
	if confirm {
		result, err = config.ConfirmImport(r.Context(), h.store, []byte(req.YAML), req.Sections, req.Mode, req.Token)
	} else {
		result, err = config.InspectImport(r.Context(), h.store, []byte(req.YAML), req.Sections, req.Mode)
	}
	var field *config.FieldError
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, result)
	case errors.As(err, &field):
		writeJSON(w, http.StatusBadRequest, field)
	case errors.Is(err, config.ErrStalePreview), errors.Is(err, config.ErrConflicts):
		writeJSON(w, http.StatusConflict, config.FieldError{Path: "yaml", Code: "stale_preview"})
	case errors.Is(err, config.ErrBackup):
		writeJSON(w, http.StatusInternalServerError, config.FieldError{Path: "yaml", Code: "backup_failed"})
	default:
		writeJSON(w, http.StatusInternalServerError, config.FieldError{Path: "yaml", Code: "import_failed"})
	}
}
