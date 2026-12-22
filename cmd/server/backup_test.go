package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/liftedkilt/openchore/internal/api"
	"github.com/liftedkilt/openchore/internal/backup"
	"github.com/liftedkilt/openchore/internal/model"
	"github.com/liftedkilt/openchore/internal/store"
	"github.com/liftedkilt/openchore/migrations"
)

func testBackup(t *testing.T, dir string) *backup.Service {
	t.Helper()
	path := filepath.Join(dir, "db.sqlite")
	db, err := openDatabase(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := migrateDatabase(db); err != nil {
		t.Fatal(err)
	}
	return &backup.Service{DB: db, DBPath: path, Root: filepath.Join(dir, "backups"), Codec: backup.Codec{
		Version: "test", Versions: migrations.BackupVersions(), MediaRoot: filepath.Join(dir, "media"), VerifySchema: migrations.VerifyBackupSchema,
	}}
}

func TestBackupRestorePreservesHousehold(t *testing.T) {
	ctx := t.Context()
	source, target := testBackup(t, t.TempDir()), testBackup(t, t.TempDir())
	_, err := source.DB.Exec(`
		INSERT INTO users (id,name,role,pin_hash,pin_length) VALUES(5,'Parent','admin','fixture-hash',4),(6,'Child','child','',0);
		INSERT INTO app_settings(key,value) VALUES ('pets_enabled','true'),('family_pet_mode','separate'),('ai_api_key','fixture-external-key');
		INSERT INTO chores(id,title,created_by) VALUES(8,'Sweep',5);
		INSERT INTO chore_schedules(id,chore_id,assigned_to,day_of_week) VALUES(7,8,6,1);
		INSERT INTO chore_completions(id,chore_schedule_id,completed_by,completion_date) VALUES(9,7,6,'2026-03-16');
		INSERT INTO point_transactions(user_id,amount,reason,reference_id) VALUES(6,7,'chore_complete',9);
		INSERT INTO rewards(id,name,cost,created_by) VALUES(4,'Book',2,5);
		INSERT INTO reward_redemptions(reward_id,user_id,points_spent) VALUES(4,6,2);
		INSERT INTO user_streaks(user_id,current_streak,longest_streak) VALUES(6,4,5);
		INSERT INTO pets(id,user_id,name,last_day_checked) VALUES(3,6,'Dog','2026-03-16');
		INSERT INTO pet_items(pet_id,item) VALUES(3,'straw_hat');
	`)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	today := now.Format(model.DateFormat)
	plan := model.FamilyTaskPlan{ChoreID: 8, Mode: model.TaskIndividual, Anchor: today, ActiveFrom: today, Target: 2,
		Members: []model.FamilyTaskMember{{UserID: 6, Points: 2}}}
	s := store.New(source.DB)
	if err := s.CreateFamilyTaskPlan(ctx, &plan); err != nil {
		t.Fatal(err)
	}
	if err := s.ActOnFamilyTask(ctx, plan.Members[0].ScheduleID, 6, false, model.FamilyTaskAction{
		Action: "submit", Date: today, WindowStart: today, Slot: 1,
	}, now); err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{source.Codec.MediaRoot, target.Codec.MediaRoot} {
		if err := os.MkdirAll(filepath.Join(root, "uploads"), 0750); err != nil {
			t.Fatal(err)
		}
	}
	photo := []byte{0x89, 'P', 'N', 'G', 13, 10, 26, 10, 1}
	if err := os.WriteFile(filepath.Join(source.Codec.MediaRoot, "uploads", "1_upload.png"), photo, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source.Codec.MediaRoot, "uploads", "debug.log"), []byte("exclude"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target.Codec.MediaRoot, "uploads", "2_upload.png"), photo, 0600); err != nil {
		t.Fatal(err)
	}
	envSecret := strings.Repeat("x", 40)
	oldSecret, err := api.LoadSessionSecret(ctx, store.New(target.DB), envSecret)
	if err != nil {
		t.Fatal(err)
	}
	path, cleanup, err := source.Download(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	input, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	p, err := target.Preview(ctx, input, "setup")
	input.Close()
	if err != nil {
		t.Fatal(err)
	}
	if p.Users != 2 || p.Chores != 1 || p.Completions != 2 {
		t.Fatalf("unexpected preview: %+v", p)
	}
	if err := target.Confirm(ctx, p.ID, "another session", true); !errors.Is(err, backup.ErrPreview) {
		t.Fatalf("other session: %v", err)
	}
	if err := target.Confirm(ctx, p.ID, "setup", true); !errors.Is(err, backup.ErrNotEmpty) {
		t.Fatalf("setup restore should reject an installation with media: %v", err)
	}
	input, err = os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	p, err = target.Preview(ctx, input, "admin-session")
	input.Close()
	if err != nil {
		t.Fatal(err)
	}
	if err := target.Confirm(ctx, p.ID, "admin-session", false); err != nil {
		t.Fatal(err)
	}
	if err := target.DB.Close(); err != nil {
		t.Fatal(err)
	}
	// Startup uses a fresh service after the previous server process exited.
	target.DB = nil
	if err := target.ApplyPending(ctx, openDatabase, migrateDatabase); err != nil {
		t.Fatal(err)
	}
	result, err := target.Status(p.ID)
	if err != nil || result.State != "done" {
		t.Fatalf("restore result: %+v, %v", result, err)
	}
	db, err := openDatabase(target.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var pin string
	if err := db.QueryRow("SELECT pin_hash FROM users WHERE id=5").Scan(&pin); err != nil || pin != "fixture-hash" {
		t.Fatalf("missing PIN hash: %v", err)
	}
	for sql, want := range map[string]int{
		"SELECT count(*) FROM chore_completions WHERE id=9":                 1,
		"SELECT sum(amount) FROM point_transactions WHERE user_id=6":        9,
		"SELECT sum(amount) FROM family_pet_point_entries WHERE user_id=6":  9,
		"SELECT count(*) FROM family_task_attempts WHERE status='approved'": 1,
		"SELECT count(*) FROM reward_redemptions":                           1,
		"SELECT longest_streak FROM user_streaks WHERE user_id=6":           5,
		"SELECT count(*) FROM pet_items WHERE pet_id=3":                     1,
		"SELECT count(*) FROM app_settings WHERE key='ai_api_key'":          0,
	} {
		var got int
		if err := db.QueryRow(sql).Scan(&got); err != nil || got != want {
			t.Errorf("%s = %d, want %d, %v", sql, got, want, err)
		}
	}
	newSecret, err := api.LoadSessionSecret(ctx, store.New(db), envSecret)
	if err != nil || bytes.Equal(oldSecret, newSecret) {
		t.Fatalf("session secret was not rotated: %v", err)
	}
	found, err := os.ReadFile(filepath.Join(target.Codec.MediaRoot, "uploads", "1_upload.png"))
	if err != nil || !bytes.Equal(found, photo) {
		t.Fatalf("media not restored: %v", err)
	}
	for _, name := range []string{"2_upload.png", "debug.log"} {
		if _, err := os.Stat(filepath.Join(target.Codec.MediaRoot, "uploads", name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("unexpected media %s: %v", name, err)
		}
	}
	list, err := target.List()
	if err != nil || len(list) != 1 || !strings.HasPrefix(list[0].Name, "before-restore-") {
		t.Fatalf("pre-restore backup: %v %v", list, err)
	}
}

func TestBackupRejectsModifiedArchivesAndNewerSchema(t *testing.T) {
	s := testBackup(t, t.TempDir())
	if _, err := s.DB.Exec("INSERT INTO users(name,role) VALUES ('Parent','admin')"); err != nil {
		t.Fatal(err)
	}
	path, cleanup, err := s.Download(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	for _, tc := range []struct {
		name string
		edit func(*backup.Manifest)
		add  string
		want error
	}{
		{"traversal", nil, "../outside", backup.ErrArchive},
		{"invalid file", nil, "media/uploads/script.html", backup.ErrArchive},
		{"checksum", func(m *backup.Manifest) { m.Files[0].SHA256 = strings.Repeat("f", 64) }, "", backup.ErrArchive},
		{"new upstream", func(m *backup.Manifest) { m.Migrations.Upstream++ }, "", backup.ErrVersion},
		{"new fork", func(m *backup.Manifest) { m.Migrations.Family++ }, "", backup.ErrVersion},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := changeArchive(t, path, tc.edit, tc.add)
			if _, err := s.Preview(t.Context(), bytes.NewReader(raw), "setup"); !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
	if _, err := s.DB.Exec("CREATE TABLE unexpected_data(value TEXT)"); err != nil {
		t.Fatal(err)
	}
	changed, cleanChanged, err := s.Download(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer cleanChanged()
	f, err := os.Open(changed)
	if err != nil {
		t.Fatal(err)
	}
	_, previewErr := s.Preview(t.Context(), f, "setup")
	f.Close()
	if !errors.Is(previewErr, backup.ErrArchive) {
		t.Fatalf("valid checksums must not admit an unexpected schema: %v", previewErr)
	}
	if _, err := s.DB.Exec("UPDATE family_schema_migrations SET version=999"); err != nil {
		t.Fatal(err)
	}
	if err := migrations.CheckVersionCeiling(s.DB); !errors.Is(err, backup.ErrVersion) {
		t.Fatalf("expected startup version refusal, got %v", err)
	}
}

func changeArchive(t *testing.T, path string, edit func(*backup.Manifest), add string) []byte {
	t.Helper()
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, f := range z.File {
		in, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(in)
		in.Close()
		if err != nil {
			t.Fatal(err)
		}
		if f.Name == "manifest.json" && edit != nil {
			var manifest backup.Manifest
			if err := json.Unmarshal(data, &manifest); err != nil {
				t.Fatal(err)
			}
			edit(&manifest)
			data, err = json.Marshal(manifest)
			if err != nil {
				t.Fatal(err)
			}
		}
		out, err := writer.Create(f.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := out.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if add != "" {
		f, err := writer.Create(add)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(f, "extra")
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}
