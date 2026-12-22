package api_test

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/liftedkilt/openchore/internal/config"
	"github.com/liftedkilt/openchore/internal/model"
)

func TestConfigImportPreservesHousehold(t *testing.T) {
	dir := t.TempDir()
	env := setupTestDSN(t, filepath.Join(dir, "test.db")+"?_foreign_keys=on&_busy_timeout=5000")
	env.createAdmin(t)
	kid := env.createChild(t, "Kid")
	schedule := env.createScheduledChore(t, "Room", kid, map[string]any{"category": "required", "points_value": 4})
	ctx := t.Context()
	if err := env.store.SetPetMode(ctx, model.PetModeSeparate); err != nil {
		t.Fatal(err)
	}
	if _, err := env.store.SetPetSettings(ctx, true, nil); err != nil {
		t.Fatal(err)
	}
	date := time.Now().Format(model.DateFormat)
	env.expectStatus(t, "POST", fmt.Sprintf("/api/schedules/%d/complete", schedule), map[string]string{"completion_date": date}, childHeaders(kid), http.StatusCreated).Body.Close()
	if _, err := env.db.Exec("UPDATE users SET pin_hash='test-hash' WHERE id=?", kid); err != nil {
		t.Fatal(err)
	}
	var choreID int64
	if err := env.db.QueryRow("SELECT chore_id FROM chore_schedules WHERE id=?", schedule).Scan(&choreID); err != nil {
		t.Fatal(err)
	}
	var origin string
	if err := env.db.QueryRow("SELECT id FROM family_config_origin").Scan(&origin); err != nil {
		t.Fatal(err)
	}
	body := map[string]any{
		"yaml": fmt.Sprintf(`origin: "%s"
users:
  - id: %d
    name: Kid
    age: 11
    pin: "3841"
  - name: New child
chores:
  - id: %d
    title: Room renamed
    points: 99
    schedules:
      - id: %d
        assign_to: Kid
        due_by: "18:30"
family_tablet:
  idle_seconds: 30
`, origin, kid, choreID, schedule),
		"mode": "update", "sections": []string{"users", "chores", "settings"},
	}
	previewPath, confirmPath := "/api/admin/import-config/preview", "/api/admin/import-config/confirm"
	env.expectStatus(t, "POST", previewPath, body, childHeaders(kid), http.StatusForbidden).Body.Close()
	env.expectStatus(t, "POST", confirmPath, body, childHeaders(kid), http.StatusForbidden).Body.Close()
	readPreview := func() config.Preview {
		t.Helper()
		resp := env.expectStatus(t, "POST", previewPath, body, adminHeaders(), http.StatusOK)
		raw, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || strings.Contains(string(raw), `"3841"`) || strings.Contains(string(raw), "test-hash") {
			t.Fatal("preview exposed a PIN or could not be read")
		}
		var result config.Preview
		if err := json.Unmarshal(raw, &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	first := readPreview()
	if first.Token == "" {
		t.Fatalf("no preview token: %+v", first)
	}
	original, err := env.store.GetChore(ctx, choreID)
	if err != nil || original.PointsValue != 4 {
		t.Fatalf("preview wrote the chore: %+v, %v", original, err)
	}
	if err := env.store.SetSetting(ctx, "tts_voice", "different"); err != nil {
		t.Fatal(err)
	}
	body["token"] = first.Token
	env.expectStatus(t, "POST", confirmPath, body, adminHeaders(), http.StatusConflict).Body.Close()
	body["token"] = readPreview().Token
	env.expectStatus(t, "POST", confirmPath, body, adminHeaders(), http.StatusOK).Body.Close()
	match, err := filepath.Glob(filepath.Join(dir, "config-backup-*", "openchore.db"))
	if err != nil || len(match) != 1 {
		t.Fatalf("expected one backup: %v, %v", match, err)
	}
	backup, err := sql.Open("sqlite", match[0])
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { backup.Close() })
	var oldPoints int
	if err := backup.QueryRow("SELECT points_value FROM chores WHERE id=?", choreID).Scan(&oldPoints); err != nil || oldPoints != 4 {
		t.Fatalf("backup does not contain the previous config: %d, %v", oldPoints, err)
	}
	after, err := env.store.GetChore(ctx, choreID)
	if err != nil || after.Title != "Room renamed" || after.PointsValue != 99 || after.Category != "required" {
		t.Fatalf("chore update lost the ID or unspecified field: %+v, %v", after, err)
	}
	var pinHash string
	var completed int
	if err := env.db.QueryRow(`SELECT pin_hash,(SELECT COUNT(*) FROM chore_completions WHERE chore_schedule_id=?)
		FROM users WHERE id=?`, schedule, kid).Scan(&pinHash, &completed); err != nil || pinHash != "test-hash" || completed != 1 {
		t.Fatalf("profile credential or completion changed: matches=%v, completions=%d, %v", pinHash == "test-hash", completed, err)
	}
	balance, err := env.store.GetPointBalance(ctx, int64(kid))
	if err != nil || balance != 4 {
		t.Fatalf("ordinary points changed: %d, %v", balance, err)
	}
	wallet, err := env.store.PetPoints(ctx, int64(kid))
	if err != nil || wallet == nil || wallet.Balance != 4 {
		t.Fatalf("pet points changed: %+v, %v", wallet, err)
	}
	second := readPreview()
	for _, change := range second.Changes {
		if change.Status != "unchanged" {
			t.Errorf("repeated import would mutate %s (%s)", change.Path, change.Status)
		}
	}
	body["token"] = second.Token
	env.expectStatus(t, "POST", confirmPath, body, adminHeaders(), http.StatusOK).Body.Close()
	var count int
	if err := env.db.QueryRow("SELECT COUNT(*) FROM users WHERE name='New child'").Scan(&count); err != nil || count != 1 {
		t.Fatalf("repeated import created duplicates: %d, %v", count, err)
	}
}

func TestConfigImportRejectsInvalidAndRollsBack(t *testing.T) {
	dir := t.TempDir()
	env := setupTestDSN(t, filepath.Join(dir, "test.db")+"?_foreign_keys=on")
	env.createAdmin(t)
	env.createChild(t, "Ambiguous")
	if _, err := env.db.Exec("INSERT INTO users(name) VALUES ('Ambiguous')"); err != nil {
		t.Fatal(err)
	}
	body := map[string]any{"mode": "update", "sections": []string{"users"}}
	previewPath, confirmPath := "/api/admin/import-config/preview", "/api/admin/import-config/confirm"
	for _, invalid := range []struct{ yaml, field string }{
		{"users: &profiles []\n", "users"},
		{"users: []\n---\nusers: []\n", "yaml"},
		{"users:\n  - name: Kid\n    wrong_field: do-not-echo\n", "users[1].wrong_field"},
		{"farm:\n  mode: do-not-echo\n", "farm.mode"},
		{"settings:\n  unknown_setting: do-not-echo\n", "settings.unknown_setting"},
	} {
		body["yaml"] = invalid.yaml
		var problem config.FieldError
		decodeBody(t, env.expectStatus(t, "POST", previewPath, body, adminHeaders(), http.StatusBadRequest), &problem)
		if problem.Path != invalid.field || strings.Contains(problem.Error(), "do-not-echo") {
			t.Errorf("unexpected field error: %+v", problem)
		}
	}
	body["yaml"] = strings.Repeat("x", config.MaxYAMLBytes+1)
	env.expectStatus(t, "POST", previewPath, body, adminHeaders(), http.StatusRequestEntityTooLarge).Body.Close()
	body["yaml"] = "users:\n  - name: Ambiguous\n    age: 10\n"
	var preview config.Preview
	decodeBody(t, env.expectStatus(t, "POST", previewPath, body, adminHeaders(), http.StatusOK), &preview)
	if preview.Token != "" || len(preview.Changes) != 1 || preview.Changes[0].Status != "conflict" {
		t.Fatalf("ambiguous profile was not reported: %+v", preview)
	}

	// Only the confirmed write sets the new PIN hash.
	if _, err := env.db.Exec(`CREATE TRIGGER reject_config_insert BEFORE INSERT ON users
		WHEN NEW.pin_hash <> '' BEGIN SELECT RAISE(ABORT, 'test rejection'); END`); err != nil {
		t.Fatal(err)
	}
	body["yaml"] = "users:\n  - name: First child\n  - name: Second child\n    pin: '1426'\n"
	decodeBody(t, env.expectStatus(t, "POST", previewPath, body, adminHeaders(), http.StatusOK), &preview)
	body["token"] = preview.Token
	env.expectStatus(t, "POST", confirmPath, body, adminHeaders(), http.StatusInternalServerError).Body.Close()
	var count int
	if err := env.db.QueryRow("SELECT COUNT(*) FROM users WHERE name LIKE '% child'").Scan(&count); err != nil || count != 0 {
		t.Fatalf("a partial import was committed: %d, %v", count, err)
	}
	if matches, err := filepath.Glob(filepath.Join(dir, "config-backup-*")); err != nil || len(matches) != 0 {
		t.Fatalf("failed import left an unused backup: %v, %v", matches, err)
	}
}

func TestConfigImportRequiresBackup(t *testing.T) {
	env := setupTest(t)
	env.createAdmin(t)
	body := map[string]any{
		"yaml": "users:\n  - name: Child under test\n", "mode": "update", "sections": []string{"users"},
	}
	var preview config.Preview
	decodeBody(t, env.expectStatus(t, "POST", "/api/admin/import-config/preview", body, adminHeaders(), http.StatusOK), &preview)
	body["token"] = preview.Token
	var field config.FieldError
	decodeBody(t, env.expectStatus(t, "POST", "/api/admin/import-config/confirm", body, adminHeaders(), http.StatusInternalServerError), &field)
	if field.Code != "backup_failed" {
		t.Fatalf("unexpected backup error: %+v", field)
	}
	var count int
	if err := env.db.QueryRow("SELECT COUNT(*) FROM users WHERE name='Child under test'").Scan(&count); err != nil || count != 0 {
		t.Fatalf("import wrote data without a backup: %d, %v", count, err)
	}
}
