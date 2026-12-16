package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/golang-migrate/migrate/v4"
	msqlite "github.com/golang-migrate/migrate/v4/database/sqlite"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/liftedkilt/openchore/internal/api"
	"github.com/liftedkilt/openchore/internal/backup"
	"github.com/liftedkilt/openchore/internal/config"
	"github.com/liftedkilt/openchore/internal/friends"
	"github.com/liftedkilt/openchore/internal/store"
	"github.com/liftedkilt/openchore/internal/tts"
	"github.com/liftedkilt/openchore/internal/webhook"
	"github.com/liftedkilt/openchore/migrations"
)

var applicationVersion = "development"

func main() {
	if parent, err := backup.Supervise(); parent {
		if err != nil {
			log.Fatal("OpenChore worker stopped")
		}
		return
	}
	os.Exit(serve())
}

func openDatabase(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", backup.SQLiteURI(path, url.Values{
		"_foreign_keys": {"on"}, "_journal_mode": {"WAL"}, "_busy_timeout": {"5000"},
	}))
	if err == nil {
		db.SetMaxOpenConns(1)
	}
	return db, err
}

func migrateDatabase(db *sql.DB) error {
	if err := migrations.CheckVersionCeiling(db); err != nil {
		return err
	}
	if err := runMigrations(db); err != nil {
		return err
	}
	return migrations.UpFamily(db)
}

func serve() int {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "openchore.db"
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	dbPath, err := filepath.Abs(dbPath)
	if err != nil {
		log.Fatal("invalid database location")
	}
	mediaPath, err := filepath.Abs("data")
	if err != nil {
		log.Fatal("invalid media location")
	}
	restart := make(chan struct{}, 1)
	backups := &backup.Service{DBPath: dbPath, Root: filepath.Join(filepath.Dir(dbPath), "backups"),
		Codec: backup.Codec{Version: applicationVersion, Versions: migrations.BackupVersions(),
			MediaRoot: mediaPath, VerifySchema: migrations.VerifyBackupSchema},
		Restart: func() {
			select {
			case restart <- struct{}{}:
			default:
			}
		},
	}
	if err := backups.ApplyPending(ctx, openDatabase, migrateDatabase); err != nil {
		log.Fatal("could not safely finish pending database recovery")
	}
	backups.CleanTemporary()
	db, err := openDatabase(dbPath)
	if err != nil {
		log.Fatalf("failed to open database: %v", err)
	}
	defer db.Close()
	backups.DB = db
	if err := migrateDatabase(db); err != nil {
		log.Fatalf("failed to run migrations: %v", err)
	}

	s := store.New(db)

	// Load and apply config file (only populates an empty database)
	configPath := os.Getenv("CONFIG_PATH")
	if configPath == "" {
		configPath = "config/config.yaml"
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}
	if cfg != nil {
		if err := config.Apply(context.Background(), s, cfg); err != nil {
			log.Fatalf("failed to apply config: %v", err)
		}
	}

	if err := api.RetireLegacyPasscodeIfUnused(context.Background(), s); err != nil {
		log.Printf("auth: could not check legacy admin passcode: %v", err)
	}

	dispatcher := webhook.NewDispatcher(s)

	// Start background checkers
	expiryChecker := webhook.NewExpiryChecker(s, dispatcher)
	go expiryChecker.Start(ctx)
	decayChecker := webhook.NewDecayChecker(s, dispatcher)
	go decayChecker.Start(ctx)
	petChecker := webhook.NewPetChecker(s)
	petChecker.OnDeath = api.RemovePetFiles // a buried animal's pictures go with it
	go petChecker.Start(ctx)
	pointsDecayChecker := webhook.NewPointsDecayChecker(s, dispatcher)
	// POINTS_DECAY_INTERVAL shortens the decay cadence. The e2e suite sets it
	// so a decay is observable within a test run instead of 15 minutes later.
	if v := os.Getenv("POINTS_DECAY_INTERVAL"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			log.Printf("ignoring invalid POINTS_DECAY_INTERVAL %q", v)
		} else {
			pointsDecayChecker.SetInterval(d)
			log.Printf("points decay interval overridden to %s", d)
		}
	}
	go pointsDecayChecker.Start(ctx)

	// Webhook delivery log cleanup (issue #18): bounded retention for webhook_deliveries.
	deliveryCleaner := webhook.NewDeliveryCleaner(
		s,
		cfg.WebhookRetentionDays(),
		cfg.WebhookCleanupIntervalHours(),
	)
	go deliveryCleaner.Start(ctx)

	authCfg, err := config.ResolveAuth(cfg)
	if err != nil {
		log.Fatalf("invalid auth config: %v", err)
	}
	secret, err := api.LoadSessionSecret(context.Background(), s, os.Getenv("OPENCHORE_SESSION_SECRET"))
	if err != nil {
		log.Fatalf("failed to load session secret: %v", err)
	}
	sessions := api.NewSessionManager(secret)
	oidcSvc := api.NewOIDCService(s, sessions, dispatcher, authCfg)
	for _, p := range authCfg.OIDC {
		log.Printf("auth: OIDC provider %q (%s) enabled", p.ID, p.Issuer)
	}
	// Adds providers and session lengths saved under Manage → Settings.
	if err := oidcSvc.Reload(context.Background()); err != nil {
		log.Fatalf("failed to load sign-in settings: %v", err)
	}

	// Leaderboard scoring and friend-family sync (docs/friends.md).
	friendsSvc := friends.New(s)
	go friendsSvc.Start(ctx)

	router, choreHandler, reportsHandler := api.NewRouter(s, dispatcher, api.Auth{
		Sessions: sessions, OIDC: oidcSvc, Friends: friendsSvc, Backups: backups, SetupRestoreKey: os.Getenv("OPENCHORE_RESTORE_TOKEN"),
	})

	// Optional AI and read-aloud audio: off unless a base URL is set, either
	// in the environment or under Manage → Settings → AI.
	for _, legacy := range []string{"AI_ENDPOINT", "OLLAMA_ENDPOINT", "TTS_ENDPOINT"} {
		if os.Getenv(legacy) != "" {
			log.Printf("WARNING: %s is no longer used; set AI_BASE_URL / TTS_BASE_URL (with the /v1 suffix) instead — see docs/ai.md", legacy)
		}
	}
	aiServices := choreHandler.AIServices()
	aiServices.Reload(context.Background())
	go func() {
		tts.CleanOrphans(ctx, s)
		if audio := aiServices.Audio(); audio != nil {
			audio.Sync(ctx, false)
		}
	}()
	go reportsHandler.StartWeeklySummaries(ctx)
	go backups.Run(ctx)

	log.Printf("starting server on :%s", port)
	server := &http.Server{Addr: ":" + port, Handler: router, ReadHeaderTimeout: 10 * time.Second}
	exited := make(chan error, 1)
	go func() { exited <- server.ListenAndServe() }()
	code := 0
	select {
	case <-restart:
		code = backup.RestartExit
	case <-ctx.Done():
	case err := <-exited:
		log.Printf("server failed: %v", err)
		return 1
	}
	cancel()
	drain, stop := context.WithTimeout(context.Background(), 30*time.Second)
	defer stop()
	if err := server.Shutdown(drain); err != nil {
		_ = server.Close()
	}
	return code
}

func runMigrations(db *sql.DB) error {
	driver, err := msqlite.WithInstance(db, &msqlite.Config{})
	if err != nil {
		return fmt.Errorf("creating migration driver: %w", err)
	}

	source, err := iofs.New(migrations.FS, ".")
	if err != nil {
		return fmt.Errorf("creating migration source: %w", err)
	}

	m, err := migrate.NewWithInstance("iofs", source, "sqlite", driver)
	if err != nil {
		return fmt.Errorf("creating migrator: %w", err)
	}

	if err := m.Up(); err != nil && err != migrate.ErrNoChange {
		return fmt.Errorf("running migrations: %w", err)
	}

	log.Println("migrations complete")
	return nil
}
