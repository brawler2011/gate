//go:build integration

package integration

import (
	"encoding/json"
	"uuid"
)

func (s *IntegrationTestSuite) TestUUIDRoundTrip() {
	zero, id := uuid.Nil(), uuid.New()
	for _, want := range []*uuid.UUID{nil, &zero, &id} {
		var got *uuid.UUID
		var raw []byte
		err := s.dbPool.QueryRow(s.ctx, "SELECT $1::uuid, jsonb_build_object('id', $1::uuid)", want).Scan(&got, &raw)
		s.Require().NoError(err)
		s.Require().Equal(want, got)
		var payload struct {
			ID *uuid.UUID `json:"id"`
		}
		s.Require().NoError(json.Unmarshal(raw, &payload))
		s.Require().Equal(want, payload.ID)
		encoded, err := json.Marshal(payload)
		s.Require().NoError(err)
		s.Require().JSONEq(string(raw), string(encoded))
	}
}
