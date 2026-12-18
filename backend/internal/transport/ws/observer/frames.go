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
	frozen := c.IsFrozenAt(now)
	freezeTime := c.GetFreezeTime()
	postFreeze := frozen && ((freezeTime != nil && !meta.CreatedAt.Before(*freezeTime)) ||
		(freezeTime == nil && c.Settings.FreezeStatus == contestsmodel.FreezeStatusFrozen))

	disqualified := false
	if completed, ok := event.(*submissionsmodel.SubmissionCompletedEvent); ok {
		disqualified = completed.State == submissionsmodel.Disqualified
	}

	publicSignal := meta.Kind == submissionsmodel.KindContest &&
		((e.EventType == submissionsmodel.SubmissionEventCompleted && (!postFreeze || (disqualified && !c.Settings.FreezeHidesAttempts))) ||
			(e.EventType == submissionsmodel.SubmissionEventCreated && postFreeze && !c.Settings.FreezeHidesAttempts))
	liveSignal := meta.Kind == submissionsmodel.KindContest &&
		e.EventType == submissionsmodel.SubmissionEventCompleted

	var scoreboardFrame []byte
	if publicSignal || liveSignal {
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
			if audience != access.AudienceOwn && !permissions.Unfrozen && frozen {
				view.Hide()
			}
			payload, err := projectSubmission(e.EventType, event, view)
			if err != nil {
				return err
			}
			projection.payload = payload
		}
		if permissions.Scoreboard && len(scoreboardFrame) > 0 {
			if publicSignal || (permissions.Unfrozen && liveSignal) {
				projection.scoreboard = scoreboardFrame
			}
		}
		e.projections[audience] = projection
	}
	return nil
}
