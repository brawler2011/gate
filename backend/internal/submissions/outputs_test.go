package submissions

import (
	"context"
	"io"
	"testing"
	"time"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/access"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	eventdata "github.com/brawler2011/gate/backend/internal/events"
	judgingmodel "github.com/brawler2011/gate/backend/internal/judging/model"
	submissionsmodel "github.com/brawler2011/gate/backend/internal/submissions/model"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/brawler2011/gate/backend/pkg/outputs"
	"github.com/stretchr/testify/require"
)

type outputFixture struct {
	SubmissionTxStore
	problem            contestsmodel.ContestProblem
	problemErr         error
	facts              access.ContestFacts
	inTx, uploadedInTx bool
	uploads            []string
	uploadErr          error
	afterUpload        func()
	writes             int
	saved              submissionsmodel.SubmissionCreation
}

func (f *outputFixture) Within(_ context.Context, fn func(SubmissionTxStore) error) error {
	f.inTx = true
	defer func() { f.inTx = false }()
	// Simulate a serialization failure at the first commit.
	if err := fn(f); err != nil {
		return err
	}
	return fn(f)
}

func (f *outputFixture) Actor(ctx context.Context) (accessmodel.User, error) {
	actor := accessmodel.UserFromContext(ctx)
	return actor, nil
}

func (f *outputFixture) ContestFacts(_ context.Context, _ uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]access.ContestFacts, error) {
	return map[uuid.UUID]access.ContestFacts{ids[0]: f.facts}, nil
}

func (f *outputFixture) GetContestProblem(context.Context, contestsmodel.ContestProblemGet) (contestsmodel.ContestProblem, error) {
	return f.problem, f.problemErr
}

func (f *outputFixture) LockSubmissionTuple(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error {
	return nil
}

func (f *outputFixture) GetContestUserProblemBlock(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*contestsmodel.ContestUserProblemBlock, error) {
	return nil, nil
}

func (f *outputFixture) CreateSubmission(_ context.Context, input *submissionsmodel.SubmissionCreation) (uuid.UUID, error) {
	f.writes++
	f.saved = *input
	return uuid.New(), nil
}

func (f *outputFixture) GetSubmission(context.Context, uuid.UUID) (submissionsmodel.Submission, error) {
	return submissionsmodel.Submission{}, nil
}

func (f *outputFixture) ScheduleJob(context.Context, uuid.UUID) (judgingmodel.Job, error) {
	return judgingmodel.Job{}, nil
}

func (f *outputFixture) Notify(context.Context, eventdata.Notice) error { return nil }

func (f *outputFixture) UploadFile(_ context.Context, _, key string, _ io.ReadSeeker, _ string) error {
	f.uploadedInTx = f.inTx
	f.uploads = append(f.uploads, key)
	if f.afterUpload != nil {
		f.afterUpload()
	}
	return f.uploadErr
}

func (*outputFixture) DownloadFile(context.Context, string, string, *string) (io.ReadCloser, string, error) {
	panic("unexpected download")
}

func TestCreateOutputsSubmission(t *testing.T) {
	user := accessmodel.User{Id: uuid.New(), Role: accessmodel.UserRoleUser}
	ctx := accessmodel.WithUser(t.Context(), user)
	input := submissionsmodel.SubmitRequest{ContestID: uuid.New(), ProblemID: uuid.New()}
	const sha = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	submit := func(f *outputFixture) error {
		uc := NewSubmissionsUseCase(nil, f, f, f, OutputsStore{Store: f})
		_, err := uc.CreateOutputsSubmission(ctx, input, []byte("archive"), sha)
		return err
	}
	fixture := func() *outputFixture {
		return &outputFixture{facts: access.ContestFacts{Role: accessmodel.ContestParticipant}, problem: contestsmodel.ContestProblem{Type: "output-only"}}
	}
	t.Run("retry", func(t *testing.T) {
		f := fixture()
		require.NoError(t, submit(f))
		require.Equal(t, 2, f.writes)
		require.Equal(t, user.Id, f.saved.UserId)
		require.Nil(t, f.saved.SubmittedByKeyID)
		require.Equal(t, []string{outputs.Key(sha)}, f.uploads)
		require.False(t, f.uploadedInTx)
		require.Equal(t, new(sha), f.saved.Outputs)
		require.Equal(t, submissionsmodel.OutputsLanguage, f.saved.Language)
	})
	t.Run("explicit author requires a scoped organization key before upload", func(t *testing.T) {
		f := fixture()
		uc := NewSubmissionsUseCase(nil, f, f, f, OutputsStore{Store: f})
		req := input
		req.UserID = &user.Id
		_, err := uc.CreateOutputsSubmission(ctx, req, []byte("archive"), sha)
		require.ErrorIs(t, err, pkg.ErrForbidden)
		key := &accessmodel.OrganizationKey{ID: uuid.New(), OrganizationID: uuid.New(), ContestsRead: true}
		f.facts.Contest.OrganizationID = key.OrganizationID
		bot := accessmodel.WithUser(t.Context(), accessmodel.User{OrganizationKey: key})
		_, err = uc.CreateOutputsSubmission(bot, req, []byte("archive"), sha)
		require.ErrorIs(t, err, pkg.ErrForbidden)
		require.Empty(t, f.uploads)
		key.SubmissionsWrite = true
		_, err = uc.CreateOutputsSubmission(bot, req, []byte("archive"), sha)
		require.NoError(t, err)
		require.Equal(t, user.Id, f.saved.UserId)
		require.Equal(t, &key.ID, f.saved.SubmittedByKeyID)
	})
	t.Run("upload failure", func(t *testing.T) {
		f := fixture()
		f.uploadErr = io.ErrUnexpectedEOF
		require.ErrorIs(t, submit(f), f.uploadErr)
		require.Zero(t, f.writes)
	})
	for _, test := range []struct {
		name       string
		invalidate func(*outputFixture)
		want       error
	}{
		{"access", func(f *outputFixture) { f.facts.Role = "" }, pkg.ErrNotFound},
		{"contest ended", func(f *outputFixture) { f.facts.Contest.EndTime = new(time.Time{}) }, pkg.ErrContestEnded},
		{"membership", func(f *outputFixture) { f.problemErr = pkg.ErrNotFound }, pkg.ErrNotFound},
		{"type", func(f *outputFixture) { f.problem.Type = "standard" }, pkg.ErrInconsistent},
		{"language", func(f *outputFixture) { f.problem.Languages = []string{"go"} }, pkg.ErrLanguageNotAllowed},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := fixture()
			test.invalidate(f)
			require.ErrorIs(t, submit(f), test.want)
			require.Empty(t, f.uploads)
			require.Zero(t, f.writes)
		})
		t.Run(test.name+" changed during upload", func(t *testing.T) {
			f := fixture()
			f.afterUpload = func() { test.invalidate(f) }
			require.ErrorIs(t, submit(f), test.want)
			require.Len(t, f.uploads, 1)
			require.Zero(t, f.writes)
		})
	}
}
