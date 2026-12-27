package reconciler

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/brawler2011/gate/gateway/internal/config"
	"github.com/brawler2011/gate/gateway/internal/gateclient"
	"github.com/brawler2011/gate/gateway/internal/oldgate"
	"github.com/brawler2011/gate/gateway/internal/store"
)

type fakeNewGate struct {
	subs  []gateclient.SubmissionItem
	board *gateclient.ScoreboardResponse
}

func (f *fakeNewGate) ListAllContestSubmissions(_ context.Context, _ string) ([]gateclient.SubmissionItem, error) {
	return f.subs, nil
}
func (f *fakeNewGate) GetContestScoreboard(_ context.Context, _ string) (*gateclient.ScoreboardResponse, error) {
	return f.board, nil
}

type fakeOldGate struct {
	subs []oldgate.Submission
	rows []oldgate.MonitorRow
}

func (f *fakeOldGate) FetchSubmissions(_ context.Context, _ string) ([]oldgate.Submission, error) {
	return f.subs, nil
}
func (f *fakeOldGate) FetchMonitor(_ context.Context, _, _ string) ([]oldgate.MonitorRow, error) {
	return f.rows, nil
}

type fakeNotifier struct {
	msgs []string
}

func (f *fakeNotifier) Notify(_ context.Context, text string) error {
	f.msgs = append(f.msgs, text)
	return nil
}

func TestReconciler_DetectsAndDeduplicatesDiffs(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "rec.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	// Seed SQLite mappings as the resolver would during reverse-proxy mirroring.
	_ = st.SaveProblemMapping(ctx, "1", "10", "p-10", "A")
	_ = st.SaveUserMapping(ctx, store.UserMappingRecord{OldUserID: "101", NewUserID: "u-101", Username: "ivanov", DisplayName: "Иванов Иван"})

	cfg := &config.Config{
		Reconciler: config.ReconcilerConfig{
			Enabled:     true,
			GracePeriod: config.Duration{Duration: time.Minute},
		},
		Mappings: config.MappingsConfig{
			Contests: map[string]config.ContestMapping{
				"1": {
					ContestID:         "c-1",
					Scoring:           "acm",
					OldSubmissionsURL: "http://old/status",
					OldMonitorURL:     "http://old/monitor",
				},
			},
		},
	}

	oldTime := time.Now().UTC().Add(-5 * time.Minute)
	newGate := &fakeNewGate{
		subs: []gateclient.SubmissionItem{
			{ID: "new-sub-1", UserID: "u-101", Username: "ivanov", ProblemID: "p-10", State: 106, CreatedAt: oldTime}, // WA
		},
		board: &gateclient.ScoreboardResponse{
			ContestID: "c-1",
			Items: []gateclient.ScoreboardItem{
				{UserID: "u-101", Username: "ivanov", ProblemsSolved: 0, TotalPenalty: 0},
			},
		},
	}
	oldGate := &fakeOldGate{
		subs: []oldgate.Submission{
			{ID: "777", UserID: "101", UserName: "Иванов Иван", ProblemID: "10", Status: 2, Verdict: "OK", Timestamp: oldTime.Unix()},
			{ID: "778", UserID: "101", UserName: "Иванов Иван", ProblemID: "10", Status: 2, Verdict: "WA", Timestamp: oldTime.Unix()},
		},
		rows: []oldgate.MonitorRow{
			{Place: 1, OldUserID: "101", UserName: "Иванов Иван", Solved: 1, Penalty: 15},
		},
	}
	notifier := &fakeNotifier{}

	rec := New(cfg, st, newGate, oldGate, notifier)
	rec.RunOnce(ctx)
	if len(notifier.msgs) != 2 {
		t.Fatalf("expected 2 alerts (submissions + scoreboard), got %d: %v", len(notifier.msgs), notifier.msgs)
	}
	if !strings.Contains(notifier.msgs[0], "old=2 vs new=1") || !strings.Contains(notifier.msgs[0], "problem#10") {
		t.Fatalf("unexpected submissions alert: %s", notifier.msgs[0])
	}
	if !strings.Contains(notifier.msgs[1], "ivanov") {
		t.Fatalf("unexpected scoreboard alert: %s", notifier.msgs[1])
	}

	// Running again with identical diffs must not re-alert.
	rec.RunOnce(ctx)
	if len(notifier.msgs) != 2 {
		t.Fatalf("expected deduplicated alerts to stay at 2, got %d", len(notifier.msgs))
	}
}
