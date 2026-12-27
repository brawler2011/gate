//go:build integration
// +build integration

package integration

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"uuid"

	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
)

func (s *IntegrationTestSuite) TestContestPatchSettingsPresence() {
	owner := s.createUser("settings_owner_"+uuid.New().String()[:8], accessmodel.UserRoleUser)
	org := s.createOrganization("settings-"+uuid.New().String()[:8], "Settings", owner.Id)
	for _, tc := range []struct {
		name, body   string
		status       int
		freeze       *int32
		drafts       bool
		description  string
		freezeStatus contestsmodel.FreezeStatus
		monitor      contestsmodel.ContestScope
	}{
		{"omitted", `{}`, http.StatusOK, new(int32(30)), true, "Original", contestsmodel.FreezeStatusFrozen, contestsmodel.ScopeParticipant},
		{"null", `{"freeze_duration_minutes":null}`, http.StatusOK, nil, true, "Original", contestsmodel.FreezeStatusFrozen, contestsmodel.ScopeParticipant},
		{"zero", `{"freeze_duration_minutes":0}`, http.StatusBadRequest, new(int32(30)), true, "Original", contestsmodel.FreezeStatusFrozen, contestsmodel.ScopeParticipant},
		{"false", `{"enable_drafts":false}`, http.StatusOK, new(int32(30)), false, "Original", contestsmodel.FreezeStatusFrozen, contestsmodel.ScopeParticipant},
		{"empty", `{"description":""}`, http.StatusOK, new(int32(30)), true, "", contestsmodel.FreezeStatusFrozen, contestsmodel.ScopeParticipant},
		{"public_scope", `{"scoreboard_during":"public"}`, http.StatusOK, new(int32(30)), true, "Original", contestsmodel.FreezeStatusFrozen, contestsmodel.ScopePublic},
		{"unknown_scope", `{"scoreboard_during":"owner"}`, http.StatusBadRequest, new(int32(30)), true, "Original", contestsmodel.FreezeStatusFrozen, contestsmodel.ScopeParticipant},
		{"explicit_auto", `{"freeze_status":"auto"}`, http.StatusOK, new(int32(30)), true, "Original", contestsmodel.FreezeStatusAuto, contestsmodel.ScopeParticipant},
	} {
		s.Run(tc.name, func() {
			id := uuid.New()
			login := "settings-" + tc.name
			s.Require().NoError(s.createContest(contestsmodel.CreateContestParams{
				ID: id, OrganizationID: org.ID, Title: "Settings", Login: login,
				Description: "Original", Visibility: contestsmodel.ContestVisibilityPublic,
			}, owner.Id))
			frozen := contestsmodel.FreezeStatusFrozen
			s.Require().NoError(s.contestsRepo.UpdateContest(s.ctx, contestsmodel.ContestUpdateInput{ID: id, Settings: contestsmodel.ContestSettingsPatch{
				FreezeStatus: &frozen, FreezeDurationMinutes: new(int32(30)), FreezeDurationSet: true,
			}}))
			req := httptest.NewRequest(http.MethodPatch, "/contests/"+id.String(), strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Test-User-ID", owner.Id.String())
			recorder := httptest.NewRecorder()
			s.handler.ServeHTTP(recorder, req)
			s.Equal(tc.status, recorder.Code, recorder.Body.String())
			got, err := s.contestsRepo.GetContest(s.ctx, id)
			s.Require().NoError(err)
			s.Equal(tc.freeze, got.Settings.FreezeDurationMinutes)
			s.Equal(tc.drafts, got.Settings.EnableDrafts)
			s.True(got.Settings.EnableUpsolving)
			s.Equal(tc.description, got.Description)
			s.Equal(tc.freezeStatus, got.Settings.FreezeStatus)
			s.Equal(tc.freezeStatus == contestsmodel.FreezeStatusFrozen, got.Settings.FreezeStartedAt != nil, "manual freeze records its start")
			s.Equal(tc.monitor, got.Settings.Scoreboard.During)
		})
	}
}

func (s *IntegrationTestSuite) TestContestPatchRejectsNullFreezeStatus() {
	owner := s.createUser("freeze_owner_"+uuid.New().String()[:8], accessmodel.UserRoleUser)
	org := s.createOrganization("freeze-"+uuid.New().String()[:8], "Freeze status", owner.Id)
	id := uuid.New()
	login := "null-freeze-status"
	s.Require().NoError(s.createContest(contestsmodel.CreateContestParams{
		ID: id, OrganizationID: org.ID, Title: "Freeze status", Login: login,
		Visibility: contestsmodel.ContestVisibilityPublic,
	}, owner.Id))
	frozen := contestsmodel.FreezeStatusFrozen
	s.Require().NoError(s.contestsRepo.UpdateContest(s.ctx, contestsmodel.ContestUpdateInput{ID: id, Settings: contestsmodel.ContestSettingsPatch{FreezeStatus: &frozen}}))

	req := httptest.NewRequest(http.MethodPatch, "/contests/"+id.String(), strings.NewReader(`{"freeze_status":null}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Test-User-ID", owner.Id.String())
	recorder := httptest.NewRecorder()
	s.handler.ServeHTTP(recorder, req)
	s.Require().Equal(http.StatusBadRequest, recorder.Code, recorder.Body.String())

	got, err := s.contestsRepo.GetContest(s.ctx, id)
	s.Require().NoError(err)
	s.Equal(contestsmodel.FreezeStatusFrozen, got.Settings.FreezeStatus)
}
