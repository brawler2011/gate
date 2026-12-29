package judging

import (
	"context"
	"fmt"
	"uuid"

	eventdata "github.com/brawler2011/gate/backend/internal/events"
	submissionsmodel "github.com/brawler2011/gate/backend/internal/submissions/model"
)

// SystemTest rejudges on all tests the contest submissions judged on pretests whose contest has ended.
func SystemTest(ctx context.Context, transactions JudgeTransactions) (int, error) {
	var count int
	err := transactions.Within(ctx, func(tx JudgeTxStore) error {
		resets, err := tx.ResetFinishedPretests(ctx)
		if err != nil {
			return err
		}
		if len(resets) > 0 {
			ids := make([]uuid.UUID, len(resets))
			notices := make([]eventdata.Notice, len(resets))
			for i, reset := range resets {
				ids[i] = reset.ID
				notices[i] = eventdata.Notice{Type: submissionsmodel.SubmissionEventCreated, ID: reset.ID}
			}
			if _, err := tx.ScheduleJobs(ctx, ids); err != nil {
				return err
			}
			if err := tx.NotifyBatch(ctx, notices); err != nil {
				return fmt.Errorf("notify system test submissions: %w", err)
			}
		}
		count = len(resets)
		return nil
	})
	return count, err
}
