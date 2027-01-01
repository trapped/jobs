// Package store manages application schema changes independently of DBOS.
package store

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrMigrationMismatch distinguishes an incompatible database from a
// transient connection error without exposing any connection settings.
var ErrMigrationMismatch = errors.New("database migration differs from this build")

// Earlier releases seeded optional EURES terms in migration 021. Both
// versions install identical tables, indexes and the recent-offers cursor.
// Accept only this exact pair, without replaying SQL or updating the ledger.
const (
	oldPortalSeed     = "e059519eb21b47df7754974e0c8bb39aeadee00fa1c42df9c5707513c67f7a0d"
	currentPortalSeed = "9b37745f62132d61d655dd26a6aadf7c965136b08f03e6035ae5eae852824307"
)

func migrationMatches(name string, applied []byte, current [sha256.Size]byte) bool {
	if len(applied) != sha256.Size {
		return false
	}
	if [sha256.Size]byte(applied) == current {
		return true
	}
	return name == "021.sql" && hex.EncodeToString(applied) == oldPortalSeed && hex.EncodeToString(current[:]) == currentPortalSeed
}

//go:embed migrations/*.sql
var migrations embed.FS

func Migrate(ctx context.Context, p *pgxpool.Pool) error {
	return pgx.BeginFunc(ctx, p, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(106832987); CREATE TABLE IF NOT EXISTS jobs_migrations(file text primary key, digest bytea not null)`); err != nil {
			return err
		}
		files, err := migrations.ReadDir("migrations")
		if err != nil {
			return err
		}
		for _, file := range files {
			name := file.Name()
			data, err := migrations.ReadFile("migrations/" + name)
			if err != nil {
				return err
			}
			sum := sha256.Sum256(data)
			var applied []byte
			err = tx.QueryRow(ctx, "SELECT digest FROM jobs_migrations WHERE file=$1", name).Scan(&applied)
			if err == nil {
				if !migrationMatches(name, applied, sum) {
					return fmt.Errorf("%w (%s)", ErrMigrationMismatch, name)
				}
				continue
			}
			if err != pgx.ErrNoRows {
				return err
			}
			if _, err = tx.Exec(ctx, string(data)); err != nil {
				return fmt.Errorf("migration %s: %w", name, err)
			}
			if _, err = tx.Exec(ctx, "INSERT INTO jobs_migrations VALUES($1,$2)", name, sum[:]); err != nil {
				return err
			}
		}
		return nil
	})
}
