package submissions

import (
	"context"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/access"
	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"

	judgingmodel "github.com/brawler2011/gate/backend/internal/judging/model"

	eventdata "github.com/brawler2011/gate/backend/internal/events"
	submissionsmodel "github.com/brawler2011/gate/backend/internal/submissions/model"
)

type ContestProblemReader interface {
	GetContestProblem(context.Context, contestsmodel.ContestProblemGet) (contestsmodel.ContestProblem, error)
}

type SubmissionTxStore interface {
	access.Loader
	ContestProblemReader
	GetContestUserProblemBlock(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*contestsmodel.ContestUserProblemBlock, error)
	FindDuplicateSubmission(context.Context, *submissionsmodel.SubmissionCreation) (uuid.UUID, error)
	FindSubmissionByIdempotencyKey(ctx context.Context, contestID uuid.UUID, key string) (uuid.UUID, error)
	CountAttempts(context.Context, *submissionsmodel.SubmissionCreation, bool) (int64, error)
	LockSubmissionTuple(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error
	ScheduleJob(context.Context, uuid.UUID) (judgingmodel.Job, error)
	CreateSubmission(ctx context.Context, creation *submissionsmodel.SubmissionCreation) (uuid.UUID, error)
	GetSubmission(ctx context.Context, id uuid.UUID) (submissionsmodel.Submission, error)
	eventdata.Writer
	ResetSubmissionsState(ctx context.Context, filter submissionsmodel.RejudgeFilter) ([]submissionsmodel.SubmissionReset, error)
	UpdateSubmission(ctx context.Context, id uuid.UUID, update *submissionsmodel.SubmissionUpdate) (submissionsmodel.SubmissionChange, error)
	BlockSubmission(ctx context.Context, id uuid.UUID, reason *string) error
}

type SubmissionTransactions interface {
	Within(context.Context, func(SubmissionTxStore) error) error
}
