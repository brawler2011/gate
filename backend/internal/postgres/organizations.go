package postgres

import (
	"context"
	"errors"
	"uuid"

	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"

	paging "github.com/brawler2011/gate/backend/internal/page"

	organizationsmodel "github.com/brawler2011/gate/backend/internal/organizations/model"
	sqlc "github.com/brawler2011/gate/backend/internal/postgres/sqlc"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type OrganizationsRepo struct {
	q *sqlc.Queries
}

func NewOrganizationsRepo(db *pgxpool.Pool) *OrganizationsRepo {
	return &OrganizationsRepo{
		q: sqlc.New(db),
	}
}

func (r *OrganizationsRepo) CreateOrganization(ctx context.Context, input *organizationsmodel.CreateOrganizationInput) (*organizationsmodel.Organization, error) {
	joinPolicy := input.JoinPolicy
	if joinPolicy == "" {
		joinPolicy = accessmodel.JoinByRequest
	}

	org, err := r.q.CreateOrganization(ctx, sqlc.CreateOrganizationParams{
		ID:          uuid.New(),
		Login:       input.Login,
		Name:        input.Name,
		Description: input.Description,
		AvatarUrl:   input.AvatarURL,
		JoinPolicy:  joinPolicy,
	})
	if err != nil {
		return nil, dbError("create organization", err)
	}

	return &organizationsmodel.Organization{
		ID:          org.ID,
		Login:       org.Login,
		Name:        org.Name,
		Description: org.Description,
		AvatarURL:   org.AvatarUrl,
		JoinPolicy:  accessmodel.JoinPolicy(org.JoinPolicy),
		TimeZone:    org.TimeZone,
		CreatedAt:   org.CreatedAt,
		UpdatedAt:   org.UpdatedAt,
	}, nil
}

func (r *OrganizationsRepo) GetOrganizationByID(ctx context.Context, id uuid.UUID) (*organizationsmodel.Organization, error) {
	org, err := r.q.GetOrganizationByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, pkg.Wrap(pkg.ErrNotFound, err, "organization not found")
		}
		return nil, dbError("get organization by ID", err)
	}

	return &organizationsmodel.Organization{
		ID:          org.ID,
		Login:       org.Login,
		Name:        org.Name,
		Description: org.Description,
		AvatarURL:   org.AvatarUrl,
		JoinPolicy:  accessmodel.JoinPolicy(org.JoinPolicy),
		TimeZone:    org.TimeZone,
		CreatedAt:   org.CreatedAt,
		UpdatedAt:   org.UpdatedAt,
	}, nil
}

func (r *OrganizationsRepo) GetOrganizationByLogin(ctx context.Context, login string) (*organizationsmodel.Organization, error) {
	org, err := r.q.GetOrganizationByLogin(ctx, login)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, pkg.Wrap(pkg.ErrNotFound, err, "organization not found")
		}
		return nil, dbError("get organization by login", err)
	}

	return &organizationsmodel.Organization{
		ID:          org.ID,
		Login:       org.Login,
		Name:        org.Name,
		Description: org.Description,
		AvatarURL:   org.AvatarUrl,
		JoinPolicy:  accessmodel.JoinPolicy(org.JoinPolicy),
		TimeZone:    org.TimeZone,
		CreatedAt:   org.CreatedAt,
		UpdatedAt:   org.UpdatedAt,
	}, nil
}

func (r *OrganizationsRepo) ListOrganizations(ctx context.Context, filter *organizationsmodel.OrganizationFilter) ([]organizationsmodel.Organization, int32, error) {
	search := ""
	if filter.Search != "" {
		search = filter.Search
	}

	var orgID *uuid.UUID
	if k := accessmodel.UserFromContext(ctx).OrganizationKey; k != nil {
		if !k.OrganizationsRead {
			return nil, 0, pkg.ErrForbidden
		}
		orgID = &k.OrganizationID
	}
	orgs, err := r.q.ListOrganizations(ctx, sqlc.ListOrganizationsParams{OrgID: orgID,
		Column1: search,
		Limit:   filter.PageSize,
		Offset:  Offset(filter.Page, filter.PageSize),
	})
	if err != nil {
		return nil, 0, dbError("list organizations", err)
	}

	count, err := r.q.CountOrganizations(ctx, sqlc.CountOrganizationsParams{OrgID: orgID, Column1: search})
	if err != nil {
		return nil, 0, dbError("count organizations", err)
	}

	result := make([]organizationsmodel.Organization, len(orgs))
	for i, org := range orgs {
		result[i] = organizationsmodel.Organization{
			ID:          org.ID,
			Login:       org.Login,
			Name:        org.Name,
			Description: org.Description,
			AvatarURL:   org.AvatarUrl,
			JoinPolicy:  accessmodel.JoinPolicy(org.JoinPolicy),
			TimeZone:    org.TimeZone,
			CreatedAt:   org.CreatedAt,
			UpdatedAt:   org.UpdatedAt,
		}
	}

	return result, safeInt32(count), nil
}

func (r *OrganizationsRepo) UpdateOrganization(ctx context.Context, id uuid.UUID, input *organizationsmodel.UpdateOrganizationInput) error {
	params := sqlc.UpdateOrganizationParams{
		ID: id,
	}

	if input.Login != nil {
		params.Login = input.Login
	}
	if input.Name != nil {
		params.Name = input.Name
	}
	if input.Description != nil {
		params.Description = input.Description
	}
	if input.AvatarURL != nil {
		params.AvatarUrl = input.AvatarURL
	}
	if input.JoinPolicy != nil {
		params.JoinPolicy = input.JoinPolicy
	}
	params.TimeZone = input.TimeZone

	if err := r.q.UpdateOrganization(ctx, params); err != nil {
		return dbError("update organization", err)
	}

	return nil
}

func (r *OrganizationsRepo) DeleteOrganization(ctx context.Context, id uuid.UUID) error {
	if err := r.q.DeleteOrganization(ctx, id); err != nil {
		return dbError("delete organization", err)
	}
	return nil
}

func (r *OrganizationsRepo) AddMember(ctx context.Context, orgID, userID uuid.UUID, role accessmodel.OrganizationRole) error {
	return r.AddMemberWithDisplayName(ctx, orgID, userID, role, nil)
}

func (r *OrganizationsRepo) AddMemberWithDisplayName(ctx context.Context, orgID, userID uuid.UUID, role accessmodel.OrganizationRole, name *string) error {
	if err := r.q.AddOrganizationMember(ctx, sqlc.AddOrganizationMemberParams{
		DisplayName:    name,
		OrganizationID: orgID,
		UserID:         userID,
		Role:           role,
	}); err != nil {
		return dbError("add organization member", err)
	}
	return nil
}

func (r *OrganizationsRepo) GetMember(ctx context.Context, orgID, userID uuid.UUID) (*organizationsmodel.OrganizationMember, error) {
	member, err := r.q.GetOrganizationMember(ctx, sqlc.GetOrganizationMemberParams{
		OrganizationID: orgID,
		UserID:         userID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, pkg.Wrap(pkg.ErrNotFound, err, "organization member not found")
		}
		return nil, dbError("get organization member", err)
	}

	return mapOrganizationMember(member), nil
}

func mapOrganizationMember(member sqlc.OrganizationMember) *organizationsmodel.OrganizationMember {
	return &organizationsmodel.OrganizationMember{
		OrganizationID: member.OrganizationID,
		DisplayName:    member.DisplayName,
		UserID:         member.UserID,
		Role:           accessmodel.OrganizationRole(member.Role),
		CreatedAt:      member.CreatedAt,
	}
}

func (r *OrganizationsRepo) ListMembers(ctx context.Context, orgID uuid.UUID) ([]organizationsmodel.OrganizationMember, error) {
	members, err := r.q.ListOrganizationMembers(ctx, orgID)
	if err != nil {
		return nil, dbError("list organization members", err)
	}

	result := make([]organizationsmodel.OrganizationMember, len(members))
	for i, m := range members {
		result[i] = mapListedOrganizationMember(sqlc.ListOrganizationMembersRow(m))
	}

	return result, nil
}

func (r *OrganizationsRepo) ListAdminUserIDs(ctx context.Context, orgID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := r.q.ListOrganizationAdminUserIDs(ctx, orgID)
	if err != nil {
		return nil, dbError("list organization admin user ids", err)
	}
	return ids, nil
}

func (r *OrganizationsRepo) ListMembersPage(ctx context.Context, orgID uuid.UUID, request paging.Request) ([]organizationsmodel.OrganizationMember, int32, error) {
	request, err := request.Normalize()
	if err != nil {
		return nil, 0, err
	}

	members, err := r.q.ListOrganizationMembersPage(ctx, sqlc.ListOrganizationMembersPageParams{OrganizationID: orgID, PageSize: request.PageSize, PageOffset: request.Offset()})
	if err != nil {
		return nil, 0, dbError("list organization members", err)
	}

	result := make([]organizationsmodel.OrganizationMember, len(members))
	for i, m := range members {
		result[i] = mapListedOrganizationMember(sqlc.ListOrganizationMembersRow(m))
	}

	count, err := r.q.CountOrganizationMembers(ctx, orgID)
	if err != nil {
		return nil, 0, dbError("list members page", err)
	}
	return result, safeInt32(count), nil
}

func mapListedOrganizationMember(m sqlc.ListOrganizationMembersRow) organizationsmodel.OrganizationMember {
	var email string
	if m.Email != nil {
		email = *m.Email
	}
	return organizationsmodel.OrganizationMember{
		OrganizationID:          m.OrganizationID,
		UserID:                  m.UserID,
		Role:                    accessmodel.OrganizationRole(m.Role),
		Kind:                    accessmodel.UserKind(m.Kind),
		ManagedByOrganizationID: m.ManagedByOrganizationID,
		DisplayName:             m.DisplayName,
		Username:                m.Username,
		Email:                   email,
		CreatedAt:               m.CreatedAt,
	}
}

func (r *OrganizationsRepo) UpdateMemberRole(ctx context.Context, orgID, userID uuid.UUID, role accessmodel.OrganizationRole) error {
	if err := r.q.UpdateOrganizationMemberRole(ctx, sqlc.UpdateOrganizationMemberRoleParams{
		OrganizationID: orgID,
		UserID:         userID,
		Role:           role,
	}); err != nil {
		return dbError("update organization member role", err)
	}
	return nil
}

func (r *OrganizationsRepo) RemoveMember(ctx context.Context, orgID, userID uuid.UUID) error {
	// Lock the departing membership so cleanup sees dependent rows committed by concurrent attachments.
	if _, err := r.q.LockOrganizationMember(ctx, sqlc.LockOrganizationMemberParams{OrganizationID: orgID, UserID: userID}); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return dbError("remove member", err)
	}
	if err := r.q.RemoveTeamMembersByOrgAndUser(ctx, sqlc.RemoveTeamMembersByOrgAndUserParams{OrganizationID: orgID, UserID: userID}); err != nil {
		return dbError("remove member", err)
	}
	if err := r.q.RemoveContestMembersByOrgAndUser(ctx, sqlc.RemoveContestMembersByOrgAndUserParams{OrganizationID: orgID, UserID: userID}); err != nil {
		return dbError("remove member", err)
	}
	if err := r.q.RemoveProblemMembersByOrgAndUser(ctx, sqlc.RemoveProblemMembersByOrgAndUserParams{OrganizationID: orgID, UserID: userID}); err != nil {
		return dbError("remove member", err)
	}

	if err := r.q.RemoveOrganizationMember(ctx, sqlc.RemoveOrganizationMemberParams{
		OrganizationID: orgID,
		UserID:         userID,
	}); err != nil {
		return dbError("remove organization member", err)
	}
	return nil
}

func (r *OrganizationsRepo) GetUserOrganizations(ctx context.Context, userID uuid.UUID) ([]organizationsmodel.Organization, error) {
	orgs, err := r.q.GetUserOrganizations(ctx, userID)
	if err != nil {
		return nil, dbError("get user organizations", err)
	}

	result := make([]organizationsmodel.Organization, len(orgs))
	for i, org := range orgs {
		result[i] = organizationsmodel.Organization{
			ID:          org.ID,
			Login:       org.Login,
			Name:        org.Name,
			Description: org.Description,
			AvatarURL:   org.AvatarUrl,
			JoinPolicy:  accessmodel.JoinPolicy(org.JoinPolicy),
			TimeZone:    org.TimeZone,
			CreatedAt:   org.CreatedAt,
			UpdatedAt:   org.UpdatedAt,
		}
	}

	return result, nil
}

func (r *OrganizationsRepo) ResolveUserOrganizationID(ctx context.Context, userID uuid.UUID, requestedOrgID *uuid.UUID) (uuid.UUID, bool, error) {
	var orgID uuid.UUID
	var err error

	if requestedOrgID == nil {
		orgID, err = r.q.GetLatestUserOrganizationID(ctx, userID)
	} else {
		orgID, err = r.q.GetSpecificUserOrganizationID(ctx, sqlc.GetSpecificUserOrganizationIDParams{
			UserID:         userID,
			OrganizationID: *requestedOrgID,
		})
	}

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil(), false, nil
		}
		return uuid.Nil(), false, dbError("resolve user organization", err)
	}

	return orgID, true, nil
}

func (r *OrganizationsRepo) CreateJoinRequest(ctx context.Context, input *organizationsmodel.CreateOrganizationJoinRequestInput) (*organizationsmodel.OrganizationJoinRequest, error) {
	id := uuid.New()
	row, err := r.q.CreateOrganizationJoinRequest(ctx, sqlc.CreateOrganizationJoinRequestParams{
		ID:             id,
		OrganizationID: input.OrganizationID,
		UserID:         input.UserID,
		Message:        input.Message,
	})
	if err != nil {
		return nil, dbError("create organization join request", err)
	}

	return r.GetJoinRequestByID(ctx, row.ID)
}

func (r *OrganizationsRepo) GetJoinRequestByID(ctx context.Context, id uuid.UUID) (*organizationsmodel.OrganizationJoinRequest, error) {
	row, err := r.q.GetOrganizationJoinRequestByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, pkg.ErrNotFound
		}
		return nil, dbError("get organization join request", err)
	}

	var email string
	if row.Email != nil {
		email = *row.Email
	}

	reviewedBy := row.ReviewedBy

	return &organizationsmodel.OrganizationJoinRequest{
		ID:                row.ID,
		OrganizationID:    row.OrganizationID,
		OrganizationName:  row.OrganizationName,
		OrganizationLogin: row.OrganizationLogin,
		UserID:            row.UserID,
		Username:          row.Username,
		Email:             email,
		Message:           row.Message,
		Status:            organizationsmodel.RequestStatus(row.Status),
		ReviewedBy:        reviewedBy,
		ReviewerUsername:  row.ReviewerUsername,
		CreatedAt:         row.CreatedAt,
		UpdatedAt:         row.UpdatedAt,
	}, nil
}

func (r *OrganizationsRepo) GetPendingJoinRequest(ctx context.Context, orgID, userID uuid.UUID) (*organizationsmodel.OrganizationJoinRequest, error) {
	row, err := r.q.GetPendingOrganizationJoinRequest(ctx, sqlc.GetPendingOrganizationJoinRequestParams{
		OrganizationID: orgID,
		UserID:         userID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, dbError("get pending organization join request", err)
	}

	return r.GetJoinRequestByID(ctx, row.ID)
}

//nolint:dupl // Mirrors ListContestJoinRequests for a different request type.
func (r *OrganizationsRepo) ListJoinRequests(ctx context.Context, orgID uuid.UUID, status *string) ([]organizationsmodel.OrganizationJoinRequest, error) {
	rows, err := r.q.ListOrganizationJoinRequests(ctx, sqlc.ListOrganizationJoinRequestsParams{
		OrganizationID: orgID,
		Status:         status,
	})
	if err != nil {
		return nil, dbError("list organization join requests", err)
	}

	requests := make([]organizationsmodel.OrganizationJoinRequest, len(rows))
	for i, row := range rows {
		var email string
		if row.Email != nil {
			email = *row.Email
		}
		reviewedBy := row.ReviewedBy
		requests[i] = organizationsmodel.OrganizationJoinRequest{
			ID:               row.ID,
			OrganizationID:   row.OrganizationID,
			UserID:           row.UserID,
			Username:         row.Username,
			Email:            email,
			Message:          row.Message,
			Status:           organizationsmodel.RequestStatus(row.Status),
			ReviewedBy:       reviewedBy,
			ReviewerUsername: row.ReviewerUsername,
			CreatedAt:        row.CreatedAt,
			UpdatedAt:        row.UpdatedAt,
		}
	}
	return requests, nil
}

func (r *OrganizationsRepo) ListUserJoinRequests(ctx context.Context, userID uuid.UUID) ([]organizationsmodel.OrganizationJoinRequest, error) {
	rows, err := r.q.ListUserOrganizationJoinRequests(ctx, userID)
	if err != nil {
		return nil, dbError("list user organization join requests", err)
	}

	requests := make([]organizationsmodel.OrganizationJoinRequest, len(rows))
	for i, row := range rows {
		requests[i] = organizationsmodel.OrganizationJoinRequest{
			ID:                row.ID,
			OrganizationID:    row.OrganizationID,
			OrganizationName:  row.OrganizationName,
			OrganizationLogin: row.OrganizationLogin,
			UserID:            row.UserID,
			Message:           row.Message,
			Status:            organizationsmodel.RequestStatus(row.Status),
			CreatedAt:         row.CreatedAt,
			UpdatedAt:         row.UpdatedAt,
		}
	}
	return requests, nil
}

func (r *OrganizationsRepo) UpdateJoinRequestStatus(ctx context.Context, id uuid.UUID, status organizationsmodel.RequestStatus, reviewedBy *uuid.UUID) error {
	pgReviewedBy := reviewedBy
	affected, err := r.q.UpdateOrganizationJoinRequestStatus(ctx, sqlc.UpdateOrganizationJoinRequestStatusParams{
		ID:         id,
		Status:     string(status),
		ReviewedBy: pgReviewedBy,
	})
	if err != nil {
		return dbError("update join request status", err)
	}
	if affected != 1 {
		return pkg.Wrap(pkg.ErrRequestResolved, nil, "request is no longer pending")
	}
	return nil
}

func (r *OrganizationsRepo) ListProblemShares(ctx context.Context, ownerOrgID uuid.UUID) ([]organizationsmodel.ProblemShare, error) {
	rows, err := r.q.ListOrganizationProblemShares(ctx, ownerOrgID)
	if err != nil {
		return nil, dbError("list organization problem shares", err)
	}
	shares := make([]organizationsmodel.ProblemShare, len(rows))
	for i, row := range rows {
		shares[i] = organizationsmodel.ProblemShare{
			OrganizationID: row.ID,
			Login:          row.Login,
			Name:           row.Name,
			CreatedAt:      row.CreatedAt,
		}
	}
	return shares, nil
}

func (r *OrganizationsRepo) AddProblemShare(ctx context.Context, ownerOrgID, targetOrgID uuid.UUID) error {
	if err := r.q.AddOrganizationProblemShare(ctx, sqlc.AddOrganizationProblemShareParams{
		OwnerOrgID:  ownerOrgID,
		TargetOrgID: targetOrgID,
	}); err != nil {
		return dbError("add organization problem share", err)
	}
	return nil
}

func (r *OrganizationsRepo) RemoveProblemShare(ctx context.Context, ownerOrgID, targetOrgID uuid.UUID) error {
	affected, err := r.q.RemoveOrganizationProblemShare(ctx, sqlc.RemoveOrganizationProblemShareParams{
		OwnerOrgID:  ownerOrgID,
		TargetOrgID: targetOrgID,
	})
	if err != nil {
		return dbError("remove organization problem share", err)
	}
	if affected == 0 {
		return pkg.Wrap(pkg.ErrNotFound, nil, "problem share not found")
	}
	return nil
}

func (r *OrganizationsRepo) ListDirectAccess(ctx context.Context, t organizationsmodel.AccessTarget, search string, skip int64) ([]organizationsmodel.DirectAccess, error) {
	params := sqlc.ListDirectProblemAccessParams{IsTeam: t.Team, TargetID: t.ID, OrgID: t.OrganizationID, Search: search, SkipRows: skip}
	var items []organizationsmodel.DirectAccess
	if t.Contest {
		rows, err := r.q.ListDirectContestAccess(ctx, sqlc.ListDirectContestAccessParams(params))
		if err != nil {
			return nil, dbError("list contest grants", err)
		}
		for _, v := range rows {
			items = append(items, organizationsmodel.DirectAccess{
				ID: v.ID, Title: v.Title, Role: v.DirectRole, ContestLogin: v.Login,
				Visibility: string(v.Visibility), StartTime: v.StartTime, EndTime: v.EndTime,
			})
		}
	} else {
		rows, err := r.q.ListDirectProblemAccess(ctx, params)
		if err != nil {
			return nil, dbError("list problem grants", err)
		}
		for _, v := range rows {
			items = append(items, organizationsmodel.DirectAccess{ID: v.ID, Title: v.Title, Role: v.DirectRole})
		}
	}
	return items, nil
}

func (r *OrganizationsRepo) SetDirectAccess(ctx context.Context, t organizationsmodel.AccessTarget, id uuid.UUID, grant bool) error {
	var n int64
	var err error
	switch {
	case t.Contest && t.Team && grant:
		n, err = r.q.GrantContestTeamAccess(ctx, sqlc.GrantContestTeamAccessParams{ID: id, TeamID: t.ID, OrganizationID: t.OrganizationID})
	case t.Contest && t.Team:
		n, err = r.q.RevokeContestTeamAccess(ctx, sqlc.RevokeContestTeamAccessParams{ContestID: id, TeamID: t.ID, OrganizationID: t.OrganizationID})
	case t.Contest && grant:
		n, err = r.q.GrantContestUserAccess(ctx, sqlc.GrantContestUserAccessParams{ID: id, UserID: t.ID, OrganizationID: t.OrganizationID})
	case t.Contest:
		n, err = r.q.RevokeContestUserAccess(ctx, sqlc.RevokeContestUserAccessParams{ContestID: id, UserID: t.ID, OrganizationID: t.OrganizationID})
	case t.Team && grant:
		n, err = r.q.GrantProblemTeamAccess(ctx, sqlc.GrantProblemTeamAccessParams{ID: id, TeamID: t.ID, OrganizationID: t.OrganizationID})
	case t.Team:
		n, err = r.q.RevokeProblemTeamAccess(ctx, sqlc.RevokeProblemTeamAccessParams{ProblemID: id, TeamID: t.ID, OrganizationID: t.OrganizationID})
	case grant:
		n, err = r.q.GrantProblemUserAccess(ctx, sqlc.GrantProblemUserAccessParams{ID: id, UserID: t.ID, OrganizationID: t.OrganizationID})
	default:
		n, err = r.q.RevokeProblemUserAccess(ctx, sqlc.RevokeProblemUserAccessParams{ProblemID: id, UserID: t.ID, OrganizationID: t.OrganizationID})
	}
	if err != nil {
		return dbError("change direct access", err)
	}
	if n == 0 {
		return pkg.ErrConflict
	}
	return nil
}

func (r *OrganizationsRepo) UpdateMemberDisplayName(ctx context.Context, orgID, userID uuid.UUID, name *string) error {
	n, err := r.q.UpdateMemberDisplayName(ctx, sqlc.UpdateMemberDisplayNameParams{OrganizationID: orgID, UserID: userID, DisplayName: name})
	if err != nil {
		return dbError("update member display name", err)
	}
	if n == 0 {
		return pkg.ErrNotFound
	}
	return nil
}
