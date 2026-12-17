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
	"github.com/brawler2011/gate/backend/internal/access"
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
		b.timer = time.AfterFunc(time.Until(b.config.next), func() { h.refreshBoard(id, b, false) })
	}
}

func (h *Hub) refreshBoard(id uuid.UUID, b *trackedBoard, force bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed || h.board(id) != b {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ctx = accessmodel.WithReadTime(ctx, time.Now().UTC())
	event := &WrappedEvent{boardOnly: true, submissionMeta: &submissionsmodel.SubmissionEventMeta{ContestId: &id}}
	recipients := h.recipients(event)
	if len(recipients) == 0 {
		return
	}
	if err := h.loadScoreboard(ctx, event, b, force); err != nil {
		slog.Warn("refresh scoreboard", "contest", id, "error", err)
		if b.timer != nil {
			b.timer.Stop()
		}
		b.timer = time.AfterFunc(time.Second, func() { h.refreshBoard(id, b, force) })
		return
	}
	if event.scoreboardPublic == nil {
		return
	}
	if err := h.projectFrames(ctx, event, nil); err != nil {
		slog.Warn("project scoreboard frames", "contest", id, "error", err)
		return
	}
	event.broadcast(recipients)
}

func scoreboardResponseDTO(sb *contestsmodel.ScoreboardResponse) *observerv1.ScoreboardResponseModel {
	if sb == nil {
		return &observerv1.ScoreboardResponseModel{}
	}
	problems := make([]observerv1.ScoreboardProblemHeaderModel, len(sb.Problems))
	for i, p := range sb.Problems {
		problems[i] = observerv1.ScoreboardProblemHeaderModel{
			ProblemId: p.ProblemID,
			Title:     p.Title,
			ShortName: p.ShortName,
			Ordinal:   p.Ordinal,
			MaxScore:  p.MaxScore.Float64(),
		}
	}
	items := make([]observerv1.ScoreboardItemModel, len(sb.Items))
	for i, item := range sb.Items {
		results := make([]observerv1.ScoreboardProblemResultModel, len(item.ProblemResults))
		for j, r := range item.ProblemResults {
			penalty := r.Penalty
			res := observerv1.ScoreboardProblemResultModel{
				ProblemId:       r.ProblemID,
				Solved:          r.Solved,
				FailedAttempts:  r.FailedAttempts,
				PendingAttempts: r.PendingAttempts,
				FirstAcTime:     r.FirstACTime,
				TimeMinutes:     r.TimeMinutes,
				Penalty:         &penalty,
				ScoredAt:        r.ScoredAt,
			}
			if r.Score != nil {
				v := r.Score.Float64()
				res.Score = &v
			}
			results[j] = res
		}
		row := observerv1.ScoreboardItemModel{
			UserId:         item.UserID,
			Username:       item.Username,
			ProblemsSolved: item.ProblemsSolved,
			TotalPenalty:   item.TotalPenalty,
			LastAcceptedAt: item.LastAcceptedAt,
			ScoredAt:       item.ScoredAt,
			Rank:           item.Rank,
			ProblemResults: results,
		}
		if item.Score != nil {
			v := item.Score.Float64()
			row.Score = &v
		}
		if item.Virtual {
			v := true
			row.Virtual = &v
		}
		items[i] = row
	}
	ranking := observerv1.ValuesToContestRanking[string(sb.Ranking)]
	tieBreak := observerv1.ValuesToContestTieBreak[string(sb.TieBreak)]
	return &observerv1.ScoreboardResponseModel{
		ContestId:         sb.ContestID,
		ContestLogin:      sb.ContestLogin,
		OrganizationLogin: sb.OrganizationLogin,
		PenaltyPerAttempt: sb.PenaltyPerAttempt,
		Ranking:           &ranking,
		TieBreak:          &tieBreak,
		IsFrozen:          sb.IsFrozen,
		FreezeTime:        sb.FreezeTime,
		Problems:          problems,
		Items:             items,
	}
}

func scoreboardEnvelope(scoreboard *contestsmodel.ScoreboardResponse, userID uuid.UUID, unfrozen, replace bool) ([]byte, error) {
	msg := observerv1.ScoreboardUpdatedMessage{
		EventType: new(observerv1.ScoreboardUpdatedMessageEventType),
		Payload: &observerv1.MessageScoreboardUpdated{
			UserId:     userID,
			Unfrozen:   unfrozen,
			Replace:    replace,
			Scoreboard: scoreboardResponseDTO(scoreboard),
		},
	}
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
	return h.loadScoreboard(ctx, event, b, false)
}

func (h *Hub) loadScoreboard(ctx context.Context, event *WrappedEvent, b *trackedBoard, force bool) error {
	meta := event.submissionMeta
	contest, err := h.contests.GetContest(ctx, *meta.ContestId)
	if err != nil {
		return err
	}
	event.projectionContest = &contest
	configuration := scoreboardConfigurationAt(contest, accessmodel.ReadTime(ctx))
	replace := force || configuration != b.config
	if event.boardOnly && !replace {
		h.schedule(contest.ID, b)
		return nil
	}
	row := meta.UserId
	if replace {
		row = nil
	}
	project, err := h.scoreboard.LoadScoreboard(ctx, contest, row)
	if err != nil {
		return fmt.Errorf("load scoreboard: %w", err)
	}
	public := project(false)
	var userID uuid.UUID
	if meta.UserId != nil {
		userID = *meta.UserId
	}
	event.scoreboardPublic, err = scoreboardEnvelope(public, userID, false, replace)
	if err != nil {
		return err
	}
	if _, needed := event.projections[access.AudienceManagers]; needed {
		live := public
		if public.IsFrozen {
			live = project(true)
		}
		event.scoreboardUnfrozen, err = scoreboardEnvelope(live, userID, true, replace)
		if err != nil {
			return err
		}
	}

	if replace {
		b.config = configuration
		h.schedule(contest.ID, b)
	}
	return nil
}
