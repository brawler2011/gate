//go:build integration

package postgres_test

import (
	"os"
	"testing"

	"github.com/brawler2011/gate/backend/tests/dbfixtures"
)

func TestMain(m *testing.M) {
	code := m.Run()
	dbfixtures.Cleanup()
	os.Exit(code)
}
