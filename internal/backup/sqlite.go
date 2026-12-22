package backup

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"path/filepath"

	"modernc.org/sqlite"
)

type Versions struct {
	Upstream int `json:"upstream"`
	Family   int `json:"family"`
}

func SQLiteURI(path string, options url.Values) string {
	path, _ = filepath.Abs(path)
	path = filepath.ToSlash(path)
	if path[0] != '/' {
		path = "/" + path
	}
	return (&url.URL{Scheme: "file", Path: path, RawQuery: options.Encode()}).String()
}

func Snapshot(ctx context.Context, db *sql.DB, destination string) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	return conn.Raw(func(driver any) error {
		source, ok := driver.(interface {
			NewBackup(string) (*sqlite.Backup, error)
		})
		if !ok {
			return errors.New("sqlite backup unavailable")
		}
		copy, err := source.NewBackup(SQLiteURI(destination, nil))
		if err != nil {
			return err
		}
		for {
			if err = ctx.Err(); err != nil {
				break
			}
			var more bool
			more, err = copy.Step(128)
			if err != nil || !more {
				break
			}
		}
		return errors.Join(err, copy.Finish())
	})
}

func ReadVersions(ctx context.Context, db *sql.DB) (Versions, error) {
	var v Versions
	for _, entry := range []struct {
		table string
		out   *int
	}{{"schema_migrations", &v.Upstream}, {"family_schema_migrations", &v.Family}} {
		var dirty bool
		var count int
		if err := db.QueryRowContext(ctx, "SELECT count(*) FROM "+entry.table).Scan(&count); err != nil || count != 1 {
			return Versions{}, ErrVersion
		}
		if err := db.QueryRowContext(ctx, "SELECT version,dirty FROM "+entry.table).Scan(entry.out, &dirty); err != nil || dirty || *entry.out < 1 {
			return Versions{}, ErrVersion
		}
	}
	return v, nil
}

func (v Versions) Supports(source Versions) bool {
	return source.Upstream >= 32 && source.Upstream <= v.Upstream && source.Family >= 1 && source.Family <= v.Family
}

func portable(ctx context.Context, path, epoch string) error {
	db, err := sql.Open("sqlite", SQLiteURI(path, url.Values{"_pragma": {"trusted_schema(OFF)"}}))
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(ctx, "PRAGMA journal_mode=DELETE; PRAGMA secure_delete=ON"); err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, q := range []string{
		`DELETE FROM app_settings WHERE key IN ('session_secret','family_restore_epoch','ai_api_key','ai_base_url','tts_api_key','tts_base_url','discord_webhook_url','friends_hub_key','friends_hub_url','base_url','public_url')`,
		`UPDATE oidc_providers SET client_secret=''`,
		`UPDATE webhooks SET url='',secret='',active=0`,
		`DELETE FROM webhook_deliveries`,
		`UPDATE api_tokens SET revoked=1`,
		`UPDATE chore_triggers SET enabled=0,uuid=lower(hex(randomblob(16)))`,
		`UPDATE friend_links SET status='ended',token='',secret='',invite='',last_error=''`,
		`DELETE FROM friend_unlinks`,
	} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	if epoch != "" {
		if _, err := tx.ExecContext(ctx, "INSERT INTO app_settings(key,value) VALUES ('family_restore_epoch',?)", epoch); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "VACUUM")
	return err
}
