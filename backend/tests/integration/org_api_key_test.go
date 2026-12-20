//go:build integration

package integration

import (
	"net/http/httptest"
	"strings"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/access"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	"github.com/brawler2011/gate/backend/internal/identity"
	im "github.com/brawler2011/gate/backend/internal/identity/model"
	pgstore "github.com/brawler2011/gate/backend/internal/postgres"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/brawler2011/gate/backend/tests/dbfixtures"
)

func (s *IntegrationTestSuite) TestOrganizationAPIKey() {
	invitee := s.createUser("key_invitee", accessmodel.UserRoleUser)
	owner := s.createUser("key_owner", accessmodel.UserRoleUser)
	org := s.createOrganization("keyorg", "Key Org", owner.Id)
	other := s.createOrganization("outside", "Outside", owner.Id)
	ctx := accessmodel.WithUser(s.ctx, owner)
	repo := pgstore.NewAPIKeysRepo(s.dbPool)
	keys := identity.NewAPIKeysUseCase(repo, pgstore.NewAPIKeyTransactions(s.dbPool), pgstore.NewAccess(s.dbPool), repo)
	input := im.CreateAPIKeyInput{Name: "automation", TTLDays: 30, Scopes: []im.APIKeyScope{im.APIKeyScopeProblemsRead, im.APIKeyScopeProblemsWrite, im.APIKeyScopeContestsRead, im.APIKeyScopeContestsWrite, im.APIKeyScopeOrganizationsRead}}
	counts := func() [2]int {
		var n [2]int
		s.Require().NoError(s.dbPool.QueryRow(ctx, "SELECT (SELECT count(*) FROM users),(SELECT count(*) FROM organization_members)").Scan(&n[0], &n[1]))
		return n
	}
	before := counts()
	key, token, err := keys.CreateOrganizationAPIKey(ctx, org.Login, input)
	s.Require().NoError(err)
	s.Require().Nil(key.UserID)
	s.Require().Equal(before, counts())
	_, actor, err := keys.AuthenticateAPIKey(ctx, token)
	s.Require().NoError(err)
	s.Require().Equal(uuid.Nil(), actor.Id)
	s.Require().Empty(actor.Role)
	s.Require().Equal(org.ID, actor.OrganizationKey.OrganizationID)
	problem, outside, contest := uuid.New(), uuid.New(), uuid.New()
	s.Require().NoError(dbfixtures.InsertProblem(ctx, s.dbPool, dbfixtures.ProblemSpec{ID: problem, OrganizationID: org.ID, Owner: owner.Id, Title: "Private"}))
	s.Require().NoError(dbfixtures.InsertProblem(ctx, s.dbPool, dbfixtures.ProblemSpec{ID: outside, OrganizationID: other.ID, Owner: owner.Id, Title: "Outside", Visibility: "public"}))
	s.Require().NoError(dbfixtures.InsertContest(ctx, s.dbPool, dbfixtures.ContestSpec{ID: contest, OrganizationID: org.ID, Owner: owner.Id, Login: "private"}))
	s.Require().NoError(dbfixtures.InsertContest(ctx, s.dbPool, dbfixtures.ContestSpec{ID: uuid.New(), OrganizationID: other.ID, Owner: owner.Id, Login: "outside", Visibility: "public"}))
	request := func(method, path, body string, want int) string {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		s.handler.ServeHTTP(w, req)
		s.Equal(want, w.Code, "%s %s %s", method, path, w.Body.String())
		return w.Body.String()
	}
	for path, id := range map[string]uuid.UUID{"/organizations": org.ID, "/problems": problem, "/contests": contest} {
		body := request("GET", path, "", 200)
		s.Contains(body, id.String())
		s.NotContains(body, other.ID.String())
	}
	request("GET", "/organizations/outside", "", 404)
	request("GET", "/organizations/outside/contests/outside", "", 404)
	request("GET", "/problems/"+outside.String(), "", 404)
	request("GET", "/problems/"+problem.String(), "", 200)
	request("GET", "/organizations/keyorg/contests/private", "", 200)
	for _, path := range []string{"/problems", "/contests", "/problems/" + problem.String() + "/fork", "/problem-imports"} {
		request("POST", path, "{}", 403)
	}
	request("POST", "/contests/"+contest.String()+"/announcements", `{"title":"Update","body":"Details"}`, 200)
	request("PATCH", "/problems/"+problem.String(), `{"visibility":"private"}`, 200)
	request("PATCH", "/problems/"+outside.String(), `{"visibility":"private"}`, 404)
	request("PATCH", "/contests/"+contest.String(), `{"title":"Updated"}`, 200)
	request("POST", "/contests/"+contest.String()+"/invitations", `{"user_id":"`+invitee.Id.String()+`"}`, 200)
	var attributed bool
	s.Require().NoError(s.dbPool.QueryRow(ctx, "SELECT inviter_id IS NULL AND inviter_key_id=$1 FROM invitations WHERE contest_id=$2", key.ID, contest).Scan(&attributed))
	s.True(attributed)
	s.Require().NoError(s.dbPool.QueryRow(ctx, "SELECT author_id IS NULL AND author_key_id=$1 FROM contest_announcements WHERE contest_id=$2", key.ID, contest).Scan(&attributed))
	s.True(attributed)
	s.Require().NoError(keys.RevokeOrganizationAPIKey(ctx, org.Login, key.ID))
	_, _, err = keys.ValidateAPIKey(ctx, key.ID)
	s.ErrorIs(err, pkg.ErrUnauthenticated)
	s.Equal(before, counts())
	// A command authenticated before revocation must still check the key in its transaction.
	stale := accessmodel.WithUser(s.ctx, actor)
	err = pgstore.NewAPIKeyTransactions(s.dbPool).Within(stale, func(tx identity.APIKeyTxStore) error {
		_, err := access.Actor(stale, tx.Access())
		return err
	})
	s.ErrorIs(err, pkg.ErrUnauthenticated)
	_, token, err = keys.CreatePersonalAPIKey(ctx, input)
	s.Require().NoError(err)
	_, human, err := keys.AuthenticateAPIKey(ctx, token)
	s.Require().NoError(err)
	s.Equal(owner.Id, human.Id)
	request("GET", "/problems/"+outside.String(), "", 200)
}
