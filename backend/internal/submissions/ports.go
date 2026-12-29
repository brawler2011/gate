package submissions

import (
	"context"
	"uuid"

	submissionsmodel "github.com/brawler2011/gate/backend/internal/submissions/model"
)

type SubmissionsRepo interface {
	GetSubmission(ctx context.Context, id uuid.UUID) (submissionsmodel.Submission, error)
	ListSubmissions(ctx context.Context, filter submissionsmodel.SubmissionsFilter) ([]submissionsmodel.Submission, *string, error)
}
