package organizations

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/access"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	identitymodel "github.com/brawler2011/gate/backend/internal/identity/model"
	notificationsmodel "github.com/brawler2011/gate/backend/internal/notifications/model"
	organizationsmodel "github.com/brawler2011/gate/backend/internal/organizations/model"
	paging "github.com/brawler2011/gate/backend/internal/page"
	"github.com/brawler2011/gate/backend/pkg"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/sync/errgroup"
)

type OrganizationsUseCase struct {
	repo            OrganizationsRepo
	usersRepo       UsersRepo
	access          access.Loader
	transactor      OrganizationTransactions
	notificationsUC NotificationsUC
}

func NewOrganizationsUseCase(
	repo OrganizationsRepo,
	usersRepo UsersRepo,
	loader access.Loader,
	transactor OrganizationTransactions,
	notificationsUC NotificationsUC,
) *OrganizationsUseCase {
	return &OrganizationsUseCase{
		repo:            repo,
		usersRepo:       usersRepo,
		access:          loader,
		transactor:      transactor,
		notificationsUC: notificationsUC,
	}
}

func (uc *OrganizationsUseCase) CreateOrganization(ctx context.Context, input *organizationsmodel.CreateOrganizationInput) (*organizationsmodel.Organization, error) {
	if err := accessmodel.RequireAdmin(ctx); err != nil {
		return nil, err
	}
	var org *organizationsmodel.Organization
	err := access.WithinActor(ctx, uc.transactor, func(tx OrganizationTxStore, creator accessmodel.User) error {
		if !creator.IsAdmin() {
			return pkg.ErrForbidden
		}

		var err error
		org, err = tx.CreateOrganization(ctx, input)
		if err != nil {
			return fmt.Errorf("create organization: %w", err)
		}

		err = tx.AddMember(ctx, org.ID, creator.Id, accessmodel.OrganizationOwner)
		if err != nil {
			return fmt.Errorf("add creator as owner: %w", err)
		}

		return nil
	})

	if err != nil {
		return nil, err
	}

	return org, nil
}

func (uc *OrganizationsUseCase) GetOrganizationByID(ctx context.Context, id uuid.UUID) (*organizationsmodel.Organization, error) {
	org, err := uc.repo.GetOrganizationByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if _, err := access.Organization(ctx, uc.access, org.ID, accessmodel.OrganizationView); err != nil {
		return nil, err
	}
	return org, nil
}

func (uc *OrganizationsUseCase) GetOrganizationByLogin(ctx context.Context, login string) (*organizationsmodel.Organization, error) {
	org, err := uc.repo.GetOrganizationByLogin(ctx, login)
	if err != nil {
		return nil, err
	}
	if _, err := access.Organization(ctx, uc.access, org.ID, accessmodel.OrganizationView); err != nil {
		return nil, err
	}
	return org, nil
}

func (uc *OrganizationsUseCase) ListOrganizations(ctx context.Context, filter *organizationsmodel.OrganizationFilter) (*organizationsmodel.OrganizationList, error) {
	if filter == nil {
		return nil, pkg.ErrInvalid
	}
	normalized := *filter
	var err error
	normalized.Page, normalized.PageSize, err = paging.Normalize(filter.Page, filter.PageSize, 50)
	if err != nil {
		return nil, err
	}
	filter = &normalized
	orgs, total, err := uc.repo.ListOrganizations(ctx, filter)
	if err != nil {
		return nil, err
	}

	return &organizationsmodel.OrganizationList{
		Organizations: orgs,
		Pagination:    paging.NewPagination(filter.Page, filter.PageSize, total),
	}, nil
}

func (uc *OrganizationsUseCase) UpdateOrganizationByLogin(ctx context.Context, login string, input *organizationsmodel.UpdateOrganizationInput) error {
	org, err := uc.repo.GetOrganizationByLogin(ctx, login)
	if err != nil {
		return err
	}
	if input.TimeZone != nil && !organizationsmodel.ValidTimeZone(*input.TimeZone) {
		return pkg.AtField("/time_zone", pkg.Wrap(pkg.ErrFormat, nil, "unknown time zone"))
	}
	return access.WithinOrganization(ctx, uc.transactor, org.ID, accessmodel.OrganizationManage, func(tx OrganizationTxStore, _ access.OrganizationAccess) error {
		if err := tx.UpdateOrganization(ctx, org.ID, input); err != nil {
			return err
		}
		return tx.QueueOrganizationBooklets(ctx, org.ID)
	})
}

func (uc *OrganizationsUseCase) DeleteOrganizationByLogin(ctx context.Context, login string) error {
	org, err := uc.repo.GetOrganizationByLogin(ctx, login)
	if err != nil {
		return err
	}
	return access.WithinOrganization(ctx, uc.transactor, org.ID, accessmodel.OrganizationDelete, func(tx OrganizationTxStore, _ access.OrganizationAccess) error {
		return tx.DeleteOrganization(ctx, org.ID)
	})
}

// AddMember skips the user's consent, so only site administrators may use it.
func (uc *OrganizationsUseCase) AddMember(ctx context.Context, input *organizationsmodel.AddOrganizationMemberInput) error {
	return access.WithinOrganization(ctx, uc.transactor, input.OrganizationID, accessmodel.OrganizationManageMembers, func(tx OrganizationTxStore, a access.OrganizationAccess) error {
		if !a.Actor.IsAdmin() {
			return pkg.ErrForbidden
		}
		if _, err := tx.GetUserById(ctx, input.UserID); err != nil {
			return err
		}
		return tx.AddMember(ctx, input.OrganizationID, input.UserID, input.Role)
	})
}

func (uc *OrganizationsUseCase) AddMemberByLogin(ctx context.Context, login string, input *organizationsmodel.AddOrganizationMemberInput) error {
	org, err := uc.repo.GetOrganizationByLogin(ctx, login)
	if err != nil {
		return err
	}
	input.OrganizationID = org.ID
	return uc.AddMember(ctx, input)
}

func (uc *OrganizationsUseCase) ListMembersByLogin(ctx context.Context, login string, request paging.Request) (*paging.List[organizationsmodel.OrganizationMember], error) {
	org, err := uc.repo.GetOrganizationByLogin(ctx, login)
	if err != nil {
		return nil, err
	}
	orgID := org.ID
	if _, err := access.Organization(ctx, uc.access, orgID, accessmodel.OrganizationListMembers); err != nil {
		return nil, err
	}
	request, err = request.Normalize()
	if err != nil {
		return nil, err
	}
	items, total, err := uc.repo.ListMembersPage(ctx, orgID, request)
	if err != nil {
		return nil, err
	}
	return &paging.List[organizationsmodel.OrganizationMember]{Items: items, Pagination: paging.NewPagination(request.Page, request.PageSize, total)}, nil
}

func (uc *OrganizationsUseCase) UpdateMemberRole(ctx context.Context, login string, userID uuid.UUID, role accessmodel.OrganizationRole) error {
	org, err := uc.repo.GetOrganizationByLogin(ctx, login)
	if err != nil {
		return err
	}
	orgID := org.ID
	return uc.changeMember(ctx, orgID, userID, role, func(tx OrganizationTxStore) error { return tx.UpdateMemberRole(ctx, orgID, userID, role) })
}

func (uc *OrganizationsUseCase) RemoveMemberByLogin(ctx context.Context, login string, userID uuid.UUID) error {
	org, err := uc.repo.GetOrganizationByLogin(ctx, login)
	if err != nil {
		return err
	}
	return uc.changeMember(ctx, org.ID, userID, "", func(tx OrganizationTxStore) error { return tx.RemoveMember(ctx, org.ID, userID) })
}

// Members may lower or drop their own role without managing members.
func (uc *OrganizationsUseCase) changeMember(ctx context.Context, orgID, userID uuid.UUID, role accessmodel.OrganizationRole, write func(OrganizationTxStore) error) error {
	return access.WithinOrganization(ctx, uc.transactor, orgID, accessmodel.OrganizationView, func(tx OrganizationTxStore, a access.OrganizationAccess) error {
		member, err := tx.GetMember(ctx, orgID, userID)
		if err != nil {
			return err
		}
		if err := a.ChangeMember(userID, member.Role, role); err != nil {
			return err
		}
		return write(tx)
	})
}

func (uc *OrganizationsUseCase) BatchCreateUsers(
	ctx context.Context,
	input organizationsmodel.BatchCreateOrganizationUsersInput,
) (*organizationsmodel.BatchCreateOrganizationUsersResult, error) {
	if input.Kind != accessmodel.UserKindPersonal && input.Kind != accessmodel.UserKindManaged {
		return nil, pkg.AtField("/kind", pkg.ErrInvalid)
	}
	if (input.TeamID == nil) == (input.TeamName == nil) {
		return nil, pkg.AtField("/team_id", pkg.Invalid(pkg.ErrRequired, "provide exactly one team id or team name", nil))
	}
	count := int(input.Count)
	var names []string
	if input.DisplayNames != nil {
		if input.Count != 0 || len(input.DisplayNames) == 0 || len(input.DisplayNames) > 500 {
			return nil, pkg.AtField("/display_names", pkg.ErrInvalid)
		}
		names = make([]string, len(input.DisplayNames))
		for i, raw := range input.DisplayNames {
			name, err := normalizeDisplayName(raw)
			if err != nil || name == nil {
				return nil, pkg.AtField(fmt.Sprintf("/display_names/%d", i), pkg.ErrInvalid)
			}
			names[i] = *name
		}
		count = len(names)
	}
	if count < 1 || count > 500 {
		return nil, pkg.AtField("/count", pkg.Invalid(pkg.ErrRange, "count must be between 1 and 500", map[string]any{"min": 1, "max": 500}))
	}

	prefix := strings.TrimSpace(input.Prefix)
	if prefix == "" {
		return nil, pkg.AtField("/prefix", pkg.Invalid(pkg.ErrRequired, "prefix cannot be empty", nil))
	}
	if len(prefix) > 20 {
		return nil, pkg.AtField("/prefix", pkg.Invalid(pkg.ErrLength, "prefix cannot exceed 20 characters", map[string]any{"max": 20}))
	}

	org, err := uc.repo.GetOrganizationByLogin(ctx, input.OrgLogin)
	if err != nil {
		return nil, err
	}

	// Fail before hashing passwords; the transaction checks again.
	if _, err := access.Organization(ctx, uc.access, org.ID, accessmodel.OrganizationCreate); err != nil {
		return nil, err
	}

	var expiresAt *time.Time
	if input.TTLDays != nil {
		if *input.TTLDays < 1 || *input.TTLDays > 36500 {
			return nil, pkg.AtField("/ttl_days", pkg.Invalid(pkg.ErrRange, "invalid lifetime", map[string]any{"min": 1, "max": 36500}))
		}
		t := time.Now().UTC().AddDate(0, 0, int(*input.TTLDays))
		expiresAt = &t
	}

	padding := 2
	if count >= 100 {
		padding = 3
	}
	formatStr := fmt.Sprintf("%%s%%0%dd", padding)
	if err := identitymodel.UsernameValidate(fmt.Sprintf(formatStr, prefix, 1)); err != nil {
		return nil, pkg.AtField("/prefix", err)
	}

	type generatedCred struct {
		id           uuid.UUID
		password     string
		passwordHash string
	}

	creds := make([]generatedCred, count)
	g, hashCtx := errgroup.WithContext(ctx)
	g.SetLimit(max(1, runtime.GOMAXPROCS(0)))
	for i := range creds {
		g.Go(func() error {
			if err := hashCtx.Err(); err != nil {
				return err
			}
			pwd, err := pkg.GeneratePassword(10)
			if err != nil {
				return fmt.Errorf("generate password: %w", err)
			}
			hashed, err := bcrypt.GenerateFromPassword([]byte(pwd), bcrypt.DefaultCost)
			if err != nil {
				return pkg.Wrap(pkg.ErrInternal, err, "failed to hash password")
			}
			creds[i] = generatedCred{
				id:           uuid.New(),
				password:     pwd,
				passwordHash: string(hashed),
			}
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return nil, fmt.Errorf("prepare batch user credentials: %w", err)
	}

	var team *organizationsmodel.Team
	var manager *uuid.UUID
	if input.Kind == accessmodel.UserKindManaged {
		manager = &org.ID
	}
	var resultItems []organizationsmodel.BatchCreatedUserItem
	err = access.WithinOrganization(ctx, uc.transactor, org.ID, accessmodel.OrganizationCreate, func(tx OrganizationTxStore, a access.OrganizationAccess) error {
		var err error
		if input.TeamID != nil {
			ta, err := access.Team(ctx, tx, *input.TeamID, accessmodel.TeamManage)
			if err != nil {
				return err
			}
			if ta.Facts.OrganizationID != org.ID {
				return pkg.ErrForbidden
			}
			team, err = tx.GetTeamByID(ctx, *input.TeamID)
			if err != nil {
				return err
			}
		} else {
			team, err = createTeam(ctx, tx, organizationsmodel.CreateTeamInput{OrganizationID: org.ID, Name: *input.TeamName}, a.Actor.Id, "/team_name")
			if err != nil {
				return err
			}
		}
		existingUsernames, err := tx.ListExistingUsernamesByPrefix(ctx, prefix)
		if err != nil {
			return fmt.Errorf("list existing usernames: %w", err)
		}

		existingSet := make(map[string]struct{}, len(existingUsernames))
		for _, u := range existingUsernames {
			existingSet[strings.ToLower(u)] = struct{}{}
		}

		created := make([]organizationsmodel.BatchCreatedUserItem, 0, len(creds))
		currentIndex := 1
		for i, cred := range creds {
			var candidate string
			for {
				candidate = fmt.Sprintf(formatStr, prefix, currentIndex)
				currentIndex++
				if _, exists := existingSet[strings.ToLower(candidate)]; !exists {
					existingSet[strings.ToLower(candidate)] = struct{}{}
					break
				}
			}
			if err := identitymodel.UsernameValidate(candidate); err != nil {
				return pkg.AtField("/prefix", err)
			}

			if err := tx.CreateUser(ctx, identitymodel.CreateUserParams{
				Kind:                    input.Kind,
				MustChangePassword:      input.Kind == accessmodel.UserKindPersonal,
				ManagedByOrganizationID: manager,
				Id:                      cred.id,
				Username:                candidate,
				Role:                    accessmodel.UserRoleUser,
				PasswordHash:            cred.passwordHash,
				Email:                   nil,
				AvatarUrl:               nil,
				ExpiresAt:               expiresAt,
			}); err != nil {
				return fmt.Errorf("create user %s: %w", candidate, err)
			}

			var name *string
			if names != nil {
				name = &names[i]
			}
			if err := tx.AddMemberWithDisplayName(ctx, org.ID, cred.id, accessmodel.OrganizationMember, name); err != nil {
				return fmt.Errorf("add member %s to org: %w", candidate, err)
			}

			if err := tx.AddTeamMember(ctx, team.ID, cred.id, accessmodel.TeamMember); err != nil {
				return err
			}
			created = append(created, organizationsmodel.BatchCreatedUserItem{
				ID:          cred.id,
				Username:    candidate,
				DisplayName: name,
				Password:    cred.password,
				ExpiresAt:   expiresAt,
			})
		}

		resultItems = created
		return nil
	})
	if err != nil {
		return nil, err
	}

	return &organizationsmodel.BatchCreateOrganizationUsersResult{
		Team:  *team,
		Users: resultItems,
	}, nil
}

func (uc *OrganizationsUseCase) CreateJoinRequest(
	ctx context.Context,
	orgLogin string,
	message *string,
) (*organizationsmodel.OrganizationJoinRequest, bool, error) {
	org, err := uc.repo.GetOrganizationByLogin(ctx, orgLogin)
	if err != nil {
		return nil, false, err
	}

	var joined bool

	var req *organizationsmodel.OrganizationJoinRequest
	var pendingNotifications []notificationsmodel.Notification
	err = access.WithinActor(ctx, uc.transactor, func(tx OrganizationTxStore, user accessmodel.User) error {
		userID := user.Id
		org, err := tx.GetOrganizationByID(ctx, org.ID)
		if err != nil {
			return err
		}

		_, err = tx.GetMember(ctx, org.ID, userID)
		if err == nil {
			return pkg.Wrap(pkg.ErrAlreadyMember, nil, "already a member of the organization")
		}

		if err != nil && !errors.Is(err, pkg.ErrNotFound) {
			return err
		}

		if org.JoinPolicy == accessmodel.JoinInviteOnly {
			return pkg.Wrap(pkg.ErrInviteOnly, nil, "the organization accepts members by invitation only")
		}

		if org.JoinPolicy == accessmodel.JoinOpen {
			if err := tx.AddMember(ctx, org.ID, userID, accessmodel.OrganizationMember); err != nil {
				return fmt.Errorf("add member: %w", err)
			}
			joined = true
			return nil
		}

		pending, err := tx.GetPendingJoinRequest(ctx, org.ID, userID)
		if err != nil {
			return fmt.Errorf("get pending request: %w", err)
		}
		if pending != nil {
			return pkg.Wrap(pkg.ErrRequestPending, nil, "a join request is already pending")
		}

		req, err = tx.CreateJoinRequest(ctx, &organizationsmodel.CreateOrganizationJoinRequestInput{
			OrganizationID: org.ID,
			UserID:         userID,
			Message:        message,
		})
		if err != nil {
			return fmt.Errorf("create join request: %w", err)
		}

		adminIDs, err := tx.ListAdminUserIDs(ctx, org.ID)
		if err != nil {
			return err
		}

		pendingNotifications = nil
		link := fmt.Sprintf("/%s/members", org.Login)
		for _, adminID := range adminIDs {
			notification, err := tx.CreateNotification(ctx, &notificationsmodel.CreateNotificationInput{
				UserID: adminID,
				Type:   notificationsmodel.NotificationTypeOrgJoinRequest,
				Title:  fmt.Sprintf("Новая заявка в организацию %s", org.Name),
				Body:   fmt.Sprintf("Пользователь @%s подал заявку на вступление в организацию %s", user.Username, org.Name),
				Link:   &link,
				Data: map[string]interface{}{
					"organization_id":    org.ID.String(),
					"organization_name":  org.Name,
					"organization_login": org.Login,
					"applicant_id":       userID.String(),
					"applicant_username": user.Username,
					"request_id":         req.ID.String(),
				},
			})
			if err != nil {
				return err
			}
			pendingNotifications = append(pendingNotifications, *notification)
		}

		return nil
	})
	if err != nil {
		return nil, false, err
	}

	for _, notification := range pendingNotifications {
		if uc.notificationsUC != nil {
			uc.notificationsUC.SendEmail(ctx, notification)
		}
	}

	return req, joined, nil
}

func (uc *OrganizationsUseCase) ListJoinRequests(ctx context.Context, orgLogin string) ([]organizationsmodel.OrganizationJoinRequest, error) {
	org, err := uc.repo.GetOrganizationByLogin(ctx, orgLogin)
	if err != nil {
		return nil, err
	}
	if _, err := access.Organization(ctx, uc.access, org.ID, accessmodel.OrganizationManageMembers); err != nil {
		return nil, err
	}

	status := string(organizationsmodel.RequestStatusPending)
	return uc.repo.ListJoinRequests(ctx, org.ID, &status)
}

func (uc *OrganizationsUseCase) CancelJoinRequest(ctx context.Context, orgLogin string, requestID uuid.UUID) error {
	org, err := uc.repo.GetOrganizationByLogin(ctx, orgLogin)
	if err != nil {
		return err
	}

	return access.WithinActor(ctx, uc.transactor, func(tx OrganizationTxStore, user accessmodel.User) error {
		req, err := tx.GetJoinRequestByID(ctx, requestID)
		if err != nil {
			return err
		}
		if req.OrganizationID != org.ID || req.UserID != user.Id {
			return pkg.Wrap(pkg.ErrNotFound, nil, "join request not found")
		}
		if req.Status != organizationsmodel.RequestStatusPending {
			return pkg.Wrap(pkg.ErrRequestResolved, nil, "the request is already resolved")
		}
		return tx.UpdateJoinRequestStatus(ctx, req.ID, organizationsmodel.RequestStatusCanceled, nil)
	})
}

func (uc *OrganizationsUseCase) ApproveJoinRequest(
	ctx context.Context,
	orgLogin string,
	requestID uuid.UUID,
	role accessmodel.OrganizationRole,
) error {
	reviewerID := accessmodel.UserFromContext(ctx).Id
	org, err := uc.repo.GetOrganizationByLogin(ctx, orgLogin)
	if err != nil {
		return err
	}

	var pendingNotifications []notificationsmodel.Notification
	err = access.WithinOrganization(ctx, uc.transactor, org.ID, accessmodel.OrganizationManageMembers, func(tx OrganizationTxStore, a access.OrganizationAccess) error {
		req, err := tx.GetJoinRequestByID(ctx, requestID)
		if err != nil {
			return err
		}
		if req.OrganizationID != org.ID {
			return pkg.Wrap(pkg.ErrNotFound, nil, "request does not belong to this organization")
		}
		if req.Status != organizationsmodel.RequestStatusPending {
			return pkg.Wrap(pkg.ErrRequestResolved, nil, "the request is already resolved")
		}
		if err := a.ChangeMember(req.UserID, "", role); err != nil {
			return err
		}

		if err := tx.UpdateJoinRequestStatus(ctx, req.ID, organizationsmodel.RequestStatusApproved, &reviewerID); err != nil {
			return fmt.Errorf("update join request status: %w", err)
		}

		if err := tx.AddMember(ctx, req.OrganizationID, req.UserID, role); err != nil {
			return fmt.Errorf("add member: %w", err)
		}

		link := fmt.Sprintf("/%s", org.Login)
		notification, err := tx.CreateNotification(ctx, &notificationsmodel.CreateNotificationInput{
			UserID: req.UserID,
			Type:   notificationsmodel.NotificationTypeOrgJoinApproved,
			Title:  fmt.Sprintf("Заявка в организацию %s одобрена", org.Name),
			Body:   fmt.Sprintf("Ваша заявка на вступление в организацию %s была одобрена. Добро пожаловать!", org.Name),
			Link:   &link,
			Data: map[string]interface{}{
				"organization_id":    org.ID.String(),
				"organization_name":  org.Name,
				"organization_login": org.Login,
				"request_id":         req.ID.String(),
			},
		})
		if err != nil {
			return err
		}
		pendingNotifications = append(pendingNotifications, *notification)

		return nil
	})
	if err != nil {
		return err
	}

	for _, notification := range pendingNotifications {
		if uc.notificationsUC != nil {
			uc.notificationsUC.SendEmail(ctx, notification)
		}
	}

	return nil
}

func (uc *OrganizationsUseCase) RejectJoinRequest(ctx context.Context, orgLogin string, requestID uuid.UUID) error {
	reviewerID := accessmodel.UserFromContext(ctx).Id
	org, err := uc.repo.GetOrganizationByLogin(ctx, orgLogin)
	if err != nil {
		return err
	}

	var pendingNotifications []notificationsmodel.Notification
	err = access.WithinOrganization(ctx, uc.transactor, org.ID, accessmodel.OrganizationManageMembers, func(tx OrganizationTxStore, _ access.OrganizationAccess) error {
		req, err := tx.GetJoinRequestByID(ctx, requestID)
		if err != nil {
			return err
		}
		if req.OrganizationID != org.ID {
			return pkg.Wrap(pkg.ErrNotFound, nil, "request does not belong to this organization")
		}
		if req.Status != organizationsmodel.RequestStatusPending {
			return pkg.Wrap(pkg.ErrRequestResolved, nil, "the request is already resolved")
		}

		if err := tx.UpdateJoinRequestStatus(ctx, req.ID, organizationsmodel.RequestStatusRejected, &reviewerID); err != nil {
			return fmt.Errorf("update join request status: %w", err)
		}

		link := fmt.Sprintf("/%s", org.Login)
		notification, err := tx.CreateNotification(ctx, &notificationsmodel.CreateNotificationInput{
			UserID: req.UserID,
			Type:   notificationsmodel.NotificationTypeOrgJoinRejected,
			Title:  fmt.Sprintf("Заявка в организацию %s отклонена", org.Name),
			Body:   fmt.Sprintf("Ваша заявка на вступление в организацию %s была отклонена.", org.Name),
			Link:   &link,
			Data: map[string]interface{}{
				"organization_id":    org.ID.String(),
				"organization_name":  org.Name,
				"organization_login": org.Login,
				"request_id":         req.ID.String(),
			},
		})
		if err != nil {
			return err
		}
		pendingNotifications = append(pendingNotifications, *notification)

		return nil
	})
	if err != nil {
		return err
	}

	for _, notification := range pendingNotifications {
		if uc.notificationsUC != nil {
			uc.notificationsUC.SendEmail(ctx, notification)
		}
	}

	return nil
}

func (uc *OrganizationsUseCase) GetMyPendingJoinRequest(ctx context.Context, orgLogin string) (*organizationsmodel.OrganizationJoinRequest, error) {
	user := accessmodel.UserFromContext(ctx)
	org, err := uc.repo.GetOrganizationByLogin(ctx, orgLogin)
	if err != nil {
		return nil, err
	}
	return uc.repo.GetPendingJoinRequest(ctx, org.ID, user.Id)
}

func (uc *OrganizationsUseCase) ListProblemShares(ctx context.Context, orgLogin string) ([]organizationsmodel.ProblemShare, error) {
	org, err := uc.repo.GetOrganizationByLogin(ctx, orgLogin)
	if err != nil {
		return nil, err
	}
	if _, err := access.Organization(ctx, uc.access, org.ID, accessmodel.OrganizationListShares); err != nil {
		return nil, err
	}
	return uc.repo.ListProblemShares(ctx, org.ID)
}

func (uc *OrganizationsUseCase) AddProblemShare(ctx context.Context, orgLogin, targetLogin string) error {
	org, err := uc.repo.GetOrganizationByLogin(ctx, orgLogin)
	if err != nil {
		return err
	}
	targetLogin = strings.TrimSpace(targetLogin)
	if targetLogin == "" {
		return pkg.AtField("/target_login", pkg.Invalid(pkg.ErrRequired, "target organization login is required", nil))
	}
	return access.WithinOrganization(ctx, uc.transactor, org.ID, accessmodel.OrganizationManage, func(tx OrganizationTxStore, _ access.OrganizationAccess) error {
		target, err := tx.GetOrganizationByLogin(ctx, targetLogin)
		if err != nil {
			return err
		}
		if target.ID == org.ID {
			return pkg.AtField("/target_login", pkg.Wrap(pkg.ErrInvalid, nil, "cannot share problem bank with the same organization"))
		}
		return tx.AddProblemShare(ctx, org.ID, target.ID)
	})
}

func (uc *OrganizationsUseCase) RemoveProblemShare(ctx context.Context, orgLogin, targetLogin string) error {
	org, err := uc.repo.GetOrganizationByLogin(ctx, orgLogin)
	if err != nil {
		return err
	}
	return access.WithinOrganization(ctx, uc.transactor, org.ID, accessmodel.OrganizationManage, func(tx OrganizationTxStore, _ access.OrganizationAccess) error {
		target, err := tx.GetOrganizationByLogin(ctx, targetLogin)
		if err != nil {
			return err
		}
		return tx.RemoveProblemShare(ctx, org.ID, target.ID)
	})
}

// Organization admins can manage the base role on every resource in their organization.
func (uc *OrganizationsUseCase) withAccessTarget(ctx context.Context, login string, target organizationsmodel.AccessTarget, fn func(OrganizationTxStore, organizationsmodel.AccessTarget) error) error {
	org, err := uc.repo.GetOrganizationByLogin(ctx, login)
	if err != nil {
		return err
	}
	target.OrganizationID = org.ID
	return access.WithinOrganization(ctx, uc.transactor, org.ID, accessmodel.OrganizationManageMembers, func(tx OrganizationTxStore, _ access.OrganizationAccess) error {
		if target.Team {
			team, err := tx.GetTeamByID(ctx, target.ID)
			if err != nil {
				return err
			}
			if team.OrganizationID != org.ID {
				return pkg.ErrNotFound
			}
		} else if _, err := tx.GetMember(ctx, org.ID, target.ID); err != nil {
			return err
		}
		return fn(tx, target)
	})
}

func (uc *OrganizationsUseCase) ListDirectAccess(ctx context.Context, login string, target organizationsmodel.AccessTarget, search string, page int32) ([]organizationsmodel.DirectAccess, error) {
	var items []organizationsmodel.DirectAccess
	err := uc.withAccessTarget(ctx, login, target, func(tx OrganizationTxStore, t organizationsmodel.AccessTarget) error {
		var err error
		items, err = tx.ListDirectAccess(ctx, t, search, int64(page-1)*organizationsmodel.AccessPageSize)
		return err
	})
	return items, err
}

func (uc *OrganizationsUseCase) SetDirectAccess(ctx context.Context, login string, target organizationsmodel.AccessTarget, resource uuid.UUID, grant bool) error {
	return uc.withAccessTarget(ctx, login, target, func(tx OrganizationTxStore, t organizationsmodel.AccessTarget) error {
		return tx.SetDirectAccess(ctx, t, resource, grant)
	})
}

func (uc *OrganizationsUseCase) ResetManagedPassword(ctx context.Context, login string, id uuid.UUID, password string) error {
	org, err := uc.repo.GetOrganizationByLogin(ctx, login)
	if err != nil {
		return err
	}
	if _, err := access.Organization(ctx, uc.access, org.ID, accessmodel.OrganizationManageMembers); err != nil {
		return err
	}
	if err := identitymodel.PasswordValidate(password); err != nil {
		return pkg.AtField("/password", err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return pkg.Wrap(pkg.ErrInternal, err, "hash managed account password")
	}
	return access.WithinOrganization(ctx, uc.transactor, org.ID, accessmodel.OrganizationManageMembers, func(tx OrganizationTxStore, _ access.OrganizationAccess) error {
		if err := tx.LockUser(ctx, id); err != nil {
			return pkg.OnNotFound(err, pkg.ErrForbidden, "unknown account")
		}
		target, err := tx.GetUserById(ctx, id)
		if err != nil {
			return pkg.OnNotFound(err, pkg.ErrForbidden, "unknown account")
		}
		if !target.IsManaged() || target.ManagedByOrganizationID == nil || *target.ManagedByOrganizationID != org.ID {
			return pkg.ErrForbidden
		}
		if _, err := tx.GetMember(ctx, org.ID, id); err != nil {
			return pkg.OnNotFound(err, pkg.ErrForbidden, "not a member")
		}
		if err := tx.UpdateUserPassword(ctx, id, string(hash)); err != nil {
			return err
		}
		return tx.DeleteSessionsByUserID(ctx, id)
	})
}

func normalizeDisplayName(raw string) (*string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(name) > 120 {
		return nil, pkg.Invalid(pkg.ErrLength, "display name exceeds 120 characters", map[string]any{"max": 120})
	}
	return &name, nil
}

func (uc *OrganizationsUseCase) UpdateMemberDisplayName(ctx context.Context, login string, id uuid.UUID, raw string) error {
	name, err := normalizeDisplayName(raw)
	if err != nil {
		return pkg.AtField("/display_name", err)
	}
	org, err := uc.repo.GetOrganizationByLogin(ctx, login)
	if err != nil {
		return err
	}
	return access.WithinOrganization(ctx, uc.transactor, org.ID, accessmodel.OrganizationCreate, func(tx OrganizationTxStore, _ access.OrganizationAccess) error {
		return tx.UpdateMemberDisplayName(ctx, org.ID, id, name)
	})
}
