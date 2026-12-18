package scoreboard

import (
	"time"
	"uuid"

	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	submissionsmodel "github.com/brawler2011/gate/backend/internal/submissions/model"
	"github.com/brawler2011/gate/backend/pkg/points"
	"github.com/brawler2011/gate/backend/pkg/formats/spec"
)

func scoreProblem(
	settings *contestsmodel.ContestSettings,
	problem *contestsmodel.ContestProblem,
	run Run,
	subs []contestsmodel.ScoreboardSubmission,
) (contestsmodel.ContestProblemResult, *time.Time, bool) {
	if settings.Ranking == contestsmodel.RankingPoints {
		return scorePoints(settings, problem, run, subs)
	}
	return scoreICPC(settings, problem, run, subs)
}

func withinRun(run Run, createdAt time.Time) bool {
	if run.StartTime != nil && createdAt.Before(*run.StartTime) {
		return false
	}
	if run.EndTime != nil && !createdAt.Before(*run.EndTime) {
		return false
	}
	if run.Cutoff != nil && !createdAt.Before(*run.Cutoff) {
		return false
	}
	return true
}

func isFrozenSubmission(run Run, createdAt time.Time) bool {
	if !run.Frozen {
		return false
	}
	return (run.FreezeTime != nil && !createdAt.Before(*run.FreezeTime)) || (run.FreezeTime == nil && run.ManualFreeze)
}

func ignoredState(settings *contestsmodel.ContestSettings, state submissionsmodel.State) bool {
	return state == submissionsmodel.Saved || state == submissionsmodel.GotIE || (state == submissionsmodel.GotCE && settings.IgnoreCE)
}

func elapsedMinutes(start *time.Time, at time.Time) *int32 {
	var m int32
	if start != nil {
		m = max(0, int32(at.Sub(*start).Minutes()))
	}
	return &m
}

func scoreICPC(
	settings *contestsmodel.ContestSettings,
	problem *contestsmodel.ContestProblem,
	run Run,
	subs []contestsmodel.ScoreboardSubmission,
) (contestsmodel.ContestProblemResult, *time.Time, bool) {
	var solved bool
	var failedAttempts, pendingAttempts int32
	seen := run.Cutoff == nil
	var firstACTime *time.Time

	for i := range subs {
		sub := &subs[i].SubmissionForScoreboard
		if !withinRun(run, sub.CreatedAt) {
			continue
		}
		seen = true
		if isFrozenSubmission(run, sub.CreatedAt) {
			if !settings.FreezeHidesAttempts {
				pendingAttempts++
			}
			continue
		}
		if ignoredState(settings, sub.State) {
			continue
		}
		if sub.State == submissionsmodel.Accepted {
			t := sub.CreatedAt
			firstACTime = &t
			solved = true
			break
		}
		failedAttempts++
	}

	// A replay or frozen board must not reveal that a problem will be attempted later.
	if !solved && failedAttempts == 0 && pendingAttempts == 0 && (run.Frozen || !seen) {
		return contestsmodel.ContestProblemResult{}, nil, false
	}

	result := contestsmodel.ContestProblemResult{
		ProblemID:       problem.ProblemID,
		Solved:          solved,
		FailedAttempts:  failedAttempts,
		PendingAttempts: pendingAttempts,
		FirstACTime:     firstACTime,
	}
	if solved {
		result.TimeMinutes = elapsedMinutes(run.StartTime, *firstACTime)
		result.Penalty = int64(failedAttempts) * int64(settings.Penalty)
	}
	return result, firstACTime, true
}

func scorePoints(
	settings *contestsmodel.ContestSettings,
	problem *contestsmodel.ContestProblem,
	run Run,
	subs []contestsmodel.ScoreboardSubmission,
) (contestsmodel.ContestProblemResult, *time.Time, bool) {
	var solved bool
	var failedAttempts, pendingAttempts, previous int32
	seen := run.Cutoff == nil
	var firstACTime, lastACTime *time.Time
	var best problemScore

	for i := range subs {
		sub := &subs[i].SubmissionForScoreboard
		if !withinRun(run, sub.CreatedAt) {
			continue
		}
		seen = true
		if isFrozenSubmission(run, sub.CreatedAt) {
			if !settings.FreezeHidesAttempts {
				pendingAttempts++
			}
			continue
		}
		if ignoredState(settings, sub.State) {
			continue
		}

		best.consider(settings, problem, sub, previous)
		previous++

		if sub.State == submissionsmodel.Accepted {
			t := sub.CreatedAt
			lastACTime = &t
			if firstACTime == nil {
				firstACTime = lastACTime
			}
			solved = true
		} else {
			if !solved || settings.ScorePolicy == contestsmodel.ScoreLast {
				failedAttempts++
			}
			if settings.ScorePolicy == contestsmodel.ScoreLast {
				solved = false
			}
		}
	}

	if !solved && failedAttempts == 0 && pendingAttempts == 0 && (run.Frozen || !seen) {
		return contestsmodel.ContestProblemResult{}, nil, false
	}

	result := contestsmodel.ContestProblemResult{
		ProblemID:       problem.ProblemID,
		Solved:          solved,
		FailedAttempts:  failedAttempts,
		PendingAttempts: pendingAttempts,
		FirstACTime:     firstACTime,
		Score:           new(best.value),
		ScoredAt:        best.at,
		Bonus:           best.bonus,
		Penalty:         best.penalty,
	}
	if best.at != nil {
		result.TimeMinutes = elapsedMinutes(run.StartTime, *best.at)
	}
	return result, lastACTime, true
}

// A package and its pretest subset may have different subtask layouts.
type scoreVersion struct {
	packageID uuid.UUID
	pretests  bool
}

type problemScore struct {
	value, bonus  points.Value
	penalty       int64
	at            *time.Time
	bestByVersion map[scoreVersion][]points.Value
}

func earned(problem *contestsmodel.ContestProblem, sub *contestsmodel.SubmissionForScoreboard) points.Value {
	switch {
	case sub.State == submissionsmodel.Accepted && problem.Grading != spec.GradingPoints:
		return problem.MaxScore
	case sub.State == submissionsmodel.Accepted || sub.State == submissionsmodel.Partial:
		return sub.Score
	}
	return 0
}

func (b *problemScore) combine(sub *contestsmodel.SubmissionForScoreboard) points.Value {
	if b.bestByVersion == nil {
		b.bestByVersion = make(map[scoreVersion][]points.Value)
	}
	version := scoreVersion{sub.PackageID, sub.Pretests}
	best := b.bestByVersion[version]
	if best == nil {
		best = make([]points.Value, len(sub.Subtasks))
		b.bestByVersion[version] = best
	} else if len(best) != len(sub.Subtasks) {
		// Inconsistent reports cannot safely be combined by position.
		return sub.Score
	}
	var total points.Value
	for i, score := range sub.Subtasks {
		best[i] = max(best[i], score)
		total += best[i]
	}
	return total
}

func (b *problemScore) consider(settings *contestsmodel.ContestSettings, problem *contestsmodel.ContestProblem, sub *contestsmodel.SubmissionForScoreboard, previous int32) {
	score := earned(problem, sub)
	if settings.UsesSubtasks() && score > 0 && len(sub.Subtasks) > 0 {
		score = b.combine(sub)
	}
	var bonus points.Value
	if sub.State == submissionsmodel.Accepted {
		bonus = problem.Bonus
	}
	penalty := int64(previous) * int64(settings.Penalty)
	score += bonus
	if penalty > int64(score/points.Unit) {
		score = 0
	} else {
		score -= points.Value(penalty) * points.Unit
	}
	if settings.ScorePolicy != contestsmodel.ScoreLast && score <= b.value {
		return
	}
	b.value, b.bonus, b.penalty = score, bonus, penalty
	b.at = nil
	if score > 0 {
		t := sub.CreatedAt
		b.at = &t
	}
}
