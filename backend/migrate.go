package main

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"log/slog"

	"github.com/brawler2011/gate/backend/config"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/pressly/goose/v3"
)

//go:embed migrations/*.sql
var embedMigrations embed.FS

func runMigrations(configFile, envFile string) error {
	cfg, err := loadConfig(configFile, envFile, config.ModeAll)
	if err != nil {
		return err
	}
	migrations, err := fs.Sub(embedMigrations, "migrations")
	if err != nil {
		return fmt.Errorf("open embedded migrations: %w", err)
	}

	db, err := pkg.NewPostgresDBForMigrations(cfg.Secrets.PostgresDSN.Value())
	if err != nil {
		return err
	}
	defer db.Close()

	results, err := applyMigrations(context.Background(), db, migrations)
	if err != nil {
		return err
	}
	if len(results) == 0 {
		slog.Info("database schema is up to date")
		return nil
	}
	for _, r := range results {
		slog.Info("applied migration", "version", r.Source.Version, "path", r.Source.Path, "duration_ms", r.Duration.Milliseconds())
	}
	return nil
}

func applyMigrations(ctx context.Context, db *sql.DB, migrations fs.FS) ([]*goose.MigrationResult, error) {
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations)
	if err != nil {
		return nil, fmt.Errorf("create migration provider: %w", err)
	}
	results, err := provider.Up(ctx)
	if err != nil {
		return nil, fmt.Errorf("apply migrations: %w", err)
	}
	return results, nil
}
