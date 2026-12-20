package core

import (
	"context"
	"uuid"

	paging "github.com/brawler2011/gate/backend/internal/page"
	"github.com/brawler2011/gate/backend/pkg/formats/spec"

	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"

	corev1 "github.com/brawler2011/gate/backend/contracts/core/v1"
	problemsmodel "github.com/brawler2011/gate/backend/internal/problems/model"
	"github.com/brawler2011/gate/backend/pkg"
)

func (h *CoreServer) ListProblems(ctx context.Context, params corev1.ListProblemsParams) (*corev1.ListProblemsResponseModel, error) {
	user := accessmodel.UserFromContext(ctx)
	searchStr := params.Search.Or("")
	descending := params.Descending.Or(true)

	filter := &problemsmodel.ProblemsFilter{
		BankFilter: problemsmodel.BankFilter{
			Semantic: params.Semantic.Or(false),
			Tags:     params.Tags, ExcludeTags: params.ExcludeTags, AnyTag: params.AnyTag.Or(false),
			MinRating: params.DifficultyMin.Or(0), MaxRating: params.DifficultyMax.Or(0),
			MissingTags: params.MissingTags.Or(false), MissingDifficulty: params.MissingDifficulty.Or(false),
			ReadyOnly: params.ReadyOnly.Or(false), Excluded: params.ExcludeContestIds,
		},
		Page:       params.Page.Or(1),
		PageSize:   params.PageSize.Or(50),
		Search:     searchStr,
		Descending: &descending,
	}

	if params.Owner.IsSet() && params.Owner.Value {
		filter.OwnerID = &user.Id
	}

	if params.OrganizationID.IsSet() {
		orgID := params.OrganizationID.Value
		filter.OrganizationID = &orgID
	}

	if params.IsTemplate.IsSet() {
		isTmpl := params.IsTemplate.Value
		filter.IsTemplate = &isTmpl
	}

	if params.IncludeShared.IsSet() {
		filter.IncludeShared = params.IncludeShared.Value
	}

	problemsList, err := h.Problems.ListProblems(ctx, filter)
	if err != nil {
		return nil, err
	}

	resp := corev1.ListProblemsResponseModel{
		Semantic:   corev1.NewOptBool(problemsList.Semantic),
		Problems:   make([]corev1.ProblemsListItemModel, len(problemsList.Problems)),
		Pagination: PaginationDTO(problemsList.Pagination),
	}

	for i, problem := range problemsList.Problems {
		resp.Problems[i] = ProblemsListItemDTO(problem)
	}
	return projectResponse(h, ctx, &resp)
}

func (h *CoreServer) ListProblemTags(context.Context) ([]corev1.AlgorithmTag, error) {
	tags := make([]corev1.AlgorithmTag, len(spec.Tags))
	for i, t := range spec.Tags {
		tags[i] = corev1.AlgorithmTag{ID: t.ID, Name: t.Name, Aliases: t.Aliases, Parents: t.Parents}
	}
	return tags, nil
}

func (h *CoreServer) ListProblemTemplates(ctx context.Context, params corev1.ListProblemTemplatesParams) ([]corev1.ProblemTemplateModel, error) {
	templates, err := h.Problems.ListTemplates(ctx, params.OrganizationID.Or(uuid.Nil()))
	if err != nil {
		return nil, err
	}
	result := make([]corev1.ProblemTemplateModel, len(templates))
	for i, template := range templates {
		result[i] = corev1.ProblemTemplateModel{ID: template.ID, Title: template.Title, Description: template.Description, ProblemType: corev1.ProblemType(template.ProblemType), Grading: corev1.ProblemGrading(template.Grading), IsBuiltin: template.IsBuiltin}
	}
	return result, nil
}

func (h *CoreServer) CreateProblem(ctx context.Context, params corev1.CreateProblemParams) (*corev1.CreationResponseModel, error) {
	id, err := h.ProblemDrafts.CreateProblem(ctx, &problemsmodel.CreateProblemInput{OrganizationID: params.OrganizationID.Or(uuid.Nil()), Title: params.Title, TemplateID: params.TemplateID})
	if err != nil {
		return nil, err
	}
	return &corev1.CreationResponseModel{ID: id}, nil
}

func (h *CoreServer) ForkProblem(ctx context.Context, req *corev1.ForkProblemRequestModel, params corev1.ForkProblemParams) (*corev1.CreationResponseModel, error) {
	if req == nil {
		return nil, pkg.Wrap(pkg.ErrInvalid, nil, "missing request body")
	}
	id, err := h.ProblemDrafts.ForkProblem(ctx, &problemsmodel.ForkProblemInput{
		SourceProblemID: params.ID,
		OrganizationID:  req.OrganizationID,
		Title:           req.Title.Or(""),
	})
	if err != nil {
		return nil, err
	}
	return &corev1.CreationResponseModel{ID: id}, nil
}

func (h *CoreServer) DeleteProblem(ctx context.Context, params corev1.DeleteProblemParams) error {
	err := h.Problems.DeleteProblem(ctx, params.ID)
	if err != nil {
		return err
	}

	return nil
}

func (h *CoreServer) GetProblem(ctx context.Context, params corev1.GetProblemParams) (*corev1.GetProblemResponseModel, error) {
	details, err := h.Problems.GetProblemDetails(ctx, params.ID)
	if err != nil {
		return nil, err
	}
	response := &corev1.GetProblemResponseModel{Problem: *ProblemDTO(details.Problem)}
	ready, content, ok, err := h.Packages.Statement(ctx, params.ID)
	if err != nil {
		return nil, err
	}
	if ok {
		s := content.Statement
		stmt := corev1.ProblemStatementModel{
			Type: corev1.ProblemType(ready.Type), Grading: corev1.ProblemGrading(ready.Grading), Title: s.Title, Legend: s.Legend, InputFormat: s.InputFormat, OutputFormat: s.OutputFormat, Notes: s.Notes, Interaction: s.Interaction, Scoring: s.Scoring,
			TimeLimit: ready.TimeLimitMs, MemoryLimit: ready.MemoryLimitMb, InputFile: ready.InputFile, OutputFile: ready.OutputFile, Files: ready.Files,
			Samples: SamplesDTO(content.Samples), Assets: content.Assets,
		}
		if s.PDF != "" {
			stmt.Pdf.SetTo(s.PDF)
		}
		response.Statement.SetTo(stmt)
	}
	return projectResponse(h, ctx, response)

}

func (h *CoreServer) UpdateProblem(ctx context.Context, req *corev1.UpdateProblemRequestModel, params corev1.UpdateProblemParams) error {
	if req == nil {
		return pkg.Wrap(pkg.ErrInvalid, nil, "missing request body")
	}

	update := &problemsmodel.ProblemUpdate{}

	if req.Visibility.IsSet() {
		update.Visibility = (*string)(&req.Visibility.Value)
	}

	if req.IsTemplate.IsSet() {
		update.IsTemplate = &req.IsTemplate.Value
	}

	err := h.Problems.UpdateProblem(ctx, params.ID, update)
	if err != nil {
		return err
	}

	return nil
}

func (h *CoreServer) ListProblemMembers(ctx context.Context, params corev1.ListProblemMembersParams) (*corev1.ListProblemMembersResponseModel, error) {
	members, err := h.Problems.ListProblemMembers(ctx, params.ID, paging.Request{Page: params.Page.Or(1), PageSize: params.PageSize.Or(50)})
	if err != nil {
		return nil, err
	}

	return projectResponse(h, ctx, listProblemMembersDTO(members.Items, members.Pagination))
}

func (h *CoreServer) CreateProblemMember(ctx context.Context, params corev1.CreateProblemMemberParams) error {
	role := accessmodel.ProblemViewer
	if params.Role.IsSet() && params.Role.Value != "" {
		role = accessmodel.ProblemRole(params.Role.Value)
	}

	err := h.Problems.CreateProblemMember(ctx, params.ID, params.UserID, role)
	if err != nil {
		return err
	}

	return nil
}

func (h *CoreServer) UpdateProblemMember(ctx context.Context, params corev1.UpdateProblemMemberParams) error {
	err := h.Problems.UpdateProblemMemberRole(ctx, params.ID, params.UserID, accessmodel.ProblemRole(params.Role))
	if err != nil {
		return err
	}

	return nil
}

func (h *CoreServer) DeleteProblemMember(ctx context.Context, params corev1.DeleteProblemMemberParams) error {
	err := h.Problems.RemoveProblemMember(ctx, params.ID, params.UserID)
	if err != nil {
		return err
	}

	return nil
}
