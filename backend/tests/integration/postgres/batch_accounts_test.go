//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"

	m "github.com/brawler2011/gate/backend/internal/access/model"
	cm "github.com/brawler2011/gate/backend/internal/contests/model"
	"github.com/brawler2011/gate/backend/internal/identity"
	im "github.com/brawler2011/gate/backend/internal/identity/model"
	"github.com/brawler2011/gate/backend/internal/organizations"
	om "github.com/brawler2011/gate/backend/internal/organizations/model"
	paging "github.com/brawler2011/gate/backend/internal/page"
	"github.com/brawler2011/gate/backend/internal/postgres"
	"github.com/brawler2011/gate/backend/internal/scoreboard"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/brawler2011/gate/backend/pkg/email"
	"github.com/stretchr/testify/require"
)

type unavailableMail struct {
	email.EmailService
	token string
}

func (s *unavailableMail) SendEmailChangeVerification(_ context.Context, _, _, token string) error {
	s.token = token
	return errors.New("SMTP offline")
}

func TestBatchAccounts(t *testing.T) {
	pool := getTestPool(t)
	ctx := context.Background()
	org := helperCreateOrg(t, ctx, pool, "school", "School")
	owner := m.WithUser(ctx, m.User{Id: helperOrgOwner(t, ctx, pool, org), Role: m.UserRoleUser})
	teacher := m.User{Id: uuid.New(), Role: m.UserRoleUser}
	_, err := pool.Exec(ctx, `WITH teacher AS (INSERT INTO users (id, username, password_hash) VALUES ($1,'teacher','unused') RETURNING id)
 INSERT INTO organization_members(organization_id,user_id,role) SELECT $2,id,'maintainer' FROM teacher`, teacher.Id, org)
	require.NoError(t, err)
	classroom := m.WithUser(ctx, teacher)
	users := postgres.NewUsersRepo(pool)
	access := postgres.NewAccess(pool)
	orgs := organizations.NewOrganizationsUseCase(postgres.NewOrganizationsRepo(pool), users, access, postgres.NewOrganizationTransactions(pool), nil)
	tx := postgres.NewIdentityTransactions(pool)
	mail := &unavailableMail{}
	auth := identity.NewAuthUseCase(users, postgres.NewAuthRepo(pool), tx, mail, nil)
	accounts := identity.NewUsersUseCase(users, tx, mail)
	name := "Class 7"
	days := int32(2)
	input := om.BatchCreateOrganizationUsersInput{OrgLogin: "school", Kind: m.UserKindPersonal, Prefix: "student", Count: 2, TTLDays: &days}
	_, err = orgs.BatchCreateUsers(classroom, input)
	require.ErrorIs(t, err, pkg.ErrInvalid)
	input.TeamName = &name
	input.Count = 0
	for _, names := range [][]string{nil, {}, {" "}, {strings.Repeat("ё", 121)}, make([]string, 501)} {
		input.DisplayNames = names
		_, err = orgs.BatchCreateUsers(classroom, input)
		require.ErrorIs(t, err, pkg.ErrInvalid)
	}
	input.DisplayNames = []string{" Иван Петров  ", "Анна Орлова"}
	input.Count = 2
	_, err = orgs.BatchCreateUsers(classroom, input)
	require.ErrorIs(t, err, pkg.ErrInvalid)
	input.Count = 0
	students, err := orgs.BatchCreateUsers(classroom, input)
	require.NoError(t, err)
	require.Equal(t, "class-7", students.Team.Slug)
	require.Len(t, students.Users, 2)
	require.Equal(t, "Иван Петров", *students.Users[0].DisplayName)
	require.Equal(t, "Анна Орлова", *students.Users[1].DisplayName)
	input.DisplayNames = nil
	input.Count = 1
	input.TeamID = &students.Team.ID
	_, err = orgs.BatchCreateUsers(classroom, input)
	require.ErrorIs(t, err, pkg.ErrInvalid)
	input.TeamName = nil
	input.Kind = m.UserKindManaged
	input.TTLDays = nil
	contest, err := orgs.BatchCreateUsers(classroom, input)
	require.NoError(t, err)
	managed := contest.Users[0]
	var members int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM team_members tm JOIN organization_members om USING(user_id)
 WHERE tm.team_id=$1 AND om.organization_id=$2 AND tm.role='member' AND om.role='member'`, students.Team.ID, org).Scan(&members))
	require.Equal(t, 3, members)
	t.Run("organization names", func(t *testing.T) {
		student := students.Users[0]
		repo := postgres.NewOrganizationsRepo(pool)
		member, err := repo.GetMember(ctx, org, student.ID)
		require.NoError(t, err)
		require.Equal(t, "Иван Петров", *member.DisplayName)
		regular := m.WithUser(ctx, m.User{Id: student.ID, Role: m.UserRoleUser})
		for _, target := range []uuid.UUID{student.ID, managed.ID} {
			require.ErrorIs(t, orgs.UpdateMemberDisplayName(regular, "school", target, "New"), pkg.ErrForbidden)
		}
		require.ErrorIs(t, orgs.UpdateMemberDisplayName(owner, "school", uuid.New(), "New"), pkg.ErrNotFound)
		require.ErrorIs(t, orgs.UpdateMemberDisplayName(owner, "school", student.ID, strings.Repeat("я", 121)), pkg.ErrInvalid)
		require.NoError(t, orgs.UpdateMemberDisplayName(owner, "school", student.ID, "  "))
		member, err = repo.GetMember(ctx, org, student.ID)
		require.NoError(t, err)
		require.Nil(t, member.DisplayName)
		admin := students.Users[1].ID
		require.NoError(t, repo.UpdateMemberRole(ctx, org, admin, m.OrganizationAdmin))
		require.NoError(t, orgs.UpdateMemberDisplayName(m.WithUser(ctx, m.User{Id: admin, Role: m.UserRoleUser}), "school", student.ID, strings.Repeat("я", 120)))
		require.NoError(t, orgs.UpdateMemberDisplayName(classroom, "school", student.ID, "  Иван Иванов "))
		another := helperCreateOrg(t, ctx, pool, "second", "Second")
		require.NoError(t, repo.AddMemberWithDisplayName(ctx, another, student.ID, m.OrganizationMember, new("Other name")))
		page := paging.Request{Page: 1, PageSize: 20}
		list, err := orgs.ListMembersByLogin(owner, "school", page)
		require.NoError(t, err)
		team, _, err := postgres.NewTeamsRepo(pool).ListTeamMembers(ctx, students.Team.ID, page)
		require.NoError(t, err)
		names := map[uuid.UUID]*string{}
		for _, v := range list.Items {
			names[v.UserID] = v.DisplayName
		}
		require.Equal(t, "Иван Иванов", *names[student.ID])
		require.Nil(t, names[managed.ID])
		require.Len(t, team, 4)
		for _, v := range team {
			require.Equal(t, names[v.UserID], v.DisplayName)
		}
		id := uuid.New()
		_, err = pool.Exec(ctx, `WITH contest AS (
 INSERT INTO contests(id,organization_id,title,login) VALUES($1,$2,'Round','round') RETURNING id
) INSERT INTO contest_members(contest_id,user_id,role) SELECT id,$3,'owner' FROM contest`, id, org, helperOrgOwner(t, ctx, pool, org))
		require.NoError(t, err)
		_, err = pool.Exec(ctx, `INSERT INTO contest_members(contest_id,user_id,role) VALUES($1,$2,'participant')`, id, student.ID)
		require.NoError(t, err)
		contests := postgres.NewContestsRepo(pool)
		members, err := contests.ListContestMembers(ctx, cm.ParticipantsFilter{ContestId: id, Page: 1, PageSize: 20})
		require.NoError(t, err)
		require.Len(t, members.Members, 2)
		for _, v := range members.Members {
			require.Equal(t, names[v.UserID], v.DisplayName)
		}
		clarification, err := postgres.NewClarificationsRepo(pool).CreateClarification(ctx, student.ID, &cm.CreateContestClarificationInput{ContestID: id, Question: "When does the round end?"})
		require.NoError(t, err)
		require.Equal(t, names[student.ID], clarification.DisplayName)
		now := time.Now()
		end := now.Add(time.Hour)
		require.NoError(t, contests.CreateVirtualRun(ctx, id, cm.VirtualRun{UserID: admin, StartedAt: now, EndsAt: end}))
		board, err := scoreboard.NewService(contests).Build(ctx, scoreboard.Request{Contest: cm.Contest{ID: id, StartTime: &now, EndTime: &end}, Now: now, Virtual: true})
		require.NoError(t, err)
		require.Len(t, board.Items, 2)
		for _, item := range board.Items {
			require.Equal(t, names[item.UserID], item.DisplayName)
		}
	})
	t.Run("another team", func(t *testing.T) {
		teams := organizations.NewTeamsUseCase(postgres.NewTeamsRepo(pool), access, postgres.NewTeamTransactions(pool))
		other, err := teams.CreateTeam(owner, &om.CreateTeamInput{OrganizationID: org, Name: "Private"})
		require.NoError(t, err)
		request := input
		request.TeamID = &other.ID
		_, err = orgs.BatchCreateUsers(classroom, request)
		require.ErrorIs(t, err, pkg.ErrForbidden)
	})
	t.Run("cannot register over issued credentials", func(t *testing.T) {
		for _, u := range []om.BatchCreatedUserItem{students.Users[0], managed} {
			_, err := auth.Register(ctx, u.Username, "attacker@example.com", "another-password")
			require.ErrorIs(t, err, pkg.ErrUsernameTaken)
		}
	})
	for i, student := range students.Users {
		t.Run(student.Username, func(t *testing.T) {
			_, id, err := auth.Login(ctx, student.Username, student.Password)
			require.ErrorIs(t, err, pkg.ErrPasswordChangeRequired)
			require.Equal(t, uuid.Nil(), id)
			address := ""
			if i == 1 {
				address = "student@example.com"
			}
			_, _, err = auth.CompleteAccountSetup(ctx, student.Username, "wrong", "changed-password", address)
			require.ErrorIs(t, err, pkg.ErrUnauthenticated)
			u, sid, err := auth.CompleteAccountSetup(ctx, student.Username, student.Password, "changed-password", address)
			require.NoError(t, err)
			require.Nil(t, u.Email)
			require.False(t, u.MustChangePassword)
			require.NotNil(t, u.ExpiresAt)
			_, err = auth.Authenticate(ctx, sid)
			require.NoError(t, err)
			_, _, err = auth.Login(ctx, student.Username, "changed-password")
			require.NoError(t, err)
			_, _, err = auth.Login(ctx, student.Username, student.Password)
			require.ErrorIs(t, err, pkg.ErrUnauthenticated)
			if address != "" {
				require.NotEmpty(t, mail.token)
				require.NoError(t, auth.ConfirmEmailChange(ctx, mail.token))
				current, err := users.GetUserById(ctx, u.Id)
				require.NoError(t, err)
				require.Equal(t, address, *current.Email)
				require.True(t, current.IsEmailVerified)
			} else {
				require.Empty(t, mail.token)
			}
		})
	}
	u, sid, err := auth.Login(ctx, managed.Username, managed.Password)
	require.NoError(t, err)
	require.True(t, u.IsManaged())
	require.Nil(t, u.ExpiresAt)
	actor := m.WithUser(ctx, u)
	_, err = auth.ChangePassword(actor, u.Id, managed.Password, "new-password")
	require.ErrorIs(t, err, pkg.ErrForbidden)
	require.ErrorIs(t, auth.RequestEmailChange(actor, u.Id, managed.Password, "new@example.com"), pkg.ErrForbidden)
	newEmail := "managed@example.com"
	require.ErrorIs(t, accounts.UpdateUser(actor, im.UpdateUserInput{Id: u.Id, Email: &newEmail}), pkg.ErrForbidden)
	claim := im.ClaimTemporaryUserInput{Username: managed.Username, Password: managed.Password}
	_, err = accounts.ClaimTemporaryUser(actor, u, claim)
	require.ErrorIs(t, err, pkg.ErrForbidden)
	_, err = accounts.ClaimTemporaryUser(classroom, teacher, im.ClaimTemporaryUserInput{Username: students.Users[0].Username, Password: "changed-password"})
	require.ErrorIs(t, err, pkg.ErrTemporaryAccountUnavailable)
	_, err = pool.Exec(ctx, `UPDATE users SET expires_at=now()-interval '1 hour' WHERE id=$1`, u.Id)
	require.NoError(t, err)
	_, _, err = auth.Login(ctx, managed.Username, managed.Password)
	require.ErrorIs(t, err, pkg.ErrAccountExpired)
	_, err = accounts.ClaimTemporaryUser(classroom, teacher, claim)
	require.NoError(t, err)
	claimed, err := users.GetUserById(ctx, u.Id)
	require.NoError(t, err)
	require.True(t, claimed.IsExpired())
	require.Equal(t, &teacher.Id, claimed.ClaimedByUserID)
	_, err = pool.Exec(ctx, `UPDATE users SET expires_at=NULL WHERE id=$1`, u.Id)
	require.NoError(t, err)
	require.ErrorIs(t, orgs.ResetManagedPassword(classroom, "school", u.Id, "new-password"), pkg.ErrForbidden)
	require.ErrorIs(t, orgs.ResetManagedPassword(owner, "school", students.Users[0].ID, "new-password"), pkg.ErrForbidden)
	other := helperCreateOrg(t, ctx, pool, "other", "Other")
	otherOwner := m.WithUser(ctx, m.User{Id: helperOrgOwner(t, ctx, pool, other), Role: m.UserRoleUser})
	_, err = pool.Exec(ctx, `INSERT INTO organization_members(organization_id,user_id,role) VALUES($1,$2,'member')`, other, u.Id)
	require.NoError(t, err)
	require.ErrorIs(t, orgs.ResetManagedPassword(otherOwner, "other", u.Id, "new-password"), pkg.ErrForbidden)
	require.NoError(t, orgs.ResetManagedPassword(owner, "school", u.Id, "new-password"))
	_, err = auth.Authenticate(ctx, sid)
	require.ErrorIs(t, err, pkg.ErrUnauthenticated)
	_, _, err = auth.Login(ctx, managed.Username, "new-password")
	require.NoError(t, err)
}
