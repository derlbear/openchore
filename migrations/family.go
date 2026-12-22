package migrations

import (
	"database/sql"
	"embed"
	"errors"
	"fmt"

	"github.com/golang-migrate/migrate/v4"
	msqlite "github.com/golang-migrate/migrate/v4/database/sqlite"
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

//go:embed family/*.sql
var familyFS embed.FS

// UpFamily runs after the upstream migrations, with an independent version table.
func UpFamily(db *sql.DB) error {
	driver, err := msqlite.WithInstance(db, &msqlite.Config{MigrationsTable: "family_schema_migrations"})
	if err != nil {
		return fmt.Errorf("family migration driver: %w", err)
	}
	source, err := iofs.New(familyFS, "family")
	if err != nil {
		return fmt.Errorf("family migration source: %w", err)
	}
	m, err := migrate.NewWithInstance("iofs", source, "sqlite", driver)
	if err != nil {
		return fmt.Errorf("family migrator: %w", err)
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("family migrations: %w", err)
	}
	return nil
}
