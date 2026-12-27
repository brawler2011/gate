//go:build integration

package integration

import (
	"context"
	"database/sql"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

func TestIncrementalMigrationsPreserveData(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := newMigrationDB(t, ctx)

	_, file, _, _ := runtime.Caller(0)
	baseMigrations := os.DirFS(filepath.Join(filepath.Dir(file), "../../migrations"))

	// Simulate an existing production database that still has legacy schema_hash.
	_, err := db.ExecContext(ctx, "CREATE TABLE schema_hash (hash text NOT NULL)")
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, "INSERT INTO schema_hash (hash) VALUES ('legacy')")
	require.NoError(t, err)

	provider, err := goose.NewProvider(goose.DialectPostgres, db, baseMigrations)
	require.NoError(t, err)
	results, err := provider.Up(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, results)

	var legacyHash sql.NullString
	require.NoError(t, db.QueryRowContext(ctx, "SELECT to_regclass('public.schema_hash')::text").Scan(&legacyHash))
	require.False(t, legacyHash.Valid, "legacy schema_hash table should be dropped by migration")

	_, err = db.ExecContext(ctx, "CREATE TABLE migration_marker (id int PRIMARY KEY)")
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, "INSERT INTO migration_marker (id) VALUES (42)")
	require.NoError(t, err)

	// Re-running with unchanged migrations is a no-op.
	results, err = provider.Up(ctx)
	require.NoError(t, err)
	require.Empty(t, results)

	// Adding a new incremental migration applies only the new file and keeps existing data.
	extended := copyMigrations(t, baseMigrations)
	extended["20990101000000_add_incremental_table.sql"] = &fstest.MapFile{
		Data: []byte("-- +goose Up\nCREATE TABLE incremental_check (id int PRIMARY KEY);\n-- +goose Down\nDROP TABLE incremental_check;\n"),
	}
	nextProvider, err := goose.NewProvider(goose.DialectPostgres, db, extended)
	require.NoError(t, err)
	results, err = nextProvider.Up(ctx)
	require.NoError(t, err)
	require.Len(t, results, 1)
	require.Equal(t, int64(20990101000000), results[0].Source.Version)

	var markerCount int
	require.NoError(t, db.QueryRowContext(ctx, "SELECT count(*) FROM migration_marker WHERE id = 42").Scan(&markerCount))
	require.Equal(t, 1, markerCount, "incremental migration must preserve existing rows")

	var newTable sql.NullString
	require.NoError(t, db.QueryRowContext(ctx, "SELECT to_regclass('public.incremental_check')::text").Scan(&newTable))
	require.True(t, newTable.Valid, "incremental migration must apply new DDL")
}

func copyMigrations(t *testing.T, src fs.FS) fstest.MapFS {
	t.Helper()
	names, err := fs.Glob(src, "*.sql")
	require.NoError(t, err)
	out := fstest.MapFS{}
	for _, name := range names {
		data, err := fs.ReadFile(src, name)
		require.NoError(t, err)
		out[name] = &fstest.MapFile{Data: data}
	}
	return out
}

func newMigrationDB(t *testing.T, ctx context.Context) *sql.DB {
	t.Helper()
	admin := sharedPostgres(t)
	name := "t_" + strings.ReplaceAll(uuid.New().String(), "-", "")
	conn, err := pgx.Connect(ctx, admin)
	require.NoError(t, err)
	_, err = conn.Exec(ctx, "CREATE DATABASE "+name)
	require.NoError(t, err)
	require.NoError(t, conn.Close(ctx))
	db, err := sql.Open("pgx", withDatabase(t, admin, name))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return db
}
