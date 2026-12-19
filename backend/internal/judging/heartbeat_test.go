package judging

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"
	"uuid"

	judgingmodel "github.com/brawler2011/gate/backend/internal/judging/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type heartbeatStoreStub struct {
	mu      sync.Mutex
	beats   []judgingmodel.WorkerStatus
	deleted []uuid.UUID
	pruned  int
	beatCh  chan judgingmodel.WorkerStatus
}

func (s *heartbeatStoreStub) UpsertHeartbeat(_ context.Context, status judgingmodel.WorkerStatus) error {
	s.mu.Lock()
	s.beats = append(s.beats, status)
	s.mu.Unlock()
	if s.beatCh != nil {
		s.beatCh <- status
	}
	return nil
}

func (s *heartbeatStoreStub) DeleteHeartbeat(_ context.Context, id uuid.UUID) error {
	s.mu.Lock()
	s.deleted = append(s.deleted, id)
	s.mu.Unlock()
	return nil
}

func (s *heartbeatStoreStub) PruneStale(context.Context) error {
	s.mu.Lock()
	s.pruned++
	s.mu.Unlock()
	return nil
}

func TestWorkerHeartbeatRun(t *testing.T) {
	store := &heartbeatStoreStub{beatCh: make(chan judgingmodel.WorkerStatus, 4)}
	wake := make(chan struct{}, 1)

	var (
		mu      sync.Mutex
		ready   = true
		reasons []string
	)
	workerID := uuid.New()
	hb := &WorkerHeartbeat{
		Store:            store,
		ID:               workerID,
		Hostname:         "judge-01",
		Mode:             "strict",
		JudgeImageDigest: "sha256:test",
		Concurrency:      2,
		Status: func() (bool, []string) {
			mu.Lock()
			defer mu.Unlock()
			return ready, reasons
		},
		Wake:     wake,
		Interval: time.Hour,
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- hb.Run(ctx) }()

	first := <-store.beatCh
	assert.True(t, first.Ready)
	assert.Empty(t, first.Reasons)

	mu.Lock()
	ready = false
	reasons = []string{"stray IRQ"}
	mu.Unlock()
	wake <- struct{}{}

	second := <-store.beatCh
	assert.False(t, second.Ready)
	assert.Equal(t, []string{"stray IRQ"}, second.Reasons)

	cancel()
	require.NoError(t, <-done)

	store.mu.Lock()
	defer store.mu.Unlock()
	assert.Equal(t, 1, store.pruned)
	assert.Equal(t, []uuid.UUID{workerID}, store.deleted)
}
