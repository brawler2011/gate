package observer

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"
	"uuid"

	observerv1 "github.com/brawler2011/gate/backend/contracts/observer/v1"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	submissionsmodel "github.com/brawler2011/gate/backend/internal/submissions/model"
)

type scoreboardConfig struct {
	started, finished, frozen bool
	updated, next             time.Time
	status                    contestsmodel.FreezeStatus
}

func scoreboardConfigurationAt(c contestsmodel.Contest, now time.Time) scoreboardConfig {
	config := scoreboardConfig{
		started:  c.StartTime == nil || !now.Before(*c.StartTime),
		finished: c.EndTime != nil && !now.Before(*c.EndTime),
		frozen:   c.IsFrozenAt(now), updated: c.UpdatedAt.UTC(), status: c.Settings.FreezeStatus,
	}
	for _, at := range []*time.Time{c.StartTime, c.GetFreezeTime(), c.EndTime, c.Settings.UnfreezeTime} {
		if at != nil && at.After(now) && (config.next.IsZero() || at.Before(config.next)) {
			config.next = at.UTC()
		}
	}
	return config
}

type trackedBoard struct {
	refs   int // Protected by Hub.scoreboardMu.
	mu     sync.Mutex
	closed bool
	config scoreboardConfig
	timer  *time.Timer
}

func (h *Hub) trackScoreboard(filter *SubmissionsFilter) {
	if filter.ContestId == nil || h.scoreboard == nil {
		return
	}
	id := *filter.ContestId
	h.scoreboardMu.Lock()
	defer h.scoreboardMu.Unlock()
	b := h.boards[id]
	if b == nil {
		b = &trackedBoard{config: filter.board}
		h.boards[id] = b
		b.mu.Lock()
		h.schedule(id, b)
		b.mu.Unlock()
	}
	b.refs++
}

func (h *Hub) releaseScoreboard(id *uuid.UUID) {
	if id == nil || h.scoreboard == nil {
		return
	}
	h.scoreboardMu.Lock()
	b := h.boards[*id]
	b.refs--
	last := b.refs == 0
	if last {
		delete(h.boards, *id)
	}
	h.scoreboardMu.Unlock()
	if last {
		b.mu.Lock()
		b.closed = true
		if b.timer != nil {
			b.timer.Stop()
		}
		b.mu.Unlock()
	}
}

func (h *Hub) board(id uuid.UUID) *trackedBoard {
	h.scoreboardMu.Lock()
	defer h.scoreboardMu.Unlock()
	return h.boards[id]
}

func (h *Hub) schedule(id uuid.UUID, b *trackedBoard) {
	if b.timer != nil {
		b.timer.Stop()
	}
	if !b.config.next.IsZero() {
		b.timer = time.AfterFunc(time.Until(b.config.next), func() { h.refreshBoard(id, b) })
	}
}

func (h *Hub) refreshBoard(id uuid.UUID, b *trackedBoard) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed || h.board(id) != b {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ctx = accessmodel.WithReadTime(ctx, time.Now().UTC())
	event := &WrappedEvent{boardOnly: true, submissionMeta: &submissionsmodel.SubmissionEventMeta{ContestId: &id}}
	if err := h.loadScoreboard(ctx, event, b); err != nil {
		slog.Warn("refresh scoreboard", "contest", id, "error", err)
		if b.timer != nil {
			b.timer.Stop()
		}
		b.timer = time.AfterFunc(time.Second, func() { h.refreshBoard(id, b) })
		return
	}
	if event.scoreboardPublic == nil {
		return
	}
	if err := h.projectTopics(ctx, event, nil); err != nil {
		slog.Warn("project scoreboard topics", "contest", id, "error", err)
		return
	}
	h.broadcast(event)
}

func scoreboardEnvelope(scoreboard *contestsmodel.ScoreboardResponse, userID uuid.UUID, unfrozen, replace bool) ([]byte, error) {
	raw, err := json.Marshal(scoreboard)
	if err != nil {
		return nil, fmt.Errorf("marshal scoreboard: %w", err)
	}
	var dto observerv1.ScoreboardResponseModel
	if err := json.Unmarshal(raw, &dto); err != nil {
		return nil, fmt.Errorf("convert scoreboard: %w", err)
	}
	msg := observerv1.ScoreboardUpdatedMessage{EventType: new(observerv1.ScoreboardUpdatedMessageEventType),
		Payload: &observerv1.MessageScoreboardUpdated{UserId: userID, Unfrozen: unfrozen, Replace: replace, Scoreboard: &dto}}
	data, err := json.Marshal(msg)
	if err != nil {
		return nil, fmt.Errorf("marshal scoreboard update: %w", err)
	}
	return data, nil
}

func (h *Hub) projectScoreboard(ctx context.Context, event *WrappedEvent) error {
	if h.contests == nil || h.scoreboard == nil {
		return nil
	}
	if event.EventType != submissionsmodel.SubmissionEventCreated && event.EventType != submissionsmodel.SubmissionEventCompleted {
		return nil
	}
	meta := event.submissionMeta
	if meta == nil || meta.ContestId == nil || meta.UserId == nil {
		return nil
	}
	b := h.board(*meta.ContestId)
	if b == nil {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return h.loadScoreboard(ctx, event, b)
}

func (h *Hub) loadScoreboard(ctx context.Context, event *WrappedEvent, b *trackedBoard) error {
	meta := event.submissionMeta
	contest, err := h.contests.GetContest(ctx, *meta.ContestId)
	if err != nil {
		return err
	}
	event.projectionContest = &contest
	configuration := scoreboardConfigurationAt(contest, accessmodel.ReadTime(ctx))
	replace := configuration != b.config
	if event.boardOnly && !replace {
		h.schedule(contest.ID, b)
		return nil
	}
	var public *contestsmodel.ScoreboardResponse
	if replace {
		public, err = h.scoreboard.ProjectScoreboard(ctx, *meta.ContestId, false)
	} else {
		public, err = h.scoreboard.GetContestScoreboardUser(ctx, *meta.ContestId, *meta.UserId, false)
	}
	if err != nil {
		return fmt.Errorf("project public scoreboard: %w", err)
	}
	live := public
	if public.IsFrozen {
		if replace {
			live, err = h.scoreboard.ProjectScoreboard(ctx, *meta.ContestId, true)
		} else {
			live, err = h.scoreboard.GetContestScoreboardUser(ctx, *meta.ContestId, *meta.UserId, true)
		}
		if err != nil {
			return fmt.Errorf("project unfrozen scoreboard: %w", err)
		}
	}
	var userID uuid.UUID
	if meta.UserId != nil {
		userID = *meta.UserId
	}
	event.scoreboardPublic, err = scoreboardEnvelope(public, userID, false, replace)
	if err != nil {
		return err
	}
	event.scoreboardUnfrozen, err = scoreboardEnvelope(live, userID, true, replace)
	if err != nil {
		return err
	}

	if replace {
		b.config = configuration
		h.schedule(contest.ID, b)
	}
	return nil
}
