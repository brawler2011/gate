package observer

import (
	"context"

	"github.com/brawler2011/gate/backend/internal/access"
	m "github.com/brawler2011/gate/backend/internal/access/model"
	"github.com/brawler2011/gate/backend/internal/submissions"
	submissionsmodel "github.com/brawler2011/gate/backend/internal/submissions/model"
	"github.com/brawler2011/gate/backend/pkg"
)

// A queue entry contains only the frames authorized for its recipient.
type frames struct{ payload, scoreboard []byte }

func (h *Hub) projectFrames(ctx context.Context, e *WrappedEvent, event submissionEvent) error {
	meta := e.submissionMeta
	if meta.ContestId == nil {
		// Submissions outside a contest are only available on the global admin stream.
		payload, err := adminSubmission(e.EventType, event)
		if err != nil {
			return err
		}
		e.projections[access.AudienceManagers] = &frames{payload: payload}
		return nil
	}
	if h.contests == nil {
		return pkg.ErrInternal
	}
	c, err := h.contests.GetContest(ctx, *meta.ContestId)
	if err != nil {
		return err
	}
	now := m.ReadTime(ctx)
	var scoreboardFrame []byte
	affectsScoreboard := meta.Kind == submissionsmodel.KindContest &&
		(e.EventType == submissionsmodel.SubmissionEventCompleted ||
			(e.EventType == submissionsmodel.SubmissionEventCreated && c.IsFrozenAt(now) && !c.Settings.FreezeHidesAttempts))
	if affectsScoreboard {
		scoreboardFrame, err = scoreboardInvalidatedFrame(*meta.ContestId)
		if err != nil {
			return err
		}
	}
	for audience := range e.projections {
		permissions := audience.EventPermissions(access.ContestFacts{Contest: c, Now: now}, meta.Kind == submissionsmodel.KindVirtual)
		projection := &frames{}
		if permissions.Submissions {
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
		if permissions.Scoreboard && len(scoreboardFrame) > 0 {
			projection.scoreboard = scoreboardFrame
		}
		e.projections[audience] = projection
	}
	return nil
}
