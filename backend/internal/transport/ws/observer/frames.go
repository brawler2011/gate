package observer

import (
	"context"

	"github.com/brawler2011/gate/backend/internal/access"
	m "github.com/brawler2011/gate/backend/internal/access/model"
	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	"github.com/brawler2011/gate/backend/internal/submissions"
	submissionsmodel "github.com/brawler2011/gate/backend/internal/submissions/model"
	"github.com/brawler2011/gate/backend/pkg"
)

// A queue entry contains only the frames authorized for its recipient.
type frames struct{ payload, public, live []byte }

func (h *Hub) projectFrames(ctx context.Context, e *WrappedEvent, event submissionEvent) error {
	meta := e.submissionMeta
	if meta.ContestId == nil {
		// Submissions outside a contest are only available on the global admin stream.
		payload, err := adminSubmission(e.EventType, event)
		if err != nil {
			return err
		}
		e.projections = map[access.ContestAudience]*frames{access.AudienceManagers: {payload: payload}}
		return nil
	}
	if h.contests == nil {
		return pkg.ErrInternal
	}
	var c contestsmodel.Contest
	if e.projectionContest != nil {
		c = *e.projectionContest
	} else {
		var err error
		c, err = h.contests.GetContest(ctx, *meta.ContestId)
		if err != nil {
			return err
		}
	}
	now := m.ReadTime(ctx)
	e.projections = make(map[access.ContestAudience]*frames, 4)
	for _, audience := range []access.ContestAudience{access.AudiencePublic, access.AudienceParticipants, access.AudienceManagers, access.AudienceOwn} {
		if audience == access.AudienceOwn && meta.UserId == nil {
			continue
		}
		permissions := audience.EventPermissions(access.ContestFacts{Contest: c, Now: now}, meta.Kind == submissionsmodel.KindVirtual)
		projection := &frames{}
		if !e.boardOnly && permissions.Submissions {
			view := submissions.VisibilityFromGrant(permissions.Grant)
			if audience != access.AudienceOwn && !permissions.Unfrozen && c.IsFrozenAt(now) {
				view.Hide()
			}
			payload, err := projectSubmission(e.EventType, event, view)
			if err != nil {
				return err
			}
			projection.payload = payload
		}
		if permissions.Scoreboard {
			projection.public = e.scoreboardPublic
			if permissions.Unfrozen {
				projection.live = e.scoreboardUnfrozen
			}
		}
		e.projections[audience] = projection
	}
	return nil
}
