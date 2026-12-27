package dbfixtures

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/brawler2011/gate/backend/pkg/cpus"
	"github.com/brawler2011/gate/backend/pkg/diskcache"
	"github.com/brawler2011/gate/backend/pkg/sandbox"
	"github.com/brawler2011/gate/backend/pkg/storage"
	"github.com/brawler2011/gate/backend/tests/judgeimage"
	"github.com/docker/docker/api/types/container"
	"github.com/jackc/pgx/v5"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

const (
	postgresPort     = "5432/tcp"
	templateDatabase = "gate_template"
	seaweedS3Port    = "8333/tcp"
	goJudgeHTTPPort  = "5050/tcp"
	judgeMount       = "/shared"
	sandboxTimeout   = 90 * time.Second
)

// Shared containers keep startup costs low; separate databases and buckets allow parallel tests.
var shared struct {
	sync.Mutex
	containers []testcontainers.Container
	postgres   string
	s3Endpoint string
	judge      *sandbox.Client
	judgeFiles *sandbox.FileTransport
	judgeDir   string
}

// Cleanup removes shared caches and terminates shared containers; call it from TestMain after m.Run.
func Cleanup() {
	RemovePrograms()
	shared.Lock()
	judgeDir := shared.judgeDir
	containers := shared.containers
	shared.Unlock()
	if judgeDir != "" {
		_ = os.RemoveAll(judgeDir)
	}
	// SeaweedFS ignores SIGTERM, so graceful termination waits for the full Docker timeout.
	for _, c := range containers {
		if err := c.Terminate(context.Background(), testcontainers.StopTimeout(0)); err != nil {
			slog.Error("terminate shared container", "error", err)
		}
	}
}

func startSharedContainer(ctx context.Context, name string, request testcontainers.ContainerRequest) (testcontainers.Container, error) {
	c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{ContainerRequest: request, Started: true})
	if c != nil {
		shared.containers = append(shared.containers, c)
	}
	if err != nil {
		return nil, fmt.Errorf("start shared %s: %w", name, err)
	}
	slog.Info("started shared container", "name", name)
	return c, nil
}

// ClonePostgresDB creates a fresh database cloned from the migrated template database and returns its DSN.
func ClonePostgresDB(t testing.TB) string {
	t.Helper()
	return createPostgresDB(t, templateDatabase)
}

// CreateEmptyPostgresDB creates a fresh empty database on the shared PostgreSQL container and returns its DSN.
func CreateEmptyPostgresDB(t testing.TB) string {
	t.Helper()
	return createPostgresDB(t, "")
}

func createPostgresDB(t testing.TB, template string) string {
	t.Helper()
	ctx := context.Background()
	admin := sharedPostgres(t)
	name := "t_" + strings.ReplaceAll(uuid.New().String(), "-", "")
	conn, err := pgx.Connect(ctx, admin)
	require.NoError(t, err)
	stmt := "CREATE DATABASE " + name
	if template != "" {
		stmt += " TEMPLATE " + template
	}
	_, err = conn.Exec(ctx, stmt)
	require.NoError(t, errors.Join(err, conn.Close(ctx)))
	return withDatabase(t, admin, name)
}

func sharedPostgres(t testing.TB) string {
	t.Helper()
	ctx := context.Background()
	shared.Lock()
	defer shared.Unlock()
	if shared.postgres != "" {
		return shared.postgres
	}
	c, err := startSharedContainer(ctx, "PostgreSQL", testcontainers.ContainerRequest{
		Image:        "paradedb/paradedb:0.28.2-pg18",
		ExposedPorts: []string{postgresPort},
		Env:          map[string]string{"POSTGRES_PASSWORD": "postgres", "POSTGRES_DB": templateDatabase},
		// Every parallel test holds its own pool; durability is irrelevant for throwaway data.
		Cmd:        []string{"postgres", "-c", "max_connections=1000", "-c", "fsync=off", "-c", "synchronous_commit=off", "-c", "full_page_writes=off"},
		WaitingFor: wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(60 * time.Second),
	})
	require.NoError(t, err)
	host, err := c.Host(ctx)
	require.NoError(t, err)
	port, err := c.MappedPort(ctx, postgresPort)
	require.NoError(t, err)
	admin := fmt.Sprintf("postgres://postgres:postgres@%s:%s/postgres?sslmode=disable", host, port.Port())

	db, err := sql.Open("pgx", withDatabase(t, admin, templateDatabase))
	require.NoError(t, err)
	_, file, _, _ := runtime.Caller(0)
	require.NoError(t, goose.SetDialect("postgres"))
	err = goose.Up(db, filepath.Join(filepath.Dir(file), "../../migrations"))
	// A template database cannot be cloned while anyone is connected to it.
	require.NoError(t, errors.Join(err, db.Close()))
	shared.postgres = admin
	return admin
}

func withDatabase(t testing.TB, connString, database string) string {
	t.Helper()
	u, err := url.Parse(connString)
	require.NoError(t, err)
	u.Path = "/" + database
	return u.String()
}

// SeaweedEndpoint starts the shared SeaweedFS container if needed and returns its S3 HTTP endpoint.
func SeaweedEndpoint(t testing.TB) string {
	t.Helper()
	ctx := context.Background()
	shared.Lock()
	defer shared.Unlock()
	if shared.s3Endpoint == "" {
		c, err := startSharedContainer(ctx, "SeaweedFS", testcontainers.ContainerRequest{
			Image:        "ghcr.io/chrislusf/seaweedfs:4.53_full",
			ExposedPorts: []string{seaweedS3Port},
			Cmd:          []string{"server", "-s3", "-filer", "-ip.bind=0.0.0.0", "-volume.max=1000", "-master.volumeSizeLimitMB=32", "-dir=/data"},
			WaitingFor:   wait.ForHTTP("/").WithPort(seaweedS3Port).WithStartupTimeout(60 * time.Second),
		})
		require.NoError(t, err)
		host, err := c.Host(ctx)
		require.NoError(t, err)
		port, err := c.MappedPort(ctx, seaweedS3Port)
		require.NoError(t, err)
		shared.s3Endpoint = fmt.Sprintf("http://%s:%s", host, port.Port())
	}
	return shared.s3Endpoint
}

// NewS3Bucket creates a fresh bucket on the shared SeaweedFS container.
func NewS3Bucket(t testing.TB) (*storage.S3Storage, string) {
	t.Helper()
	ctx := context.Background()
	store := storage.NewS3Storage(storage.S3Config{Endpoint: SeaweedEndpoint(t), AccessKey: "any", SecretKey: "any", Region: "us-east-1"})
	bucket := "t-" + uuid.New().String()
	require.NoError(t, store.EnsureBucket(ctx, bucket))
	return store, bucket
}

// GoJudge starts the shared go-judge container if needed and returns its client and file transport.
func GoJudge(t testing.TB) (*sandbox.Client, *sandbox.FileTransport) {
	t.Helper()
	ctx := context.Background()
	shared.Lock()
	defer shared.Unlock()
	if shared.judge == nil {
		image, err := judgeimage.Ref()
		require.NoError(t, err)
		dir, err := os.MkdirTemp("", "gate-judge-")
		require.NoError(t, err)
		shared.judgeDir = dir
		request := testcontainers.ContainerRequest{
			Image:        image,
			ExposedPorts: []string{goJudgeHTTPPort},
			HostConfigModifier: func(hc *container.HostConfig) {
				hc.Privileged = true
				hc.Binds = append(hc.Binds, dir+":"+judgeMount+":ro")
			},
			Cmd:        []string{"-http-addr=0.0.0.0:5050", "-dir=/tmp/gate-files", fmt.Sprintf("-parallelism=%d", JudgeParallelism(t)), "-src-prefix=" + judgeMount, "-no-fallback"},
			WaitingFor: wait.ForHTTP("/version").WithPort(goJudgeHTTPPort).WithStartupTimeout(sandboxTimeout),
		}
		c, err := startSharedContainer(ctx, "go-judge", request)
		require.NoError(t, err)
		host, err := c.Host(ctx)
		require.NoError(t, err)
		httpPort, err := c.MappedPort(ctx, goJudgeHTTPPort)
		require.NoError(t, err)
		base := "http://" + host + ":" + httpPort.Port()
		client, err := sandbox.NewClient(base, &http.Client{})
		require.NoError(t, err)
		files, err := sandbox.NewFileTransport(base, &http.Client{Timeout: time.Minute})
		require.NoError(t, err)
		shared.judge, shared.judgeFiles = client, files
	}
	return shared.judge, shared.judgeFiles
}

// JudgeParallelism returns the physical CPU count; SMT siblings inflate compile times past limits.
func JudgeParallelism(t testing.TB) int {
	t.Helper()
	n, err := cpus.Physical()
	require.NoError(t, err)
	return n
}

// JudgeWorkDir returns the host/sandbox shared directory mounted into the shared go-judge container.
func JudgeWorkDir(t testing.TB) sandbox.SharedDir {
	t.Helper()
	GoJudge(t)
	shared.Lock()
	root := shared.judgeDir
	shared.Unlock()
	return sandbox.SharedDir{Local: root, Sandbox: judgeMount}
}

// JudgeCache opens a package cache under the directory mounted into the shared go-judge container.
func JudgeCache(t testing.TB) (*diskcache.Cache, sandbox.SharedDir) {
	t.Helper()
	workDir := JudgeWorkDir(t)
	dir, err := os.MkdirTemp(workDir.Local, "cache-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	cache, err := diskcache.Open(dir, 1<<30)
	require.NoError(t, err)
	return cache, workDir
}
