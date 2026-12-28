package builder

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
	"uuid"

	model "github.com/brawler2011/gate/backend/internal/problems/model"
	"github.com/brawler2011/gate/backend/pkg/storage"
	"github.com/stretchr/testify/require"
)

// Slow lookups let young objects cross retention during a sweep.
type sweepRepo struct {
	lookupDelay  time.Duration
	existing     map[string]bool
	unreferenced []model.StoredObject
	deletedRows  []uuid.UUID
	looked       [][]string
}

func (r *sweepRepo) RecoverBuilds(context.Context) error                { return nil }
func (r *sweepRepo) PrunePackages(context.Context, time.Duration) error { return nil }
func (r *sweepRepo) PruneBuilds(context.Context, time.Duration) error   { return nil }
func (r *sweepRepo) ListUnreferencedObjects(_ context.Context, _ time.Duration, afterID uuid.UUID) ([]model.StoredObject, error) {
	if afterID != uuid.Nil() {
		return nil, nil
	}
	return r.unreferenced, nil
}
func (r *sweepRepo) DeleteUnreferencedObject(_ context.Context, id uuid.UUID, _ time.Duration) (bool, error) {
	r.deletedRows = append(r.deletedRows, id)
	return true, nil
}
func (r *sweepRepo) ActiveBuildAttempt(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return false, nil
}
func (r *sweepRepo) ExistingObjectKeys(_ context.Context, keys []string) (map[string]bool, error) {
	r.looked = append(r.looked, keys)
	time.Sleep(r.lookupDelay)
	out := map[string]bool{}
	for _, k := range keys {
		if r.existing[k] {
			out[k] = true
		}
	}
	return out, nil
}

type sweepStore struct {
	objects   []storage.ObjectInfo
	deleted   []string
	failOnKey string
}

func (s *sweepStore) ListObjects(context.Context, string, string) ([]storage.ObjectInfo, error) {
	return s.objects, nil
}
func (s *sweepStore) DeleteFile(_ context.Context, _, key string) error {
	if s.failOnKey != "" && key == s.failOnKey {
		return errors.New("s3 transient error")
	}
	s.deleted = append(s.deleted, key)
	return nil
}

func TestCollectNeverSweepsS3OrphansAutomatically(t *testing.T) {
	const retention = time.Hour
	now := time.Now()
	store := &sweepStore{objects: []storage.ObjectInfo{
		{Key: "objects/old", LastModified: now.Add(-2 * retention)},
	}}
	repo := &sweepRepo{}
	gc := &GC{Repo: repo, Store: store, Bucket: "b", TempDir: t.TempDir(), ObjectRetention: retention}

	require.NoError(t, gc.Collect(context.Background()))
	require.Empty(t, store.deleted)
	require.Empty(t, repo.looked)
}

func TestCollectDeletesS3BeforeDBRowAndStillCleansTempDirs(t *testing.T) {
	idFail, idOK := uuid.New(), uuid.New()
	store := &sweepStore{failOnKey: "objects/fail"}
	repo := &sweepRepo{unreferenced: []model.StoredObject{
		{ID: idFail, Key: "objects/fail"},
		{ID: idOK, Key: "objects/ok"},
	}}
	tempDir := t.TempDir()
	staleDir := filepath.Join(tempDir, "build-"+uuid.New().String()+"-"+uuid.New().String()+"-work")
	require.NoError(t, os.Mkdir(staleDir, 0o700))

	gc := &GC{Repo: repo, Store: store, Bucket: "b", TempDir: tempDir, ObjectRetention: time.Hour}

	err := gc.Collect(context.Background())
	require.Error(t, err)
	// Failed S3 delete must keep its DB row so the next tick retries; healthy keys and temp dir cleanup still complete.
	require.Equal(t, []string{"objects/ok"}, store.deleted)
	require.Equal(t, []uuid.UUID{idOK}, repo.deletedRows)
	require.NoDirExists(t, staleDir)
}

func TestSweepJudgesAgeBeforeLookingUpRows(t *testing.T) {
	const retention = time.Hour
	now := time.Now()
	store := &sweepStore{objects: []storage.ObjectInfo{
		{Key: "objects/live", LastModified: now.Add(-2 * retention)},
		{Key: "objects/old", LastModified: now.Add(-2 * retention)},
		// Objects young at the cutoff must survive even if lookups cross their retention deadline.
		{Key: "objects/young", LastModified: now.Add(-retention + 50*time.Millisecond)},
	}}
	repo := &sweepRepo{
		lookupDelay: 100 * time.Millisecond,
		existing:    map[string]bool{"objects/live": true},
	}
	gc := &GC{Repo: repo, Store: store, Bucket: "b", TempDir: t.TempDir(), ObjectRetention: retention}

	applied, err := gc.SweepOrphans(context.Background(), false)
	require.NoError(t, err)
	require.Equal(t, 1, applied.Deleted)
	require.Equal(t, []string{"objects/old"}, store.deleted)
	require.Equal(t, [][]string{{"objects/live", "objects/old"}}, repo.looked)
}

func TestSweepDryRunLeavesStorageUntouched(t *testing.T) {
	const retention = time.Hour
	now := time.Now()
	store := &sweepStore{objects: []storage.ObjectInfo{
		{Key: "objects/live", LastModified: now.Add(-2 * retention)},
		{Key: "objects/old", LastModified: now.Add(-2 * retention)},
	}}
	repo := &sweepRepo{existing: map[string]bool{"objects/live": true}}
	gc := &GC{Repo: repo, Store: store, Bucket: "b", TempDir: t.TempDir(), ObjectRetention: retention}

	dry, err := gc.SweepOrphans(context.Background(), true)
	require.NoError(t, err)
	require.True(t, dry.DryRun)
	require.Equal(t, []string{"objects/old"}, dry.Orphans)
	require.Zero(t, dry.Deleted)
	require.Empty(t, store.deleted)
}

func TestSweepRefusesToWipeWhenZeroObjectsMatchDB(t *testing.T) {
	const retention = time.Hour
	now := time.Now()
	store := &sweepStore{objects: []storage.ObjectInfo{
		{Key: "objects/a", LastModified: now.Add(-2 * retention)},
		{Key: "objects/b", LastModified: now.Add(-2 * retention)},
	}}
	repo := &sweepRepo{}
	gc := &GC{Repo: repo, Store: store, Bucket: "b", TempDir: t.TempDir(), ObjectRetention: retention}

	_, err := gc.SweepOrphans(context.Background(), false)
	require.Error(t, err)
	require.Empty(t, store.deleted)
}
