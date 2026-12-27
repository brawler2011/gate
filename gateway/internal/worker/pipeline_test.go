package worker_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/brawler2011/gate/gateway/internal/config"
	"github.com/brawler2011/gate/gateway/internal/gateclient"
	"github.com/brawler2011/gate/gateway/internal/httpapi"
	"github.com/brawler2011/gate/gateway/internal/oldgate"
	"github.com/brawler2011/gate/gateway/internal/resolver"
	"github.com/brawler2011/gate/gateway/internal/store"
	"github.com/brawler2011/gate/gateway/internal/telegram"
	"github.com/brawler2011/gate/gateway/internal/worker"
)

type spyNotifier struct {
	mu   sync.Mutex
	msgs []string
}

func (s *spyNotifier) Notify(_ context.Context, text string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.msgs = append(s.msgs, text)
	return nil
}

func (s *spyNotifier) last() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.msgs) == 0 {
		return ""
	}
	return s.msgs[len(s.msgs)-1]
}

func TestEndToEnd_ReverseProxyMirrorFlow(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "gateway.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	// Mock legacy xelez/gate server: renders submit_form HTML for valid PHPSESSID, redirects to /login for expired ones.
	var oldGateFetches atomic.Int32
	mockOldGate := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		oldGateFetches.Add(1)
		c, err := r.Cookie("PHPSESSID")
		if err != nil || c.Value != "sess-ivanov" {
			http.Redirect(w, r, "/login/", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`
<html><body>
  <a href="/users/?act=view&id=101" data-username="ivanov">Иванов Иван</a>
  <a href="/tester/?contest_id=1">Контест 1</a>
  <form method="POST">
    <select name="problem_id">
      <option value="10">A. Сумма двух чисел</option>
      <option value="11">B. Сортировка</option>
    </select>
  </form>
</body></html>`))
	}))
	defer mockOldGate.Close()

	// Mock new Gate server: starts down (503), then recovers.
	// Note that in new Gate, "Сумма двух чисел" is at position 2 (letter B!) to prove title-first matching
	// handles reordered problems safely, while position 1 (letter A) has a different problem.
	var gateDown atomic.Bool
	gateDown.Store(true)

	var stateMu sync.Mutex
	problems := []gateclient.ContestProblem{
		{ProblemID: "99999999-9999-9999-9999-999999999999", Title: "Другая задача", Position: 1},
		{ProblemID: "33333333-3333-3333-3333-333333333333", Title: "Сумма двух чисел", Position: 2},
	}
	members := []gateclient.ContestMember{
		{UserID: "11111111-1111-1111-1111-111111111111", Username: "ivanov", DisplayName: "Иванов Иван"},
	}
	var received []gateclient.ImportSubmissionRequest

	mockNewGate := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if gateDown.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/members"):
			stateMu.Lock()
			resp := gateclient.ListContestMembersResponse{Members: append([]gateclient.ContestMember(nil), members...)}
			resp.Pagination.Page = 1
			resp.Pagination.TotalPages = 1
			stateMu.Unlock()
			_ = json.NewEncoder(w).Encode(resp)

		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/contests/"):
			stateMu.Lock()
			resp := gateclient.GetContestResponse{Problems: append([]gateclient.ContestProblem(nil), problems...)}
			stateMu.Unlock()
			_ = json.NewEncoder(w).Encode(resp)

		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/submissions"):
			if r.Header.Get("Idempotency-Key") == "" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			var req gateclient.ImportSubmissionRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			stateMu.Lock()
			received = append(received, req)
			stateMu.Unlock()
			_, _ = w.Write([]byte(`{"id":"aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"}`))

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockNewGate.Close()

	cfg := &config.Config{
		MirrorSecret: "sec",
		OldGate: config.OldGateConfig{
			BaseURL:           mockOldGate.URL,
			SubmitPath:        "/tester/?page=submit",
			SessionCookieName: "PHPSESSID",
			SessionCacheTTL:   config.Duration{Duration: 5 * time.Minute},
			Timeout:           config.Duration{Duration: 5 * time.Second},
		},
		Gate: config.GateConfig{
			BaseURL: mockNewGate.URL,
			APIKey:  "test-key",
			Timeout: config.Duration{Duration: 5 * time.Second},
		},
		Worker: config.WorkerConfig{
			PollInterval:         config.Duration{Duration: 10 * time.Millisecond},
			InitialBackoff:       config.Duration{Duration: 20 * time.Millisecond},
			MaxBackoff:           config.Duration{Duration: 50 * time.Millisecond},
			MappingRetryInterval: config.Duration{Duration: 20 * time.Millisecond},
			BatchSize:            10,
		},
		Mappings: config.MappingsConfig{
			Compilers: map[string]string{"G++": "cpp17"},
			Contests: map[string]config.ContestMapping{
				"1": {ContestID: "22222222-2222-2222-2222-222222222222"},
			},
		},
	}

	notifier := &spyNotifier{}
	newClient := gateclient.New(cfg.Gate.BaseURL, cfg.Gate.APIKey, cfg.Gate.Timeout.Duration)
	oldClient := oldgate.NewClient(cfg.OldGate.Timeout.Duration, oldgate.AuthConfig{})
	res := resolver.New(cfg, st, newClient)
	w := worker.New(cfg, st, res, newClient, oldClient, notifier, nil)
	api := httpapi.New(cfg, st, nil)
	gwSrv := httptest.NewServer(api.Handler())
	defer gwSrv.Close()

	sendMirrored := func(reqID, cookie, problemID string) int {
		form := url.Values{
			"problem_id": {problemID},
			"_compiler":  {"G++"},
			"src":        {"int main(){return 0;}"},
		}
		req, _ := http.NewRequest(http.MethodPost, gwSrv.URL+"/mirror/tester/?page=submit&action=submit", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Cookie", cookie)
		req.Header.Set("X-Request-ID", reqID)
		req.Header.Set("X-Mirror-Secret", "sec")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("send mirrored: %v", err)
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}

	// 1. Expired session mirrored by Nginx -> cleanly marked ignored.
	if code := sendMirrored("req-expired", "PHPSESSID=expired", "10"); code != http.StatusNoContent {
		t.Fatalf("expired mirror status = %d, want 204", code)
	}
	w.ProcessOnce(ctx)
	sum, _ := st.Summary(ctx, 10)
	if sum.Counts[store.StatusIgnored] != 1 {
		t.Fatalf("expected 1 ignored for expired session, got %+v", sum.Counts)
	}

	// 2. Valid mirrored submission for problem 10 ("A. Сумма двух чисел") while new Gate is down (503).
	if code := sendMirrored("req-1", "PHPSESSID=sess-ivanov", "10"); code != http.StatusNoContent {
		t.Fatalf("valid mirror status = %d, want 204", code)
	}
	w.ProcessOnce(ctx) // resolves session from oldGate (and caches it), then hits 503 on newGate.
	sum, _ = st.Summary(ctx, 10)
	if sum.Counts[store.StatusPending] != 1 {
		t.Fatalf("expected 1 pending after 503, got %+v", sum.Counts)
	}

	// 3. New Gate recovers -> delivered to UUID 3333... (matched by title "Сумма двух чисел" despite letter shift!).
	gateDown.Store(false)
	time.Sleep(30 * time.Millisecond)
	w.ProcessOnce(ctx)
	sum, _ = st.Summary(ctx, 10)
	if sum.Counts[store.StatusDelivered] != 1 {
		t.Fatalf("expected 1 delivered after recovery, got %+v", sum.Counts)
	}
	stateMu.Lock()
	if len(received) != 1 || received[0].ProblemID != "33333333-3333-3333-3333-333333333333" || received[0].UserID != "11111111-1111-1111-1111-111111111111" {
		t.Fatalf("unexpected delivered submission: %+v", received)
	}
	stateMu.Unlock()

	// 4. Problem 11 ("B. Сортировка") hits title conflict on letter B (new Gate has "Сумма двух чисел" at pos 2) ->
	//    must NOT blindly map to wrong problem; alerts Telegram with conflict!
	fetchesBefore := oldGateFetches.Load()
	if code := sendMirrored("req-2", "PHPSESSID=sess-ivanov", "11"); code != http.StatusNoContent {
		t.Fatalf("problem 11 mirror status = %d, want 204", code)
	}
	w.ProcessOnce(ctx)
	if oldGateFetches.Load() != fetchesBefore {
		t.Fatalf("expected session_cache hit (no extra oldGate GET), fetches went %d -> %d", fetchesBefore, oldGateFetches.Load())
	}
	sum, _ = st.Summary(ctx, 10)
	if sum.Counts[store.StatusNeedsMapping] != 1 {
		t.Fatalf("expected 1 needs_mapping on title conflict, got %+v", sum.Counts)
	}
	if !strings.Contains(notifier.last(), "title conflict") {
		t.Fatalf("expected title conflict alert, got: %s", notifier.last())
	}

	// 5. Add "Сортировка" to new Gate -> auto-resolves & delivers on next tick!
	stateMu.Lock()
	problems = append(problems, gateclient.ContestProblem{
		ProblemID: "44444444-4444-4444-4444-444444444444",
		Title:     "Сортировка",
		Position:  3,
	})
	stateMu.Unlock()
	time.Sleep(25 * time.Millisecond)
	w.ProcessOnce(ctx)
	sum, _ = st.Summary(ctx, 10)
	if sum.Counts[store.StatusDelivered] != 2 {
		t.Fatalf("expected 2 delivered after adding Сортировка, got %+v", sum.Counts)
	}

	// 6. Verify Telegram /status command works.
	bot := telegram.NewBot(telegram.New("", ""), st, nil)
	if reply := bot.HandleCommand(ctx, "/status"); !strings.Contains(reply, "delivered: 2") {
		t.Fatalf("unexpected /status reply: %s", reply)
	}
}
