package postgres

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/brawler2011/gate/backend/pkg"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
)

func TestDBErrorCodes(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		code pkg.Code
	}{
		{"missing row", pgx.ErrNoRows, pkg.CodeNotFound},
		{"known constraint", &pgconn.PgError{Code: pgerrcode.UniqueViolation, ConstraintName: "organizations_login_lower_idx"}, pkg.ErrOrganizationLoginTaken.Code},
		{"unknown unique violation is a bug", &pgconn.PgError{Code: pgerrcode.UniqueViolation, ConstraintName: "judge_jobs_submission_id_revision_key"}, pkg.CodeInternal},
		{"insert with a missing parent is a bug", &pgconn.PgError{Code: pgerrcode.ForeignKeyViolation, Message: "insert or update on table \"x\" violates foreign key constraint"}, pkg.CodeInternal},
		{"restrict", &pgconn.PgError{Code: pgerrcode.RestrictViolation}, pkg.ErrInUse.Code},
		{"check violation is a bug", &pgconn.PgError{Code: pgerrcode.CheckViolation}, pkg.CodeInternal},
		{"connection failure", errors.New("connection failed"), pkg.CodeInternal},
		{"already coded", pkg.Wrap(pkg.ErrForbidden, nil, "no"), pkg.CodeForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := dbError("op", tc.err)
			require.Equal(t, tc.code, pkg.CodeOf(err))
			require.ErrorIs(t, err, tc.err)
			require.Contains(t, err.Error(), "op: ")
		})
	}
	require.NoError(t, dbError("op", nil))
}

func TestRetryable(t *testing.T) {
	err := retryable(dbError("commit", &pgconn.PgError{Code: pgerrcode.SerializationFailure}))
	require.ErrorIs(t, err, pkg.ErrConcurrentUpdate)
	require.NotErrorIs(t, retryable(errors.New("x")), pkg.ErrConcurrentUpdate)
}

func readAllMigrations(t *testing.T) string {
	t.Helper()
	paths, err := filepath.Glob("../../migrations/*.sql")
	require.NoError(t, err)
	require.NotEmpty(t, paths)
	sort.Strings(paths)
	var b strings.Builder
	for _, p := range paths {
		data, err := os.ReadFile(p)
		require.NoError(t, err)
		b.Write(data)
		b.WriteByte('\n')
	}
	return b.String()
}

func TestConstraintErrorsNameSchemaConstraints(t *testing.T) {
	schema := readAllMigrations(t)
	for name := range constraintErrors {
		require.Contains(t, schema, name+" ", "constraint %s is not in the schema", name)
	}
}

func TestForeignKeysSpecifyOnDelete(t *testing.T) {
	schema := readAllMigrations(t)
	for line := range strings.SplitSeq(schema, "\n") {
		if strings.Contains(line, "FOREIGN KEY") {
			require.Contains(t, line, "ON DELETE", "foreign key without explicit ON DELETE defaults to NO ACTION (SQLSTATE 23503 instead of 23001): %s", strings.TrimSpace(line))
		}
	}
}
