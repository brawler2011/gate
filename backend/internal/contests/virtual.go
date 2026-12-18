package contests

import (
	"context"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/access"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	"github.com/brawler2011/gate/backend/pkg"
)

// StartVirtualRun begins the caller's replay of a finished contest with the contest's duration.
func (uc *ContestsUseCase) StartVirtualRun(ctx context.Context, contestID uuid.UUID) (contestsmodel.VirtualRun, error) {
	var run contestsmodel.VirtualRun
	err := access.WithinContest(ctx, uc.transactions, contestID, accessmodel.ContestStartVirtual, func(tx CommandTxStore, a access.ContestAccess) error {
		c := a.Facts.Contest
		run = contestsmodel.VirtualRun{UserID: a.Actor.Id, StartedAt: a.Facts.Now, EndsAt: a.Facts.Now.Add(c.EndTime.Sub(*c.StartTime))}
		return tx.CreateVirtualRun(ctx, contestID, run)
	})
	return run, err
}

// FinishVirtualRun ends the caller's run early; later submissions follow the upsolving rules.
func (uc *ContestsUseCase) FinishVirtualRun(ctx context.Context, contestID uuid.UUID) error {
	return access.WithinContest(ctx, uc.transactions, contestID, accessmodel.ContestView, func(tx CommandTxStore, a access.ContestAccess) error {
		if !a.Replaying() {
			return pkg.Wrap(pkg.ErrConflict, nil, "no virtual run is in progress")
		}
		return tx.FinishVirtualRun(ctx, contestID, a.Actor.Id, a.Facts.Now)
	})
}
