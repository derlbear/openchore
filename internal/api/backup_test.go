package api_test

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/liftedkilt/openchore/internal/api"
	"github.com/liftedkilt/openchore/internal/backup"
	"github.com/liftedkilt/openchore/internal/webhook"
)

func TestBackupPermissions(t *testing.T) {
	dir := t.TempDir()
	env := setupTestDSN(t, filepath.Join(dir, "auth.db"))
	d := webhook.NewDispatcher(env.store)
	sessions := api.NewSessionManager(testSessionSecret)
	s := &backup.Service{DB: env.db, Root: filepath.Join(dir, "backups"), Restart: func() {}}
	key := strings.Repeat("x", 28)
	router, _, _ := api.NewRouter(env.store, d, api.Auth{
		Sessions: sessions, OIDC: api.NewOIDCService(env.store, sessions, d, nil), Backups: s, SetupRestoreKey: key,
	})
	env.server = httptest.NewServer(router)
	t.Cleanup(env.server.Close)
	setup := "/api/setup/restore/preview"
	env.expectStatus(t, "POST", setup, nil, nil, http.StatusForbidden).Body.Close()
	headers := map[string]string{"X-OpenChore-Restore-Key": key}
	// With the key and an empty database, the request reaches ZIP validation.
	env.expectStatus(t, "POST", setup, nil, headers, http.StatusBadRequest).Body.Close()
	env.createAdmin(t)
	kid := env.createChild(t, "Child")
	env.expectStatus(t, "POST", setup, nil, headers, http.StatusConflict).Body.Close()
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
