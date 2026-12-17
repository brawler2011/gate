package observer

import (
	"context"
	"reflect"
	"time"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/access"
	m "github.com/brawler2011/gate/backend/internal/access/model"
	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	"github.com/brawler2011/gate/backend/internal/submissions"
	submissionsmodel "github.com/brawler2011/gate/backend/internal/submissions/model"
	"github.com/brawler2011/gate/backend/pkg"
)

type topicProjection struct{ submissions, scoreboard [][]byte }

func contestTopic(id uuid.UUID, audience access.ContestAudience) string {
	return "contest/" + id.String() + "/" + string(audience)
}
func ownTopic(id, user uuid.UUID) string {
	return contestTopic(id, access.AudienceOwn) + "/" + user.String()
}

// Project payloads before history or enqueue; delivery must not redact them again.
func (h *Hub) projectTopics(ctx context.Context, e *WrappedEvent, event submissionEvent) error {
	meta := e.submissionMeta
	if meta.ContestId == nil {
		// Submissions outside a contest are only available on the global admin stream.
		payload, err := adminSubmission(e.EventType, event)
		if err != nil {
			return err
		}
		e.DTOPayload = payload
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
	e.configuration = topicConfigurationAt(c, now)
	e.topics = map[string]topicProjection{}
	for _, audience := range []access.ContestAudience{access.AudiencePublic, access.AudienceParticipants, access.AudienceManagers, access.AudienceOwn} {
		if audience == access.AudienceOwn && meta.UserId == nil {
			continue
		}
		permissions := audience.EventPermissions(access.ContestFacts{Contest: c, Now: now}, meta.Kind == submissionsmodel.KindVirtual)
		projection := topicProjection{}
		if permissions.Submissions {
			view := submissions.VisibilityFromGrant(permissions.Grant)
			if audience != access.AudienceOwn && !permissions.Unfrozen && c.IsFrozenAt(now) {
				view.Hide()
			}
			payload, err := projectSubmission(e.EventType, event, view)
			if err != nil {
				return err
			}
			if len(payload) > 0 {
				projection.submissions = append(projection.submissions, payload)
			}
		}
		if permissions.Scoreboard {
			if len(e.scoreboardPublic) > 0 {
				projection.scoreboard = append(projection.scoreboard, e.scoreboardPublic)
			}
			if permissions.Unfrozen && len(e.scoreboardUnfrozen) > 0 {
				projection.scoreboard = append(projection.scoreboard, e.scoreboardUnfrozen)
			}
		}
		topic := contestTopic(c.ID, audience)
		if audience == access.AudienceOwn {
			topic = ownTopic(c.ID, *meta.UserId)
		}
		e.topics[topic] = projection
	}
	return nil
}

type topicConfig struct {
	board      scoreboardConfig
	visibility contestsmodel.ContestVisibility
	settings   contestsmodel.ContestSettings
}

func (c topicConfig) equal(other topicConfig) bool {
	return c.board == other.board && c.visibility == other.visibility && reflect.DeepEqual(c.settings, other.settings)
}

func topicConfiguration(c contestsmodel.Contest) topicConfig {
	return topicConfigurationAt(c, time.Now().UTC())
}
func topicConfigurationAt(c contestsmodel.Contest, now time.Time) topicConfig {
	return topicConfig{board: scoreboardConfigurationAt(c, now), visibility: c.Visibility, settings: c.Settings}
}

func scopeEvent(e *WrappedEvent, topics []string) *WrappedEvent {
	if len(topics) == 0 {
		return e
	}
	clone := *e
	clone.DTOPayload = nil
	clone.topics = map[string]topicProjection{}
	for _, topic := range topics {
		if p, ok := e.topics[topic]; ok {
			clone.topics[topic] = p
		}
	}
	return &clone
}
func projectContestTopics(e *WrappedEvent) {
	var contest, owner uuid.UUID
	switch event := e.RawEvent.(type) {
	case *contestsmodel.ContestAnnouncementCreatedEvent:
		contest = event.ContestID
	case *contestsmodel.ContestAnnouncementDeletedEvent:
		contest = event.ContestID
	case *contestsmodel.ContestClarificationCreatedEvent:
		contest = event.ContestID
		owner = event.UserID
	case *contestsmodel.ContestClarificationAnsweredEvent:
		contest = event.ContestID
		owner = event.UserID
	}
	p := topicProjection{submissions: [][]byte{e.DTOPayload}}
	e.topics = map[string]topicProjection{contestTopic(contest, "managers"): p}
	if owner != uuid.Nil() {
		e.topics[ownTopic(contest, owner)] = p
	} else {
		e.topics[contestTopic(contest, "public")] = p
		e.topics[contestTopic(contest, "participants")] = p
	}
}
