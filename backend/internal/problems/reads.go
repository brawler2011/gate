package problems

import (
	"context"
	"strings"
	"time"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/access"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	paging "github.com/brawler2011/gate/backend/internal/page"
	problemsmodel "github.com/brawler2011/gate/backend/internal/problems/model"
	"github.com/brawler2011/gate/backend/internal/templates"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/brawler2011/gate/backend/pkg/formats/spec"
	"github.com/brawler2011/gate/backend/pkg/logging"
)

type Template struct {
	ID, Title, Description, ProblemType, Grading string
	IsBuiltin                                    bool
}

func (uc *ProblemsUseCase) ListProblems(ctx context.Context, filter *problemsmodel.ProblemsFilter) (*problemsmodel.ProblemsList, error) {
	if filter == nil {
		return nil, pkg.ErrInvalid
	}
	copy := *filter
	if len(copy.Excluded) > 100 || len(copy.Search) > 1024 ||
		(copy.MinRating != 0 && !spec.ValidDifficulty(int(copy.MinRating))) ||
		(copy.MaxRating != 0 && !spec.ValidDifficulty(int(copy.MaxRating))) ||
		(copy.MaxRating > 0 && copy.MinRating > copy.MaxRating) {
		return nil, pkg.ErrInvalid
	}
	for _, ids := range [][]string{copy.Tags, copy.ExcludeTags} {
		if err := (spec.Metadata{Tags: ids}).Validate(); err != nil {
			return nil, pkg.Wrap(pkg.ErrInvalid, err, "invalid tags")
		}
	}
	if len(copy.Excluded) > 0 {
		if _, err := access.Contests(ctx, uc.access, copy.Excluded, accessmodel.ContestManage); err != nil {
			return nil, err
		}
	}
	var err error
	copy.Page, copy.PageSize, err = paging.Normalize(copy.Page, copy.PageSize, 50)
	if err != nil {
		return nil, err
	}
	scope, err := access.List(ctx, uc.access, access.ListProblems, copy.OrganizationID)
	if err != nil {
		return nil, err
	}
	copy.Search = strings.TrimSpace(copy.Search)
	if copy.Semantic && copy.Search != "" && !scope.Guest() {
		queryCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		vector, err := uc.encode(queryCtx, "task: search result | query: "+copy.Search)
		cancel()
		if err != nil {
			logging.Component("problems").WarnContext(ctx, "semantic search unavailable, using text search", "error", err)
		} else {
			copy.QueryVector = vector
			copy.Search = ""
		}
	}
	result, err := uc.repo.ListProblems(ctx, scope, &copy)
	if err != nil {
		return nil, err
	}
	result.Semantic = copy.QueryVector != nil
	return result, nil
}

func (uc *ProblemsUseCase) ListProblemMembers(ctx context.Context, id uuid.UUID, request paging.Request) (*paging.List[problemsmodel.ProblemMember], error) {
	if _, err := access.Problem(ctx, uc.access, id, accessmodel.ProblemListMembers); err != nil {
		return nil, err
	}
	request, err := request.Normalize()
	if err != nil {
		return nil, err
	}
	items, total, err := uc.repo.ListProblemMembers(ctx, id, request)
	if err != nil {
		return nil, err
	}
	return &paging.List[problemsmodel.ProblemMember]{Items: items, Pagination: paging.NewPagination(request.Page, request.PageSize, total)}, nil
}

func (uc *ProblemsUseCase) ListTemplates(ctx context.Context, orgID uuid.UUID) ([]Template, error) {
	user, err := accessmodel.RequireUser(ctx)
	if err != nil {
		return nil, err
	}
	if orgID == uuid.Nil() && user.OrganizationKey != nil {
		orgID = user.OrganizationKey.OrganizationID
	}
	if orgID == uuid.Nil() {
		organizations, err := uc.organizations.GetUserOrganizations(ctx, user.Id)
		if err != nil {
			return nil, err
		}
		if len(organizations) > 0 {
			orgID = organizations[0].ID
		}
	}
	result := make([]Template, 0)
	for _, b := range templates.ListBuiltinTemplates() {
		result = append(result, Template{ID: b.ID, Title: b.Title, Description: b.Description, ProblemType: b.ProblemType, Grading: b.Grading, IsBuiltin: true})
	}
	if orgID == uuid.Nil() {
		return result, nil
	}
	isTemplate := true
	list, err := uc.ListProblems(ctx, &problemsmodel.ProblemsFilter{Page: 1, PageSize: 100, OrganizationID: &orgID, IsTemplate: &isTemplate})
	if err != nil {
		return nil, err
	}
	problemIDs := make([]uuid.UUID, len(list.Problems))
	for i, p := range list.Problems {
		problemIDs[i] = p.ID
	}
	readyByProblem, err := uc.templates.GetReadyPackages(ctx, problemIDs)
	if err != nil {
		return nil, err
	}
	for _, p := range list.Problems {
		template := Template{ID: p.ID.String(), Title: p.Title, Description: "Пользовательский шаблон организации", ProblemType: "standard", Grading: "pass-fail"}
		// New problems copy the template's latest package, so the list shows that package too.
		if ready, ok := readyByProblem[p.ID]; ok {
			template.Title, template.ProblemType, template.Grading = ready.Title, ready.Type, ready.Grading
			if s := pickStatement(ready.Statements, ""); s != nil && s.Legend != "" {
				template.Description = s.Legend
			}
		}
		result = append(result, template)
	}
	return result, nil
}
