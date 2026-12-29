package core

import (
	"context"
	"strings"
	"uuid"

	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"

	paging "github.com/brawler2011/gate/backend/internal/page"

	corev1 "github.com/brawler2011/gate/backend/contracts/core/v1"
	organizationsmodel "github.com/brawler2011/gate/backend/internal/organizations/model"
	"github.com/brawler2011/gate/backend/pkg"
)

func (h *CoreServer) ListOrganizations(ctx context.Context, params corev1.ListOrganizationsParams) (*corev1.ListOrganizationsResponseModel, error) {
	page := params.Page.Or(1)
	pageSize := params.PageSize.Or(50)
	search := params.Search.Or("")

	filter := &organizationsmodel.OrganizationFilter{
		Search:   search,
		Page:     page,
		PageSize: pageSize,
	}

	organizationsList, err := h.Organizations.ListOrganizations(ctx, filter)
	if err != nil {
		return nil, err
	}

	return projectResponse(h, ctx, listOrganizationsDTO(organizationsList))
}

func (h *CoreServer) CreateOrganization(ctx context.Context, params corev1.CreateOrganizationParams) (*corev1.CreateOrganizationResponseModel, error) {
	if err := validateCreateOrganizationParams(params.Name); err != nil {
		return nil, err
	}

	var login string
	if params.Login.IsSet() && strings.TrimSpace(params.Login.Value) != "" {
		login = strings.ToLower(strings.TrimSpace(params.Login.Value))
		if err := validateOrgLogin(login); err != nil {
			return nil, err
		}
	} else {
		login = organizationsmodel.GenerateLogin(params.Name)
		if login == "" {
			return nil, pkg.AtField("/name", pkg.Invalid(pkg.ErrFormat, "name must contain at least one latin letter or digit", nil))
		}
		if err := validateOrgLogin(login); err != nil {
			return nil, err
		}
	}

	joinPolicy := accessmodel.JoinByRequest
	if params.JoinPolicy.IsSet() {
		joinPolicy = accessmodel.JoinPolicy(params.JoinPolicy.Value)
	}

	input := &organizationsmodel.CreateOrganizationInput{
		Login:       login,
		Name:        params.Name,
		Description: "",
		AvatarURL:   nil,
		JoinPolicy:  joinPolicy,
	}

	org, err := h.Organizations.CreateOrganization(ctx, input)
	if err != nil {
		return nil, err
	}

	return &corev1.CreateOrganizationResponseModel{
		ID:    org.ID,
		Login: org.Login,
	}, nil
}

func (h *CoreServer) GetOrganization(ctx context.Context, params corev1.GetOrganizationParams) (*corev1.GetOrganizationResponseModel, error) {
	org, err := h.Organizations.GetOrganizationByLogin(ctx, params.Login)
	if err != nil {
		return nil, err
	}

	response := &corev1.GetOrganizationResponseModel{Organization: organizationDTO(*org)}
	joinReq, err := h.Organizations.GetMyPendingJoinRequest(ctx, params.Login)
	if err != nil {
		return nil, err
	}
	if joinReq != nil {
		response.MyJoinRequest = corev1.NewOptOrganizationJoinRequestModel(OrganizationJoinRequestDTO(*joinReq))
	}
	return projectResponse(h, ctx, response)
}

func (h *CoreServer) UpdateOrganization(ctx context.Context, req *corev1.UpdateOrganizationRequestModel, params corev1.UpdateOrganizationParams) error {
	if err := validateUpdateOrganizationRequest(req); err != nil {
		return err
	}

	var joinPolicy *accessmodel.JoinPolicy
	if req.JoinPolicy.IsSet() {
		jp := accessmodel.JoinPolicy(req.JoinPolicy.Value)
		joinPolicy = &jp
	}

	var reqLogin, reqName, reqDesc *string
	if req.Login.IsSet() {
		reqLogin = &req.Login.Value
	}
	if req.Name.IsSet() {
		reqName = &req.Name.Value
	}
	if req.Description.IsSet() {
		reqDesc = &req.Description.Value
	}

	input := &organizationsmodel.UpdateOrganizationInput{
		Login:       reqLogin,
		Name:        reqName,
		Description: reqDesc,
		AvatarURL:   nil,
		JoinPolicy:  joinPolicy,
	}
	if v, ok := req.TimeZone.Get(); ok {
		input.TimeZone = &v
	}

	err := h.Organizations.UpdateOrganizationByLogin(ctx, params.Login, input)
	if err != nil {
		return err
	}

	return nil
}

func (h *CoreServer) DeleteOrganization(ctx context.Context, params corev1.DeleteOrganizationParams) error {
	err := h.Organizations.DeleteOrganizationByLogin(ctx, params.Login)
	if err != nil {
		return err
	}

	return nil
}

func (h *CoreServer) ListOrganizationMembers(ctx context.Context, params corev1.ListOrganizationMembersParams) (*corev1.ListOrganizationMembersResponseModel, error) {
	members, err := h.Organizations.ListMembersByLogin(ctx, params.Login, paging.Request{Page: params.Page.Or(1), PageSize: params.PageSize.Or(50)})
	if err != nil {
		return nil, err
	}

	return projectResponse(h, ctx, listOrganizationMembersDTO(members.Items, members.Pagination))
}

func (h *CoreServer) AddOrganizationMember(ctx context.Context, params corev1.AddOrganizationMemberParams) error {
	if !validateOrganizationRole(string(params.Role)) {
		return pkg.Wrap(pkg.ErrInvalid, nil, "invalid role")
	}

	input := &organizationsmodel.AddOrganizationMemberInput{
		UserID: params.UserID,
		Role:   accessmodel.OrganizationRole(params.Role),
	}

	err := h.Organizations.AddMemberByLogin(ctx, params.Login, input)
	if err != nil {
		return err
	}

	return nil
}

func (h *CoreServer) RemoveOrganizationMember(ctx context.Context, params corev1.RemoveOrganizationMemberParams) error {
	err := h.Organizations.RemoveMemberByLogin(ctx, params.Login, params.UserID)
	if err != nil {
		return err
	}

	return nil
}

func (h *CoreServer) BatchCreateOrganizationUsers(ctx context.Context, req *corev1.BatchCreateOrganizationUsersRequestModel, params corev1.BatchCreateOrganizationUsersParams) (*corev1.BatchCreateOrganizationUsersResponseModel, error) {
	if req == nil {
		return nil, pkg.Wrap(pkg.ErrInvalid, nil, "missing body")
	}

	var ttlDays *int32
	if req.TTLDays.IsSet() {
		ttlDays = &req.TTLDays.Value
	}

	var teamID *uuid.UUID
	var teamName *string
	if req.TeamID.IsSet() {
		teamID = &req.TeamID.Value
	}
	if req.TeamName.IsSet() {
		teamName = &req.TeamName.Value
	}
	result, err := h.Organizations.BatchCreateUsers(ctx, organizationsmodel.BatchCreateOrganizationUsersInput{
		Kind:         accessmodel.UserKind(req.Kind),
		TeamID:       teamID,
		TeamName:     teamName,
		OrgLogin:     params.Login,
		Prefix:       req.Prefix,
		Count:        req.Count.Or(0),
		DisplayNames: req.DisplayNames,
		TTLDays:      ttlDays,
	})
	if err != nil {
		return nil, err
	}

	userItems := make([]corev1.BatchCreatedUserItem, len(result.Users))
	for i, u := range result.Users {
		userItems[i] = corev1.BatchCreatedUserItem{
			ID:          u.ID,
			Username:    u.Username,
			DisplayName: stringPtrToOptString(u.DisplayName),
			Password:    u.Password,
			ExpiresAt:   timePtrToOptDateTime(u.ExpiresAt),
		}
	}

	return &corev1.BatchCreateOrganizationUsersResponseModel{
		Team: corev1.BatchTeamModel{ID: result.Team.ID, Name: result.Team.Name, Slug: result.Team.Slug}, Users: userItems,
	}, nil
}

func (h *CoreServer) ListOrganizationJoinRequests(ctx context.Context, params corev1.ListOrganizationJoinRequestsParams) (*corev1.ListOrganizationJoinRequestsResponseModel, error) {
	reqs, err := h.Organizations.ListJoinRequests(ctx, params.Login)
	if err != nil {
		return nil, err
	}

	return ListOrganizationJoinRequestsResponseDTO(reqs), nil
}

func (h *CoreServer) CreateOrganizationJoinRequest(ctx context.Context, req corev1.OptCreateOrganizationJoinRequestModel, params corev1.CreateOrganizationJoinRequestParams) (*corev1.OrganizationJoinRequestResponseModel, error) {

	var message *string
	if req.IsSet() && req.Value.Message.IsSet() {
		message = &req.Value.Message.Value
	}

	joinReq, joined, err := h.Organizations.CreateJoinRequest(ctx, params.Login, message)
	if err != nil {
		return nil, err
	}

	var reqOpt corev1.OptOrganizationJoinRequestModel
	if joinReq != nil {
		d := OrganizationJoinRequestDTO(*joinReq)
		reqOpt = corev1.NewOptOrganizationJoinRequestModel(d)
	}

	return &corev1.OrganizationJoinRequestResponseModel{
		Joined:  joined,
		Request: reqOpt,
	}, nil
}

func (h *CoreServer) CancelOrganizationJoinRequest(ctx context.Context, params corev1.CancelOrganizationJoinRequestParams) error {
	return h.Organizations.CancelJoinRequest(ctx, params.Login, params.ID)
}

func (h *CoreServer) ResolveOrganizationJoinRequest(ctx context.Context, req *corev1.ResolveOrganizationJoinRequestModel, params corev1.ResolveOrganizationJoinRequestParams) error {
	if req.Status == corev1.ResolveOrganizationJoinRequestModelStatusRejected {
		return h.Organizations.RejectJoinRequest(ctx, params.Login, params.ID)
	}
	role := accessmodel.OrganizationRole(req.Role.Or(corev1.ResolveOrganizationJoinRequestModelRoleMember))
	if !validateOrganizationRole(string(role)) {
		return pkg.Wrap(pkg.ErrInvalid, nil, "invalid role")
	}
	return h.Organizations.ApproveJoinRequest(ctx, params.Login, params.ID, role)
}

func (h *CoreServer) ListOrganizationProblemShares(ctx context.Context, params corev1.ListOrganizationProblemSharesParams) (*corev1.ListOrganizationProblemSharesResponseModel, error) {
	shares, err := h.Organizations.ListProblemShares(ctx, params.Login)
	if err != nil {
		return nil, err
	}
	items := make([]corev1.OrganizationProblemShareModel, len(shares))
	for i, s := range shares {
		items[i] = corev1.OrganizationProblemShareModel{
			ID:        s.OrganizationID,
			Login:     s.Login,
			Name:      s.Name,
			CreatedAt: s.CreatedAt,
		}
	}
	return &corev1.ListOrganizationProblemSharesResponseModel{Shares: items}, nil
}

func (h *CoreServer) AddOrganizationProblemShare(ctx context.Context, req *corev1.AddOrganizationProblemShareRequestModel, params corev1.AddOrganizationProblemShareParams) error {
	if req == nil {
		return pkg.Wrap(pkg.ErrInvalid, nil, "missing request body")
	}
	return h.Organizations.AddProblemShare(ctx, params.Login, req.TargetLogin)
}

func (h *CoreServer) RemoveOrganizationProblemShare(ctx context.Context, params corev1.RemoveOrganizationProblemShareParams) error {
	return h.Organizations.RemoveProblemShare(ctx, params.Login, params.TargetLogin)
}

func (h *CoreServer) ListContestFolders(ctx context.Context, params corev1.ListContestFoldersParams) (*corev1.ListContestFoldersResponseModel, error) {
	folders, err := h.Organizations.ListContestFolders(ctx, params.Login)
	if err != nil {
		return nil, err
	}
	items := make([]corev1.ContestFolderModel, len(folders))
	for i, f := range folders {
		teams := make([]corev1.ContestFolderTeamModel, len(f.Teams))
		for j, t := range f.Teams {
			teams[j] = corev1.ContestFolderTeamModel{
				TeamID:       t.TeamID,
				TeamName:     t.TeamName,
				TeamSlug:     t.TeamSlug,
				TeamArchived: t.TeamArchived,
				Role:         corev1.ContestFolderTeamModelRole(t.Role),
			}
		}
		items[i] = corev1.ContestFolderModel{
			ID:             f.ID,
			OrganizationID: f.OrganizationID,
			ParentID:       uuidPtrToOptNilUUID(f.ParentID),
			Title:          f.Title,
			Archived:       f.Archived,
			Teams:          teams,
			CreatedAt:      f.CreatedAt,
			UpdatedAt:      f.UpdatedAt,
		}
	}
	return &corev1.ListContestFoldersResponseModel{Folders: items}, nil
}

func (h *CoreServer) CreateContestFolder(ctx context.Context, req *corev1.CreateContestFolderRequestModel, params corev1.CreateContestFolderParams) (*corev1.CreationResponseModel, error) {
	if req == nil {
		return nil, pkg.Wrap(pkg.ErrInvalid, nil, "missing request body")
	}
	input := organizationsmodel.CreateContestFolderInput{
		Title:      req.Title,
		CreateTeam: req.CreateTeam.Or(false),
	}
	if v, ok := req.ParentID.Get(); ok {
		input.ParentID = &v
	}
	id, err := h.Organizations.CreateContestFolder(ctx, params.Login, input)
	if err != nil {
		return nil, err
	}
	return &corev1.CreationResponseModel{ID: id}, nil
}

func (h *CoreServer) UpdateContestFolder(ctx context.Context, req *corev1.UpdateContestFolderRequestModel, params corev1.UpdateContestFolderParams) error {
	if req == nil {
		return pkg.Wrap(pkg.ErrInvalid, nil, "missing request body")
	}
	input := organizationsmodel.UpdateContestFolderInput{
		ArchiveTeams: req.ArchiveTeams.Or(false),
	}
	if req.Title.IsSet() {
		v := req.Title.Value
		input.Title = &v
	}
	if req.Archived.IsSet() {
		v := req.Archived.Value
		input.Archived = &v
	}
	return h.Organizations.UpdateContestFolder(ctx, params.Login, params.FolderID, input)
}

func (h *CoreServer) DeleteContestFolder(ctx context.Context, params corev1.DeleteContestFolderParams) error {
	return h.Organizations.DeleteContestFolder(ctx, params.Login, params.FolderID)
}

func (h *CoreServer) AddContestFolderTeam(ctx context.Context, req *corev1.AddContestFolderTeamRequestModel, params corev1.AddContestFolderTeamParams) error {
	if req == nil {
		return pkg.Wrap(pkg.ErrInvalid, nil, "missing request body")
	}
	return h.Organizations.AddContestFolderTeam(ctx, params.Login, params.FolderID, req.TeamID, accessmodel.ContestRole(req.Role))
}

func (h *CoreServer) RemoveContestFolderTeam(ctx context.Context, params corev1.RemoveContestFolderTeamParams) error {
	return h.Organizations.RemoveContestFolderTeam(ctx, params.Login, params.FolderID, params.TeamID)
}

func (h *CoreServer) UpdateOrganizationMemberRole(ctx context.Context, p corev1.UpdateOrganizationMemberRoleParams) error {
	return h.Organizations.UpdateMemberRole(ctx, p.Login, p.UserID, accessmodel.OrganizationRole(p.Role))
}

func (h *CoreServer) ListDirectAccess(ctx context.Context, p corev1.ListDirectAccessParams) (*corev1.ListDirectAccessOK, error) {
	orgID, items, err := h.Organizations.ListDirectAccess(ctx, p.Login, organizationsmodel.AccessTarget{ID: p.TargetID, Team: p.Team, Contest: p.Contest}, p.Search.Or(""), p.Page.Or(1))
	if err != nil {
		return nil, err
	}
	result := &corev1.ListDirectAccessOK{More: len(items) > organizationsmodel.AccessPageSize, Items: []corev1.ListDirectAccessOKItemsItem{}}
	for _, item := range items[:min(len(items), organizationsmodel.AccessPageSize)] {
		row := corev1.ListDirectAccessOKItemsItem{ID: item.ID, Title: item.Title, Role: item.Role}
		if p.Contest {
			row.ContestLogin = corev1.NewOptString(item.ContestLogin)
			row.Visibility = corev1.NewOptString(item.Visibility)
			row.StartTime = timePtrToOptDateTime(item.StartTime)
			row.EndTime = timePtrToOptDateTime(item.EndTime)
		}
		result.Items = append(result.Items, row)
	}
	return projectDirectAccess(h, ctx, result, orgID, p.Contest, p.Team)
}

func (h *CoreServer) SetDirectAccess(ctx context.Context, p corev1.SetDirectAccessParams) error {
	return h.Organizations.SetDirectAccess(ctx, p.Login, organizationsmodel.AccessTarget{ID: p.TargetID, Team: p.Team, Contest: p.Contest}, p.ResourceID, p.Grant)
}

func (h *CoreServer) ResetManagedPassword(ctx context.Context, req *corev1.AdminSetPasswordRequestModel, params corev1.ResetManagedPasswordParams) error {
	return h.Organizations.ResetManagedPassword(ctx, params.Login, params.UserID, req.Password)
}

func (h *CoreServer) UpdateOrganizationMemberDisplayName(ctx context.Context, req *corev1.UpdateMemberDisplayNameRequestModel, params corev1.UpdateOrganizationMemberDisplayNameParams) error {
	return h.Organizations.UpdateMemberDisplayName(ctx, params.Login, params.UserID, req.DisplayName.Or(""))
}
