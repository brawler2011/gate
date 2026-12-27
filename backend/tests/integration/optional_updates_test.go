//go:build integration

package integration

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"uuid"

	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
)

// Raw JSON exercises the generated decoder as well as the use case and SQL.
func (s *IntegrationTestSuite) TestUserUpdatePresence() {
	for _, tc := range []struct {
		name, body, email string
		status            int
	}{
		{"omitted", `{}`, "", http.StatusOK},
		{"value", `{"email":"updated@example.com"}`, "updated@example.com", http.StatusOK},
		{"null_email", `{"email":null}`, "", http.StatusBadRequest},
		{"null_username", `{"username":null}`, "", http.StatusBadRequest},
		{"null_role", `{"role":null}`, "", http.StatusBadRequest},
		{"empty_email", `{"email":""}`, "", http.StatusBadRequest},
		{"empty_username", `{"username":""}`, "", http.StatusBadRequest},
		{"invalid_mixed", `{"username":"renamed_user","email":""}`, "", http.StatusBadRequest},
	} {
		s.Run(tc.name, func() {
			user := s.createUser("optional_"+uuid.New().String()[:8], accessmodel.UserRoleUser)
			before, err := s.usersRepo.GetUserById(s.ctx, user.Id)
			s.Require().NoError(err)
			req := httptest.NewRequest(http.MethodPatch, "/users/"+user.Username, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Test-User-ID", user.Id.String())
			rec := httptest.NewRecorder()
			s.handler.ServeHTTP(rec, req)
			s.Require().Equal(tc.status, rec.Code, rec.Body.String())
			got, err := s.usersRepo.GetUserById(s.ctx, user.Id)
			s.Require().NoError(err)
			expectedEmail := before.Email
			if tc.email != "" {
				expectedEmail = &tc.email
			}
			s.Equal(expectedEmail, got.Email)
			s.Equal(before.Username, got.Username)
			s.Equal(before.Role, got.Role)
			s.Equal(before.AvatarUrl, got.AvatarUrl)
			s.Equal(before.ExpiresAt, got.ExpiresAt)
			s.Equal(before.IsEmailVerified, got.IsEmailVerified)
			if tc.status != http.StatusOK {
				s.Equal(before, got, "rejected updates must not write")
			}
		})
	}
}
