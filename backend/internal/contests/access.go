package contests

import (
	"context"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/access"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	"github.com/brawler2011/gate/backend/internal/scoreboard"
	"github.com/brawler2011/gate/backend/pkg"
)

// usableProblemPackage checks the source problem inside the contest command and resolves the package to pin.
func usableProblemPackage(ctx context.Context, tx CommandTxStore, problemID, packageID uuid.UUID, allowLatest bool) (uuid.UUID, error) {
	if _, err := access.Problem(ctx, tx, problemID, accessmodel.ProblemUse); err != nil {
		return uuid.Nil(), err
	}
	pack, err := tx.ResolveContestProblemPackage(ctx, problemID, packageID, allowLatest)
	if err != nil {
		return uuid.Nil(), err
	}
	if pack.ID == uuid.Nil() || pack.ProblemID != problemID {
		return uuid.Nil(), pkg.ErrInvalid
	}
	return pack.ID, nil
}

// GetContestScoreboard adds virtual rows when asked; a caller replaying the contest always gets the replayed standings.
func (uc *ContestsUseCase) GetContestScoreboard(ctx context.Context, contestID uuid.UUID, unfrozen, virtual bool) (*contestsmodel.ScoreboardResponse, error) {
	snap, err := uc.GetContestScoreboardSnapshot(ctx, contestID, unfrozen, virtual)
	if err != nil {
		return nil, err
	}
	return snap.Response, nil
}

// GetContestScoreboardSnapshot returns the scoreboard together with its ETag and cacheability metadata.
func (uc *ContestsUseCase) GetContestScoreboardSnapshot(ctx context.Context, contestID uuid.UUID, unfrozen, virtual bool) (*contestsmodel.ScoreboardSnapshot, error) {
	a, err := access.Contest(ctx, uc.access, contestID, accessmodel.ContestView)
	if err != nil {
		return nil, err
	}
	if !a.Can(accessmodel.ContestViewScoreboard) {
		start := a.Facts.Contest.StartTime
		if start == nil || a.Facts.Now.Before(*start) {
			return nil, pkg.Wrap(pkg.ErrContestNotStarted, nil, "contest has not started yet")
		}
		return nil, pkg.ErrForbidden
	}
	if unfrozen && !a.Can(accessmodel.ContestManage) && a.Actor.OrganizationKey == nil {
		return nil, pkg.ErrForbidden
	}
	now := accessmodel.ReadTime(ctx)
	var replay *contestsmodel.VirtualRun
	if a.Replaying() {
		replay = a.Facts.Run
		now = a.Facts.Now
	}
	snap, err := uc.scoreboard.GetSnapshot(ctx, scoreboard.Request{
		Contest:  a.Facts.Contest,
		Now:      now,
		Unfrozen: unfrozen,
		Virtual:  virtual,
		Replay:   replay,
		CallerID: a.Actor.Id,
	})
	if err != nil {
		return nil, err
	}
	return &contestsmodel.ScoreboardSnapshot{
		Response: snap.Response,
		ETag:     snap.ETag,
		Public:   a.Actor.IsGuest() && a.Facts.Contest.Visibility == contestsmodel.ContestVisibilityPublic && !unfrozen && replay == nil,
	}, nil
}
