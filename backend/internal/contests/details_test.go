package contests

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/access"
	"github.com/brawler2011/gate/backend/internal/access/accesstest"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	problemsmodel "github.com/brawler2011/gate/backend/internal/problems/model"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/stretchr/testify/require"
)

type stubDetailsStore struct {
	contest  contestsmodel.Contest
	problems []contestsmodel.ContestProblem
}

func (s *stubDetailsStore) GetContestByOrgLoginAndContestLogin(context.Context, string, string) (contestsmodel.Contest, error) {
	return s.contest, nil
}

func (s *stubDetailsStore) GetContestProblems(context.Context, uuid.UUID) ([]contestsmodel.ContestProblem, error) {
	return append([]contestsmodel.ContestProblem(nil), s.problems...), nil
}

func (s *stubDetailsStore) GetContestProblem(_ context.Context, g contestsmodel.ContestProblemGet) (contestsmodel.ContestProblem, error) {
	for _, p := range s.problems {
		if p.ProblemID == g.ProblemId {
			return p, nil
		}
	}
	return contestsmodel.ContestProblem{}, pkg.ErrNotFound
}

func (s *stubDetailsStore) GetPendingContestJoinRequest(context.Context, uuid.UUID, uuid.UUID) (*contestsmodel.ContestJoinRequest, error) {
	return nil, nil
}

type stubStatementSource struct{}

func (stubStatementSource) ReadStatement(context.Context, uuid.UUID, uuid.UUID, string) problemsmodel.StatementContent {
	return problemsmodel.StatementContent{Statement: &problemsmodel.Statement{Legend: "legend"}}
}

func (stubStatementSource) OpenImage(context.Context, uuid.UUID, string) (io.ReadCloser, string, error) {
	return io.NopCloser(strings.NewReader("img")), "image/png", nil
}

func (stubStatementSource) OpenPDF(context.Context, uuid.UUID, uuid.UUID, string) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader("pdf")), nil
}

func (stubStatementSource) OpenFiles(context.Context, uuid.UUID) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader("zip")), nil
}

type roleContestLoader struct {
	accesstest.Loader
	contest contestsmodel.Contest
	roles   map[uuid.UUID]accessmodel.ContestRole
}

func (l roleContestLoader) ContestFacts(_ context.Context, userID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]access.ContestFacts, error) {
	facts := map[uuid.UUID]access.ContestFacts{}
	for _, id := range ids {
		facts[id] = access.ContestFacts{
			Contest: l.contest,
			Role:    l.roles[userID],
			Now:     time.Now(),
		}
	}
	return facts, nil
}

func TestHiddenContestProblemVisibility(t *testing.T) {
	contestID := uuid.New()
	openID, closedID, hiddenID := uuid.New(), uuid.New(), uuid.New()
	participantID, organizerID := uuid.New(), uuid.New()

	start := time.Now().Add(-time.Hour)
	contest := contestsmodel.Contest{
		ID:         contestID,
		Visibility: contestsmodel.ContestVisibilityPublic,
		StartTime:  &start,
		Settings: contestsmodel.ContestSettings{
			JoinPolicy: accessmodel.JoinOpen,
			PDFs:       contestsmodel.ScopePublic,
		},
	}
	store := &stubDetailsStore{
		contest: contest,
		problems: []contestsmodel.ContestProblem{
			{ContestID: contestID, ProblemID: openID, Ordinal: 1, Title: "Open", Status: contestsmodel.ContestProblemStatusOpen},
			{ContestID: contestID, ProblemID: closedID, Ordinal: 2, Title: "Closed", Status: contestsmodel.ContestProblemStatusClosed},
			{ContestID: contestID, ProblemID: hiddenID, Ordinal: 3, Title: "Hidden", Status: contestsmodel.ContestProblemStatusHidden},
		},
	}
	loader := roleContestLoader{
		contest: contest,
		roles: map[uuid.UUID]accessmodel.ContestRole{
			participantID: accessmodel.ContestParticipant,
			organizerID:   accessmodel.ContestOwner,
		},
	}
	reader := NewDetailsReader(store, stubStatementSource{}, loader)

	participantCtx := accessmodel.WithUser(context.Background(), accessmodel.User{Id: participantID})
	organizerCtx := accessmodel.WithUser(context.Background(), accessmodel.User{Id: organizerID})

	// Participant sees open and closed, not hidden.
	pDetails, err := reader.GetContestDetails(participantCtx, "org", "contest")
	require.NoError(t, err)
	require.Len(t, pDetails.Problems, 2)
	require.Equal(t, []uuid.UUID{openID, closedID}, []uuid.UUID{pDetails.Problems[0].ProblemID, pDetails.Problems[1].ProblemID})

	// Direct access to hidden problem statement, asset, files, and PDF returns ErrNotFound for participant.
	_, err = reader.GetContestProblemDetails(participantCtx, contestID, hiddenID)
	require.ErrorIs(t, err, pkg.ErrNotFound)
	_, _, err = reader.OpenProblemAsset(participantCtx, contestID, hiddenID, "deadbeef")
	require.ErrorIs(t, err, pkg.ErrNotFound)
	_, err = reader.OpenProblemFiles(participantCtx, contestID, hiddenID)
	require.ErrorIs(t, err, pkg.ErrNotFound)
	_, err = reader.OpenProblemPDF(participantCtx, contestID, hiddenID, "ru")
	require.ErrorIs(t, err, pkg.ErrNotFound)

	// Organizer sees all problems including hidden and can open its details.
	oDetails, err := reader.GetContestDetails(organizerCtx, "org", "contest")
	require.NoError(t, err)
	require.Len(t, oDetails.Problems, 3)
	oProb, err := reader.GetContestProblemDetails(organizerCtx, contestID, hiddenID)
	require.NoError(t, err)
	require.Equal(t, contestsmodel.ContestProblemStatusHidden, oProb.Link.Status)

	// Revealing restores participant access.
	store.problems[2].Status = contestsmodel.ContestProblemStatusOpen
	pDetails, err = reader.GetContestDetails(participantCtx, "org", "contest")
	require.NoError(t, err)
	require.Len(t, pDetails.Problems, 3)
	pProb, err := reader.GetContestProblemDetails(participantCtx, contestID, hiddenID)
	require.NoError(t, err)
	require.Equal(t, hiddenID, pProb.Link.ProblemID)
}
