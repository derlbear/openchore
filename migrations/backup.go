package migrations

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"reflect"
	"strconv"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	msqlite "github.com/golang-migrate/migrate/v4/database/sqlite"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/liftedkilt/openchore/internal/backup"
)

func BackupVersions() backup.Versions {
	return backup.Versions{Upstream: last(FS, "."), Family: last(familyFS, "family")}
}

func last(files fs.FS, dir string) int {
	entries, _ := fs.ReadDir(files, dir)
	latest := 0
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".up.sql") {
			prefix, _, _ := strings.Cut(entry.Name(), "_")
			n, _ := strconv.Atoi(prefix)
			latest = max(n, latest)
		}
	}
	return latest
}

// Reject newer or interrupted migrations before opening the application.
func CheckVersionCeiling(db *sql.DB) error {
	v := BackupVersions()
	for _, p := range []struct {
		table   string
		current int
	}{{"schema_migrations", v.Upstream}, {"family_schema_migrations", v.Family}} {
		var exists bool
		if err := db.QueryRow("SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name=?)", p.table).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			continue
		}
		var n int
		var dirty bool
		err := db.QueryRow("SELECT version,dirty FROM "+p.table).Scan(&n, &dirty)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if n > p.current || dirty {
			return backup.ErrVersion
		}
	}
	return nil
}

// VerifyBackupSchema rejects unexpected schema objects, including triggers
// introduced in a modified archive with recomputed hashes.
func VerifyBackupSchema(ctx context.Context, db *sql.DB, v backup.Versions) error {
	ref, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return err
	}
	defer ref.Close()
	ref.SetMaxOpenConns(1)
	for _, src := range []struct {
		files      fs.FS
		dir, table string
		version    int
	}{
		{FS, ".", "schema_migrations", v.Upstream},
		{familyFS, "family", "family_schema_migrations", v.Family},
	} {
		driver, err := msqlite.WithInstance(ref, &msqlite.Config{MigrationsTable: src.table})
		if err != nil {
			return err
		}
		source, err := iofs.New(src.files, src.dir)
		if err != nil {
			return err
		}
		m, err := migrate.NewWithInstance("iofs", source, "sqlite", driver)
		if err != nil {
			return err
		}
		if err := m.Migrate(uint(src.version)); err != nil && !errors.Is(err, migrate.ErrNoChange) {
			return err
		}
	}
	known, err := schema(ctx, ref)
	if err != nil {
		return err
	}
	found, err := schema(ctx, db)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(found, known) {
		return backup.ErrArchive
	}
	return nil
}

func schema(ctx context.Context, db *sql.DB) ([][4]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT type,name,tbl_name,COALESCE(sql,'') FROM sqlite_schema
		WHERE name NOT LIKE 'sqlite_stat%' ORDER BY type,name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out [][4]string
	for rows.Next() {
		var row [4]string
		if err := rows.Scan(&row[0], &row[1], &row[2], &row[3]); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
