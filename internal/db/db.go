// Package db opens the SQLite database and keeps its schema up to date.
package db

import (
	"database/sql"
	"fmt"
	"io/fs"
	"log"
	"sort"

	"github.com/KhaledMahmudRiad-105/project250/migrations"

	_ "modernc.org/sqlite" // registers the "sqlite" driver
)

// DSN builds the connection string. The pragmas are part of the DSN so that
// EVERY pooled connection gets them, not just the first one:
//   - foreign_keys(1): enforce REFERENCES constraints
//   - busy_timeout(5000): wait up to 5s instead of failing when the DB is busy
//   - journal_mode(WAL): readers do not block the writer
func DSN(path string) string {
	return "file:" + path +
		"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"
}

// Open connects to the database file and runs any pending migrations.
func Open(path string) (*sql.DB, error) {
	database, err := sql.Open("sqlite", DSN(path))
	if err != nil {
		return nil, err
	}

	if err := database.Ping(); err != nil {
		database.Close()
		return nil, err
	}

	if err := Migrate(database); err != nil {
		database.Close()
		return nil, err
	}

	return database, nil
}

// Migrate runs every migrations/NNN_*.sql file that is not yet recorded in
// schema_migrations. Each file runs inside its own transaction.
func Migrate(database *sql.DB) error {
	_, err := database.Exec(`
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version TEXT PRIMARY KEY,
			applied_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`)
	if err != nil {
		return fmt.Errorf("creating schema_migrations: %w", err)
	}

	names, err := fs.Glob(migrations.Files, "*.sql")
	if err != nil {
		return err
	}
	sort.Strings(names) // 001_..., 002_..., ...

	for _, name := range names {
		var applied int
		err := database.QueryRow(
			"SELECT COUNT(*) FROM schema_migrations WHERE version = ?", name,
		).Scan(&applied)
		if err != nil {
			return err
		}
		if applied > 0 {
			continue
		}

		body, err := migrations.Files.ReadFile(name)
		if err != nil {
			return err
		}

		if err := runMigration(database, name, string(body)); err != nil {
			return fmt.Errorf("migration %s: %w", name, err)
		}
		log.Printf("applied migration %s", name)
	}

	return nil
}

func runMigration(database *sql.DB, name, body string) error {
	tx, err := database.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(body); err != nil {
		return err
	}
	if _, err := tx.Exec("INSERT INTO schema_migrations (version) VALUES (?)", name); err != nil {
		return err
	}
	return tx.Commit()
}
