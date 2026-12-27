//go:build integration
// +build integration

package integration

import (
	"context"
	"log/slog"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/brawler2011/gate/backend/internal/ratelimit"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/brawler2011/gate/backend/pkg/diskcache"
	"github.com/brawler2011/gate/backend/pkg/sandbox"
	"github.com/brawler2011/gate/backend/pkg/storage"
	"github.com/brawler2011/gate/backend/tests/dbfixtures"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"github.com/valkey-io/valkey-go"
)

var (
	valkeyMu        sync.Mutex
	valkeyAddr      string
	valkeyContainer testcontainers.Container
)

func TestMain(m *testing.M) {
	code := m.Run()
	dbfixtures.Cleanup()
	valkeyMu.Lock()
	c := valkeyContainer
	valkeyMu.Unlock()
	if c != nil {
		if err := c.Terminate(context.Background(), testcontainers.StopTimeout(0)); err != nil {
			slog.Error("terminate shared Valkey container", "error", err)
		}
	}
	os.Exit(code)
}

func newTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := pkg.NewPostgresDB(dbfixtures.ClonePostgresDB(t))
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	return pool
}

func newValkey(t *testing.T) valkey.Client {
	t.Helper()
	ctx := context.Background()
	valkeyMu.Lock()
	defer valkeyMu.Unlock()
	const password = "integration"
	if valkeyAddr == "" {
		c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
			ContainerRequest: testcontainers.ContainerRequest{
				Image:        "valkey/valkey:8-alpine",
				ExposedPorts: []string{"6379/tcp"},
				Cmd:          []string{"valkey-server", "--requirepass", password},
				WaitingFor:   wait.ForAll(wait.ForLog("Ready to accept connections"), wait.ForListeningPort("6379/tcp")),
			},
			Started: true,
		})
		if c != nil {
			valkeyContainer = c
		}
		require.NoError(t, err)
		slog.Info("started shared Valkey container")
		valkeyAddr, err = c.PortEndpoint(ctx, "6379/tcp", "")
		require.NoError(t, err)
	}
	var client valkey.Client
	var err error
	for range 5 {
		client, err = ratelimit.OpenValkey(valkeyAddr, password)
		if err == nil {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	require.NoError(t, err)
	t.Cleanup(client.Close)
	return client
}

func newSeaweedBackedS3Storage(t *testing.T) (*storage.S3Storage, string) {
	t.Helper()
	return dbfixtures.NewS3Bucket(t)
}

func newGoJudge(t *testing.T) (*sandbox.Client, *sandbox.FileTransport) {
	t.Helper()
	return dbfixtures.GoJudge(t)
}

func judgeParallelism(t *testing.T) int {
	t.Helper()
	return dbfixtures.JudgeParallelism(t)
}

func judgeCache(t *testing.T) (*diskcache.Cache, sandbox.SharedDir) {
	t.Helper()
	return dbfixtures.JudgeCache(t)
}
