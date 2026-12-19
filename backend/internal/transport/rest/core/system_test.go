package core

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"uuid"

	corev1 "github.com/brawler2011/gate/backend/contracts/core/v1"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	judgingmodel "github.com/brawler2011/gate/backend/internal/judging/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type systemStatusStub struct {
	status judgingmodel.SystemStatus
	err    error
}

func (s systemStatusStub) SystemStatus(context.Context) (judgingmodel.SystemStatus, error) {
	return s.status, s.err
}

func TestGetAdminStatusHTTP(t *testing.T) {
	oldest := 12.5
	workerID := uuid.New()
	now := time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)

	srv := NewCoreServer(Services{
		SystemStatus: systemStatusStub{
			status: judgingmodel.SystemStatus{
				Ready: false,
				Workers: []judgingmodel.WorkerStatus{{
					ID:               workerID,
					Hostname:         "judge-01",
					Mode:             "strict",
					Ready:            false,
					Reasons:          []string{"thermal throttling"},
					JudgeImageDigest: "sha256:abc",
					Concurrency:      2,
					StartedAt:        now.Add(-time.Hour),
					LastSeenAt:       now,
				}},
				JudgeQueue: judgingmodel.QueueStatus{Pending: 3, Running: 1, OldestPendingSeconds: &oldest},
				BuildQueue: judgingmodel.QueueStatus{Pending: 0, Running: 1},
			},
		},
	}, false)

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler, err := NewHTTPHandler(srv, logger, nil, 1<<20, 1<<20)
	require.NoError(t, err)

	t.Run("anonymous gets 401", func(t *testing.T) {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/status", nil))
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("non-admin gets 403", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/admin/status", nil)
		req = req.WithContext(accessmodel.WithUser(req.Context(), accessmodel.User{Id: uuid.New(), Role: accessmodel.UserRoleUser}))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusForbidden, rec.Code)
	})

	t.Run("admin gets workers and queues", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/admin/status", nil)
		req = req.WithContext(accessmodel.WithUser(req.Context(), accessmodel.User{Id: uuid.New(), Role: accessmodel.UserRoleAdmin}))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)

		var resp corev1.AdminStatusResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.False(t, resp.Ready)
		require.Len(t, resp.Workers, 1)
		assert.Equal(t, workerID, resp.Workers[0].ID)
		assert.Equal(t, corev1.WorkerStatusModeStrict, resp.Workers[0].Mode)
		assert.Equal(t, []string{"thermal throttling"}, resp.Workers[0].Reasons)
		assert.Equal(t, int64(3), resp.JudgeQueue.Pending)
		assert.True(t, resp.JudgeQueue.OldestPendingSeconds.Set)
		assert.InDelta(t, 12.5, resp.JudgeQueue.OldestPendingSeconds.Value, 1e-9)
		assert.False(t, resp.BuildQueue.OldestPendingSeconds.Set)
	})
}
