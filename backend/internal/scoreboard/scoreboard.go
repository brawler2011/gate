// Package scoreboard computes contest standings from contest runs and submissions.
package scoreboard

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"sort"
	"time"
	"uuid"

	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	submissionsmodel "github.com/brawler2011/gate/backend/internal/submissions/model"
	"github.com/brawler2011/gate/backend/pkg/points"
	"golang.org/x/sync/singleflight"
)

// Store provides the read-only contest data needed to build a scoreboard.
type Store interface {
	GetContestProblems(ctx context.Context, contestID uuid.UUID) ([]contestsmodel.ContestProblem, error)
	ListContestParticipants(ctx context.Context, contestID uuid.UUID) (map[uuid.UUID]string, error)
	ListVirtualRuns(ctx context.Context, contestID uuid.UUID, userID *uuid.UUID) ([]contestsmodel.VirtualRun, error)
	GetScoreboardSubmissions(ctx context.Context, filter contestsmodel.ScoreboardFilter) ([]contestsmodel.ScoreboardSubmission, error)
}

// Request describes a scoreboard view to build.
type Request struct {
	Contest  contestsmodel.Contest
	Now      time.Time
	Unfrozen bool
	Virtual  bool
	// Replay is non-nil when the caller is actively replaying the contest;
	// every row is cut at the caller's elapsed time and frozen by that clock.
	Replay   *contestsmodel.VirtualRun
	CallerID uuid.UUID
}

// Service builds contest scoreboards and deduplicates concurrent identical reads.
type Service struct {
	store   Store
	flights singleflight.Group
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

const singleflightTimeout = 15 * time.Second

// Build computes the full scoreboard for req.
func (s *Service) Build(ctx context.Context, req Request) (*contestsmodel.ScoreboardResponse, error) {
	if req.Replay != nil {
		return s.build(ctx, req)
	}
	// Deduplicate concurrent identical reads across viewers on the same instance.
	key := fmt.Sprintf("%s:%d:%t:%t:%t", req.Contest.ID, req.Contest.UpdatedAt.UnixNano(), req.Contest.IsFrozenAt(req.Now), req.Unfrozen, req.Virtual)
	ch := s.flights.DoChan(key, func() (any, error) {
		buildCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), singleflightTimeout)
		defer cancel()
		return s.build(buildCtx, req)
	})
	select {
	case <-ctx.Done():
		return nil, fmt.Errorf("build scoreboard: %w", ctx.Err())
	case res := <-ch:
		if res.Err != nil {
			return nil, fmt.Errorf("build scoreboard: %w", res.Err)
		}
		return res.Val.(*contestsmodel.ScoreboardResponse), nil
	}
}

// Run defines the time window and freeze rules for one scoreboard row.
type Run struct {
	UserID       uuid.UUID
	Username     string
	Virtual      bool
	StartTime    *time.Time
	EndTime      *time.Time
	Cutoff       *time.Time
	Frozen       bool
	FreezeTime   *time.Time
	ManualFreeze bool
}

type rankedRow struct {
	item    contestsmodel.ScoreboardItem
	elapsed *time.Duration
	tieTime *time.Time
}

func (s *Service) build(ctx context.Context, req Request) (*contestsmodel.ScoreboardResponse, error) {
	contest := req.Contest
	problems, err := s.store.GetContestProblems(ctx, contest.ID)
	if err != nil {
		return nil, fmt.Errorf("build scoreboard: %w", err)
	}
	participants, err := s.store.ListContestParticipants(ctx, contest.ID)
	if err != nil {
		return nil, fmt.Errorf("build scoreboard: %w", err)
	}

	replaying := req.Replay != nil && contest.StartTime != nil && contest.EndTime != nil
	includeVirtual := (req.Virtual || replaying) && contest.StartTime != nil && contest.EndTime != nil

	var elapsed *time.Duration
	if replaying {
		e := req.Now.Sub(req.Replay.StartedAt)
		elapsed = &e
	}
	at := func(start time.Time) time.Time {
		if elapsed == nil {
			return req.Now
		}
		return start.Add(*elapsed)
	}

	var officialSubs []contestsmodel.ScoreboardSubmission
	if len(participants) > 0 {
		officialSubs, err = s.store.GetScoreboardSubmissions(ctx, contestsmodel.ScoreboardFilter{
			ContestID:       contest.ID,
			Kind:            submissionsmodel.KindContest,
			IncludeSubtasks: contest.Settings.UsesSubtasks(),
		})
		if err != nil {
			return nil, err
		}
	}

	var virtualRuns []contestsmodel.VirtualRun
	var virtualSubs []contestsmodel.ScoreboardSubmission
	if includeVirtual {
		var onlyUser *uuid.UUID
		if !req.Virtual {
			onlyUser = &req.CallerID
		}
		virtualRuns, err = s.store.ListVirtualRuns(ctx, contest.ID, onlyUser)
		if err != nil {
			return nil, err
		}
		if len(virtualRuns) > 0 {
			virtualSubs, err = s.store.GetScoreboardSubmissions(ctx, contestsmodel.ScoreboardFilter{
				ContestID:       contest.ID,
				Kind:            submissionsmodel.KindVirtual,
				UserID:          onlyUser,
				IncludeSubtasks: contest.Settings.UsesSubtasks(),
			})
			if err != nil {
				return nil, err
			}
		}
	}

	shown := req.Now
	if contest.StartTime != nil && elapsed != nil {
		shown = at(*contest.StartTime)
	}
	officialFrozen := contest.IsFrozenAt(shown)
	responseFrozen := officialFrozen
	responseFreezeTime := contest.GetFreezeTime()

	var officialCutoff *time.Time
	if elapsed != nil {
		officialCutoff = &shown
	}

	ordinals := make(map[uuid.UUID]int, len(problems))
	for i := range problems {
		ordinals[problems[i].ProblemID] = i
	}
	manualFreeze := contest.Settings.FreezeStatus == contestsmodel.FreezeStatusFrozen

	rows := make([]rankedRow, 0, len(participants)+len(virtualRuns))

	officialByUser := groupByUser(officialSubs)
	for userID, username := range participants {
		run := Run{
			UserID:       userID,
			Username:     username,
			StartTime:    contest.StartTime,
			EndTime:      contest.EndTime,
			Cutoff:       officialCutoff,
			Frozen:       officialFrozen && !req.Unfrozen,
			FreezeTime:   contest.GetFreezeTime(),
			ManualFreeze: manualFreeze,
		}
		rows = append(rows, scoreRun(&contest.Settings, problems, ordinals, run, officialByUser[userID]))
	}

	if len(virtualRuns) > 0 {
		virtualByUser := groupByUser(virtualSubs)
		for _, vr := range virtualRuns {
			if !req.Virtual && vr.UserID != req.CallerID {
				continue
			}
			shifted := contest.Shift(vr)
			cutoff := vr.Over()
			if t := at(vr.StartedAt); t.Before(cutoff) {
				cutoff = t
			}
			runFrozen := shifted.IsFrozenAt(at(vr.StartedAt))
			run := Run{
				UserID:       vr.UserID,
				Username:     vr.Username,
				Virtual:      true,
				StartTime:    shifted.StartTime,
				EndTime:      shifted.EndTime,
				Cutoff:       &cutoff,
				Frozen:       runFrozen && !req.Unfrozen,
				FreezeTime:   shifted.GetFreezeTime(),
				ManualFreeze: manualFreeze,
			}
			rows = append(rows, scoreRun(&contest.Settings, problems, ordinals, run, virtualByUser[vr.UserID]))
			if vr.UserID == req.CallerID && elapsed != nil {
				responseFrozen = runFrozen
				responseFreezeTime = shifted.GetFreezeTime()
			}
		}
	}

	items := rankRows(rows, contest.Settings)
	return buildResponse(contest, problems, responseFrozen, responseFreezeTime, items), nil
}

func groupByUser(subs []contestsmodel.ScoreboardSubmission) map[uuid.UUID][]contestsmodel.ScoreboardSubmission {
	byUser := make(map[uuid.UUID][]contestsmodel.ScoreboardSubmission)
	for len(subs) > 0 {
		user := subs[0].UserID
		end := 1
		for end < len(subs) && subs[end].UserID == user {
			end++
		}
		if existing, ok := byUser[user]; ok {
			byUser[user] = append(existing, subs[:end]...)
		} else {
			byUser[user] = subs[:end]
		}
		subs = subs[end:]
	}
	return byUser
}

func scoreRun(
	settings *contestsmodel.ContestSettings,
	problems []contestsmodel.ContestProblem,
	ordinals map[uuid.UUID]int,
	run Run,
	subs []contestsmodel.ScoreboardSubmission,
) rankedRow {
	item := contestsmodel.ScoreboardItem{
		UserID:         run.UserID,
		Username:       run.Username,
		Virtual:        run.Virtual,
		ProblemResults: []contestsmodel.ContestProblemResult{},
	}
	if settings.Ranking == contestsmodel.RankingPoints {
		item.Score = new(points.Value)
	}
	if len(subs) == 0 || len(problems) == 0 {
		return rankedRow{item: item}
	}

	attempts := make([][]contestsmodel.ScoreboardSubmission, len(problems))
	for i := range subs {
		idx, ok := ordinals[subs[i].ProblemID]
		if !ok {
			continue
		}
		attempts[idx] = append(attempts[idx], subs[i])
	}

	item.ProblemResults = make([]contestsmodel.ContestProblemResult, 0, len(problems))
	for i, history := range attempts {
		if len(history) == 0 {
			continue
		}
		if !isChronological(history) {
			slices.SortStableFunc(history, func(a, b contestsmodel.ScoreboardSubmission) int {
				return a.CreatedAt.Compare(b.CreatedAt)
			})
		}
		res, lastAC, ok := scoreProblem(settings, &problems[i], run, history)
		if !ok {
			continue
		}
		item.ProblemResults = append(item.ProblemResults, res)
		if lastAC != nil && (item.LastAcceptedAt == nil || lastAC.After(*item.LastAcceptedAt)) {
			item.LastAcceptedAt = lastAC
		}
		if res.Solved {
			item.ProblemsSolved++
		}
		if item.Score != nil {
			*item.Score += *res.Score
			if res.ScoredAt != nil && (item.ScoredAt == nil || res.ScoredAt.After(*item.ScoredAt)) {
				item.ScoredAt = res.ScoredAt
			}
		} else if res.Solved {
			item.TotalPenalty += int64(*res.TimeMinutes) + res.Penalty
		}
	}

	var tieTime *time.Time
	if settings.Ranking == contestsmodel.RankingPoints {
		tieTime = item.ScoredAt
	} else {
		tieTime = item.LastAcceptedAt
	}
	return rankedRow{item: item, elapsed: relativeElapsed(run.StartTime, tieTime), tieTime: tieTime}
}

func isChronological(subs []contestsmodel.ScoreboardSubmission) bool {
	for i := 1; i < len(subs); i++ {
		if subs[i].CreatedAt.Before(subs[i-1].CreatedAt) {
			return false
		}
	}
	return true
}

func relativeElapsed(start, at *time.Time) *time.Duration {
	if start == nil || at == nil {
		return nil
	}
	d := at.Sub(*start)
	return &d
}

// rankRows sorts rows and assigns shared ranks for ties on all ranking keys.
func rankRows(rows []rankedRow, s contestsmodel.ContestSettings) []contestsmodel.ScoreboardItem {
	compareTie := func(a, b *rankedRow) int {
		if a.elapsed != nil || b.elapsed != nil {
			return compareDurations(a.elapsed, b.elapsed)
		}
		return compareTimes(a.tieTime, b.tieTime)
	}
	compare := func(a, b *rankedRow) int {
		if s.Ranking == contestsmodel.RankingPoints {
			if c := cmp.Compare(*b.item.Score, *a.item.Score); c != 0 || s.TieBreak != contestsmodel.TieBreakTime {
				return c
			}
			return compareTie(a, b)
		}
		if c := cmp.Compare(b.item.ProblemsSolved, a.item.ProblemsSolved); c != 0 {
			return c
		}
		if c := cmp.Compare(a.item.TotalPenalty, b.item.TotalPenalty); c != 0 {
			return c
		}
		return compareTie(a, b)
	}

	sort.Slice(rows, func(i, j int) bool {
		a, b := &rows[i], &rows[j]
		if c := compare(a, b); c != 0 {
			return c < 0
		}
		if a.item.Username != b.item.Username {
			return a.item.Username < b.item.Username
		}
		return !a.item.Virtual && b.item.Virtual
	})

	items := make([]contestsmodel.ScoreboardItem, len(rows))
	for i := range rows {
		items[i] = rows[i].item
		items[i].Rank = int32(i + 1) // #nosec G115
		if i > 0 && compare(&rows[i-1], &rows[i]) == 0 {
			items[i].Rank = items[i-1].Rank
		}
	}
	return items
}

func compareDurations(a, b *time.Duration) int {
	switch {
	case a != nil && b != nil:
		return cmp.Compare(*a, *b)
	case a != nil:
		return -1
	case b != nil:
		return 1
	}
	return 0
}

func compareTimes(a, b *time.Time) int {
	switch {
	case a != nil && b != nil:
		return a.Compare(*b)
	case a != nil:
		return -1
	case b != nil:
		return 1
	}
	return 0
}

func buildResponse(
	contest contestsmodel.Contest,
	problems []contestsmodel.ContestProblem,
	frozen bool,
	freezeTime *time.Time,
	items []contestsmodel.ScoreboardItem,
) *contestsmodel.ScoreboardResponse {
	headers := make([]contestsmodel.ScoreboardProblemHeader, len(problems))
	for i, p := range problems {
		headers[i] = contestsmodel.ScoreboardProblemHeader{
			ProblemID: p.ProblemID,
			Title:     p.Title,
			ShortName: p.ShortName,
			Ordinal:   int32(p.Ordinal), // #nosec G115
			MaxScore:  p.MaxScore,
			Bonus:     p.Bonus,
		}
	}
	return &contestsmodel.ScoreboardResponse{
		ContestID:         contest.ID,
		ContestLogin:      contest.Login,
		OrganizationLogin: contest.OrganizationLogin,
		ShowLastAccepted:  contest.Settings.ShowLastAccepted,
		PenaltyPerAttempt: contest.Settings.Penalty,
		Ranking:           contest.Settings.Ranking,
		TieBreak:          contest.Settings.TieBreak,
		IsFrozen:          frozen,
		FreezeTime:        freezeTime,
		Problems:          headers,
		Items:             items,
	}
}
