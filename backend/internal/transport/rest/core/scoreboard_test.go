package core

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"uuid"

	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	"github.com/stretchr/testify/require"
)

type scoreboardStub struct {
	ContestsUC
	snap *contestsmodel.ScoreboardSnapshot
}

func (s scoreboardStub) GetContestScoreboardSnapshot(context.Context, uuid.UUID, bool, bool) (*contestsmodel.ScoreboardSnapshot, error) {
	return s.snap, nil
}

func TestGetContestScoreboardHTTPCaching(t *testing.T) {
	contestID := uuid.New()
	stub := scoreboardStub{
		snap: &contestsmodel.ScoreboardSnapshot{
			Response: &contestsmodel.ScoreboardResponse{
				ContestID: contestID,
				Ranking:   contestsmodel.RankingICPC,
				TieBreak:  contestsmodel.TieBreakTime,
				Problems:  []contestsmodel.ScoreboardProblemHeader{},
				Items:     []contestsmodel.ScoreboardItem{},
			},
			ETag:   `"deadbeef"`,
			Public: true,
		},
	}

	srv := NewCoreServer(Services{Contests: stub}, false)
	handler, err := NewHTTPHandler(srv, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, 1<<20, 1<<20)
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodGet, "/contests/"+contestID.String()+"/scoreboard", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, `"deadbeef"`, rec.Header().Get("ETag"))
	require.Equal(t, "public, no-cache", rec.Header().Get("Cache-Control"))

	// Matching If-None-Match (including weak ETag) returns 304 Not Modified without body.
	req304 := httptest.NewRequest(http.MethodGet, "/contests/"+contestID.String()+"/scoreboard", nil)
	req304.Header.Set("If-None-Match", `W/"deadbeef"`)
	rec304 := httptest.NewRecorder()
	handler.ServeHTTP(rec304, req304)
	require.Equal(t, http.StatusNotModified, rec304.Code)
	require.Equal(t, `"deadbeef"`, rec304.Header().Get("ETag"))
	require.Equal(t, "public, no-cache", rec304.Header().Get("Cache-Control"))
	require.Empty(t, rec304.Body.Bytes())

	// Non-public snapshot uses private, no-cache.
	stub.snap.Public = false
	recPrivate := httptest.NewRecorder()
	handler.ServeHTTP(recPrivate, httptest.NewRequest(http.MethodGet, "/contests/"+contestID.String()+"/scoreboard", nil))
	require.Equal(t, http.StatusOK, recPrivate.Code)
	require.Equal(t, "private, no-cache", recPrivate.Header().Get("Cache-Control"))

	// Replay snapshot (empty ETag) uses private, no-store and omits ETag.
	stub.snap.ETag = ""
	recReplay := httptest.NewRecorder()
	handler.ServeHTTP(recReplay, httptest.NewRequest(http.MethodGet, "/contests/"+contestID.String()+"/scoreboard", nil))
	require.Equal(t, http.StatusOK, recReplay.Code)
	require.Empty(t, recReplay.Header().Get("ETag"))
	require.Equal(t, "private, no-store", recReplay.Header().Get("Cache-Control"))
}
