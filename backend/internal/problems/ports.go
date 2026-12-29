package problems

import (
	"context"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/access"
	paging "github.com/brawler2011/gate/backend/internal/page"

	organizationsmodel "github.com/brawler2011/gate/backend/internal/organizations/model"
	problemsmodel "github.com/brawler2011/gate/backend/internal/problems/model"
)

type OrganizationsRepo interface {
	GetUserOrganizations(context.Context, uuid.UUID) ([]organizationsmodel.Organization, error)
}

type PackagesRepo interface {
	GetReadyPackage(context.Context, uuid.UUID) (problemsmodel.ProblemPackage, error)
	ListPackages(ctx context.Context, problemID uuid.UUID, request paging.Request) ([]problemsmodel.ProblemPackage, int32, error)
}

type ProblemsRepo interface {
	PendingEmbedding(context.Context) (*problemsmodel.EmbeddingJob, error)
	StoreEmbedding(context.Context, *problemsmodel.EmbeddingJob, []float32) error
	GetProblemById(context.Context, uuid.UUID) (problemsmodel.Problem, error)
	ListProblemMembers(context.Context, uuid.UUID, paging.Request) ([]problemsmodel.ProblemMember, int32, error)
	ListProblems(context.Context, access.ListScope, *problemsmodel.ProblemsFilter) (*problemsmodel.ProblemsList, error)
}

type TemplatePackages interface {
	GetReadyPackage(context.Context, uuid.UUID) (problemsmodel.ProblemPackage, error)
	GetReadyPackages(context.Context, []uuid.UUID) (map[uuid.UUID]problemsmodel.ProblemPackage, error)
}
