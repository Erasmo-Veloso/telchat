package server

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// migrationLock is an arbitrary key that serialises concurrent migrators.
const migrationLock = 7355608

type migration struct {
	revision string
	sql      string
}

// loadMigrations returns the embedded migrations in order. Files are named
// NNNN_<revision>.sql.
func loadMigrations() ([]migration, error) {
	names, err := fs.Glob(migrationFiles, "migrations/*.sql") // sorted by name
	if err != nil {
		return nil, err
	}
	var out []migration
	for _, name := range names {
		sql, err := migrationFiles.ReadFile(name)
		if err != nil {
			return nil, err
		}
		_, revision, ok := strings.Cut(strings.TrimSuffix(path.Base(name), ".sql"), "_")
		if !ok {
			return nil, fmt.Errorf("invalid migration file name %q", name)
		}
		out = append(out, migration{revision, string(sql)})
	}
	return out, nil
}

// Migrate brings the database to the latest revision and returns the revisions
// it applied.
//
// The current revision is kept in alembic_version, the table used by the
// original Python backend, so databases created by it are picked up as they are.
func Migrate(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	migrations, err := loadMigrations()
	if err != nil {
		return nil, err
	}

	var applied []string
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, migrationLock); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS alembic_version (
			version_num VARCHAR(32) NOT NULL,
			CONSTRAINT alembic_version_pkc PRIMARY KEY (version_num)
		)`); err != nil {
			return err
		}

		next := 0
		var current string
		err := tx.QueryRow(ctx, `SELECT version_num FROM alembic_version`).Scan(&current)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
		case err != nil:
			return err
		default:
			i := slices.IndexFunc(migrations, func(m migration) bool { return m.revision == current })
			if i < 0 {
				return fmt.Errorf("database is at unknown revision %q", current)
			}
			next = i + 1
		}

		for _, m := range migrations[next:] {
			if _, err := tx.Exec(ctx, m.sql); err != nil {
				return fmt.Errorf("revision %s: %w", m.revision, err)
			}
			applied = append(applied, m.revision)
		}
		if len(applied) == 0 {
			return nil
		}
		if _, err := tx.Exec(ctx, `DELETE FROM alembic_version`); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO alembic_version (version_num) VALUES ($1)`, applied[len(applied)-1])
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return applied, nil
}
