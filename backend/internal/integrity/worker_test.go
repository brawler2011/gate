package integrity

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"uuid"

	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	"github.com/brawler2011/gate/backend/pkg/points"
	"github.com/stretchr/testify/require"
)

type testQueue struct {
	job    Job
	inputs Inputs
	result Result
	stop   context.CancelFunc
}

func (q *testQueue) ClaimRun(context.Context, time.Duration) (*Job, error) { return &q.job, nil }
func (q *testQueue) LoadInputs(context.Context, uuid.UUID) (Inputs, error) { return q.inputs, nil }
func (q *testQueue) FinishRun(_ context.Context, _ Job, r Result) error {
	q.result = r
	q.stop()
	return nil
}

func (q *testQueue) run(t *testing.T, url string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	q.stop = cancel
	worker := Worker{Queue: q, Logger: slog.New(slog.DiscardHandler), Client: &Client{HTTP: http.DefaultClient, URL: url, ValidateReport: func([]byte) error { return nil }}}
	require.NoError(t, worker.Run(ctx))
	require.ErrorIs(t, ctx.Err(), context.Canceled)
}

func TestWorkerSendsContestSnapshot(t *testing.T) {
	start := time.Unix(1800000000, 0)
	end := start.Add(30 * 24 * time.Hour)
	score := points.Value(1234)
	contest, problem, user, ref := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	q := testQueue{job: Job{Run: Run{ContestID: contest, Settings: Settings{ContestFormat: "online", PriorityMinScore: 12, PriorityMinSolved: 0}}},
		inputs: Inputs{
			Contest:      contestsmodel.Contest{StartTime: &start, EndTime: &end},
			Problems:     []contestsmodel.ContestProblem{{ProblemID: problem, Ordinal: 2, Title: "Paths"}},
			Participants: []contestsmodel.ScoreboardItem{{UserID: user, Username: "ann", Score: &score, ProblemsSolved: 2}},
			Submissions:  []Submission{{ID: uuid.New(), UserID: user, ProblemID: problem, Language: "cpp", Verdict: "CE", SubmittedAt: start.Add(1500 * time.Millisecond), Code: "int main("}},
			References:   []Reference{{ID: ref, ReferenceInput: ReferenceInput{ProblemID: problem, Label: "AI", SourceKind: "ai", Language: "cpp", Code: "int main(){}"}}},
		}}
	body := make(chan []byte, 1)
	report := fmt.Sprintf(`{"contest_id":%q,"contest_format":"online","summary":{"total_submissions":1},"suspects":[],"pairs":[],"signals":[],"clusters":[],"problem_stats":[]}`, contest)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /analyze", func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		body <- raw
		_, _ = io.WriteString(w, report)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	q.run(t, server.URL+"/")
	require.Empty(t, q.result.ErrorMessage)
	require.JSONEq(t, report, string(q.result.Report))
	require.JSONEq(t, `{"total_submissions":1}`, string(q.result.Summary))
	var data map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(<-body, &data))
	require.JSONEq(t, `2592000`, string(data["duration_sec"]))
	require.JSONEq(t, `1800000000`, string(data["start_time"]))
	require.JSONEq(t, `0`, string(data["priority_min_solved"]))
	require.JSONEq(t, fmt.Sprintf(`[{"id":%q,"code":"B","title":"Paths"}]`, problem), string(data["problems"]))
	require.JSONEq(t, fmt.Sprintf(`[{"user_id":%q,"login":"ann","display_name":"","total_score":12.34,"solved_count":2}]`, user), string(data["participants"]))
	var subs []map[string]any
	require.NoError(t, json.Unmarshal(data["submissions"], &subs))
	require.Len(t, subs, 2)
	require.Equal(t, "CE", subs[0]["verdict"])
	require.Equal(t, "int main(", subs[0]["code"])
	require.InDelta(t, 1800000001.5, subs[0]["submitted_at"], 1e-6)
	require.Equal(t, true, subs[1]["is_reference"])
	require.Equal(t, ref.String(), subs[1]["reference_id"])
	require.Equal(t, "AI", subs[1]["reference_label"])
	require.Equal(t, "ai", subs[1]["reference_kind"])
}

func TestWorkerFailsClosed(t *testing.T) {
	q := testQueue{job: Job{Run: Run{ContestID: uuid.New(), Settings: Settings{ContestFormat: "onsite"}}}}
	q.run(t, "")
	require.Contains(t, q.result.ErrorMessage, "not configured")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, `{"contest_id":%q,"contest_format":"onsite","summary":{}}`, uuid.New())
	}))
	defer server.Close()
	q.run(t, server.URL)
	require.Contains(t, q.result.ErrorMessage, "invalid integrity report")
	require.Empty(t, q.result.Report)
}
