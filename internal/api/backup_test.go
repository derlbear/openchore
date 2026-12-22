package api_test

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/liftedkilt/openchore/internal/api"
	"github.com/liftedkilt/openchore/internal/backup"
	"github.com/liftedkilt/openchore/internal/webhook"
	"github.com/liftedkilt/openchore/migrations"
)

func TestBackupPermissions(t *testing.T) {
	dir := t.TempDir()
	env := setupTestDSN(t, filepath.Join(dir, "auth.db"))
	d := webhook.NewDispatcher(env.store)
	sessions := api.NewSessionManager(testSessionSecret)
	s := &backup.Service{DB: env.db, Root: filepath.Join(dir, "backups"), Restart: func() {}}
	router, _, _ := api.NewRouter(env.store, d, api.Auth{
		Sessions: sessions, OIDC: api.NewOIDCService(env.store, sessions, d, nil), Backups: s,
	})
	env.server = httptest.NewServer(router)
	t.Cleanup(env.server.Close)
	setup := "/api/setup/restore/preview"
	// A fresh installation reaches ZIP validation without credentials.
	env.expectStatus(t, "POST", setup, nil, nil, http.StatusBadRequest).Body.Close()
	env.expectStatus(t, "POST", setup, nil, map[string]string{"Origin": "https://example.invalid"}, http.StatusForbidden).Body.Close()
	env.createAdmin(t)
	kid := env.createChild(t, "Child")
	env.expectStatus(t, "POST", setup, nil, nil, http.StatusConflict).Body.Close()
	env.expectStatus(t, "POST", "/api/setup/restore/confirm", nil, nil, http.StatusConflict).Body.Close()
	env.expectStatus(t, "GET", "/api/backup/saved", nil, nil, http.StatusUnauthorized).Body.Close()
	env.expectStatus(t, "GET", "/api/backup/download", nil, childHeaders(kid), http.StatusForbidden).Body.Close()
	env.expectStatus(t, "POST", "/api/backup/confirm", nil, childHeaders(kid), http.StatusForbidden).Body.Close()
	env.expectStatus(t, "GET", "/api/backup/status", nil, nil, http.StatusNotFound).Body.Close()
	var schedule backup.Schedule
	decodeBody(t, env.expectStatus(t, "GET", "/api/backup/schedule", nil, adminHeaders(), http.StatusOK), &schedule)
	if schedule.Frequency != "off" {
		t.Fatalf("default schedule is active: %+v", schedule)
	}
	schedule = backup.Schedule{Frequency: "weekly", Time: "09:30", KeepDays: 14}
	env.expectStatus(t, "PUT", "/api/backup/schedule", schedule, childHeaders(kid), http.StatusForbidden).Body.Close()
	env.expectStatus(t, "PUT", "/api/backup/schedule", schedule, adminHeaders(), http.StatusOK).Body.Close()
	var stored backup.Schedule
	decodeBody(t, env.expectStatus(t, "GET", "/api/backup/schedule", nil, adminHeaders(), http.StatusOK), &stored)
	if stored != schedule {
		t.Fatalf("schedule = %+v, want %+v", stored, schedule)
	}
}

func TestFreshSetupRestoreWithoutCredentials(t *testing.T) {
	dir := t.TempDir()
	source := setupTestDSN(t, filepath.Join(dir, "source.db"))
	source.createAdmin(t)
	source.createChild(t, "Previous profile")
	env := setupTestDSN(t, filepath.Join(dir, "target.db"))
	dispatcher := webhook.NewDispatcher(env.store)
	sessions := api.NewSessionManager(testSessionSecret)
	s := &backup.Service{DB: env.db, Root: filepath.Join(dir, "backups"), Restart: func() {},
		Codec: backup.Codec{Version: "test", Versions: migrations.BackupVersions(), MediaRoot: filepath.Join(dir, "media")}}
	router, _, _ := api.NewRouter(env.store, dispatcher, api.Auth{
		Sessions: sessions, OIDC: api.NewOIDCService(env.store, sessions, dispatcher, nil), Backups: s,
	})
	env.server = httptest.NewServer(router)
	t.Cleanup(env.server.Close)
	archive := filepath.Join(dir, "source.zip")
	if err := s.Codec.Create(t.Context(), source.db, archive); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	file, upload := io.Pipe()
	previewRequest := httptest.NewRequest("POST", "/api/setup/restore/preview", file)
	previewResponse := httptest.NewRecorder()
	started := make(chan struct{})
	previewRequest.Body = &notifyReadCloser{ReadCloser: previewRequest.Body, started: started}
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		router.ServeHTTP(previewResponse, previewRequest)
	}()
	defer upload.Close()
	select {
	case <-started:
	case <-finished:
		t.Fatalf("preview rejected before reading archive: %d", previewResponse.Code)
	}
	env.expectStatus(t, "POST", "/api/setup", nil, nil, http.StatusServiceUnavailable).Body.Close()
	if _, err := upload.Write(data); err != nil {
		t.Fatal(err)
	}
	upload.Close()
	<-finished
	if previewResponse.Code != http.StatusOK {
		t.Fatalf("preview = %d, %s", previewResponse.Code, previewResponse.Body.String())
	}
	var preview backup.Preview
	decodeBody(t, previewResponse.Result(), &preview)
	if preview.Users != 2 || s.Pending() {
		t.Fatalf("unexpected preview: %+v", preview)
	}
	path := "/api/setup/restore/confirm"
	env.expectStatus(t, "POST", path, map[string]any{"id": preview.ID}, nil, http.StatusConflict).Body.Close()
	env.expectStatus(t, "POST", path, map[string]any{"id": preview.ID, "confirm": true}, nil, http.StatusAccepted).Body.Close()
	if !s.Pending() {
		t.Fatal("restore was not queued")
	}
	env.expectStatus(t, "POST", "/api/setup", nil, nil, http.StatusServiceUnavailable).Body.Close()
}

type notifyReadCloser struct {
	io.ReadCloser
	started chan struct{}
}

func (r *notifyReadCloser) Read(b []byte) (int, error) {
	if r.started != nil {
		close(r.started)
		r.started = nil
	}
	return r.ReadCloser.Read(b)
}

func TestSavedBackupActions(t *testing.T) {
	dir := t.TempDir()
	env := setupTestDSN(t, filepath.Join(dir, "saved.db"))
	d := webhook.NewDispatcher(env.store)
	sessions := api.NewSessionManager(testSessionSecret)
	s := &backup.Service{DB: env.db, Root: filepath.Join(dir, "backups"), Restart: func() {},
		Codec: backup.Codec{Version: "test", Versions: migrations.BackupVersions(), MediaRoot: filepath.Join(dir, "media")}}
	router, _, _ := api.NewRouter(env.store, d, api.Auth{
		Sessions: sessions, OIDC: api.NewOIDCService(env.store, sessions, d, nil), Backups: s,
	})
	env.server = httptest.NewServer(router)
	t.Cleanup(env.server.Close)
	env.createAdmin(t)
	kid := env.createChild(t, "Child")
	path := "/api/backup/saved"
	admin := adminHeaders()
	env.expectStatus(t, "POST", path, nil, childHeaders(kid), http.StatusForbidden).Body.Close()
	env.expectStatus(t, "POST", path, nil, admin, http.StatusNoContent).Body.Close()
	var saved []backup.Saved
	decodeBody(t, env.expectStatus(t, "GET", path, nil, admin, http.StatusOK), &saved)
	if len(saved) != 1 || saved[0].Kind != "manual" || saved[0].CreatedAt.IsZero() || saved[0].Bytes <= 0 {
		t.Fatalf("manual archive was not listed with metadata: %+v", saved)
	}
	manual := saved[0]
	original, err := os.ReadFile(filepath.Join(s.Root, manual.Name))
	if err != nil {
		t.Fatal(err)
	}
	// Simulate a later automatic archive by publishing a completed ZIP using
	// the existing naming convention. A partial lookalike must stay hidden.
	env.createChild(t, "Added after backup")
	env.expectStatus(t, "POST", path, nil, admin, http.StatusNoContent).Body.Close()
	decodeBody(t, env.expectStatus(t, "GET", path, nil, admin, http.StatusOK), &saved)
	if len(saved) != 2 || saved[1].Name != manual.Name {
		t.Fatalf("expected newest first: %+v", saved)
	}
	other := strings.Replace(saved[0].Name, "manual-", "automatic-", 1)
	if err := os.Rename(filepath.Join(s.Root, saved[0].Name), filepath.Join(s.Root, other)); err != nil {
		t.Fatal(err)
	}
	incomplete := "manual-20260316T083000Z-" + strings.Repeat("a", 48) + ".zip"
	if err := os.WriteFile(filepath.Join(s.Root, incomplete), original[:len(original)/2], 0600); err != nil {
		t.Fatal(err)
	}
	decodeBody(t, env.expectStatus(t, "GET", path, nil, admin, http.StatusOK), &saved)
	if len(saved) != 2 || saved[0].Name != other || saved[0].Kind != "automatic" {
		t.Fatalf("unexpected archive list: %+v", saved)
	}
	env.expectStatus(t, "GET", path+"/"+manual.Name, nil, nil, http.StatusUnauthorized).Body.Close()
	env.expectStatus(t, "GET", path+"/"+manual.Name, nil, childHeaders(kid), http.StatusForbidden).Body.Close()
	env.expectStatus(t, "GET", path+"/%2E%2E%2F"+manual.Name, nil, admin, http.StatusNotFound).Body.Close()
	env.expectStatus(t, "GET", path+"/"+incomplete, nil, admin, http.StatusBadRequest).Body.Close()
	resp := env.expectStatus(t, "GET", path+"/"+manual.Name, nil, admin, http.StatusOK)
	download, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil || !bytes.Equal(download, original) || !strings.Contains(resp.Header.Get("Content-Disposition"), manual.Name) {
		t.Fatal("download did not return the existing ZIP")
	}
	previewPath := path + "/" + manual.Name + "/preview"
	env.expectStatus(t, "POST", previewPath, nil, childHeaders(kid), http.StatusForbidden).Body.Close()
	var preview backup.Preview
	decodeBody(t, env.expectStatus(t, "POST", previewPath, nil, admin, http.StatusOK), &preview)
	if preview.ID == "" || preview.Users != 2 || s.Pending() {
		t.Fatalf("preview did not use the saved archive: %+v", preview)
	}
	env.expectStatus(t, "POST", "/api/backup/confirm", map[string]any{"id": preview.ID}, admin, http.StatusConflict).Body.Close()
	if s.Pending() {
		t.Fatal("restore began without explicit confirmation")
	}
	env.expectStatus(t, "DELETE", path+"/"+other, nil, admin, http.StatusNoContent).Body.Close()
	env.expectStatus(t, "GET", path+"/"+other, nil, admin, http.StatusNotFound).Body.Close()
	decodeBody(t, env.expectStatus(t, "GET", path, nil, admin, http.StatusOK), &saved)
	if len(saved) != 1 || saved[0].Name != manual.Name {
		t.Fatalf("unexpected files after download and deletion: %+v", saved)
	}
	const copied = "openchore-backup.zip"
	if err := os.WriteFile(filepath.Join(s.Root, copied), original, 0600); err != nil {
		t.Fatal(err)
	}
	decodeBody(t, env.expectStatus(t, "GET", path, nil, admin, http.StatusOK), &saved)
	if len(saved) != 2 || !slices.ContainsFunc(saved, func(entry backup.Saved) bool {
		return entry.Name == copied && entry.Kind == "manual"
	}) {
		t.Fatalf("copied backup was not listed as manual: %+v", saved)
	}
	env.expectStatus(t, "GET", path+"/"+copied, nil, admin, http.StatusOK).Body.Close()
	env.expectStatus(t, "POST", "/api/backup/confirm", map[string]any{"id": preview.ID, "confirm": true}, admin, http.StatusAccepted).Body.Close()
	if !s.Pending() {
		t.Fatal("confirmed restore was not queued")
	}
}
