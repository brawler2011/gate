package worker

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/brawler2011/gate/gateway/internal/config"
	"github.com/brawler2011/gate/gateway/internal/gateclient"
	"github.com/brawler2011/gate/gateway/internal/oldgate"
	"github.com/brawler2011/gate/gateway/internal/resolver"
	"github.com/brawler2011/gate/gateway/internal/store"
	"github.com/brawler2011/gate/gateway/internal/telegram"
)

type GateSubmitter interface {
	ImportContestSubmission(ctx context.Context, contestID string, req gateclient.ImportSubmissionRequest) (string, error)
}

type OldGateSessionReader interface {
	FetchSubmitPage(ctx context.Context, baseURL, submitPath, cookie string) (*oldgate.SubmitPageInfo, error)
}

type Worker struct {
	cfg      *config.Config
	store    *store.Store
	resolver *resolver.Resolver
	gate     GateSubmitter
	oldGate  OldGateSessionReader
	notifier telegram.Notifier
	wakeCh   <-chan struct{}
}

func New(cfg *config.Config, st *store.Store, res *resolver.Resolver, gate GateSubmitter, oldGate OldGateSessionReader, notifier telegram.Notifier, wakeCh <-chan struct{}) *Worker {
	return &Worker{
		cfg:      cfg,
		store:    st,
		resolver: res,
		gate:     gate,
		oldGate:  oldGate,
		notifier: notifier,
		wakeCh:   wakeCh,
	}
}

func (w *Worker) Run(ctx context.Context) {
	for {
		w.ProcessOnce(ctx)
		timer := time.NewTimer(w.cfg.Worker.PollInterval.Duration)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-w.wakeCh:
			timer.Stop()
		case <-timer.C:
		}
	}
}

func (w *Worker) ProcessOnce(ctx context.Context) int {
	events, err := w.store.ListDue(ctx, time.Now().UTC(), w.cfg.Worker.BatchSize)
	if err != nil {
		slog.ErrorContext(ctx, "worker_list_due_failed", "err", err)
		return 0
	}
	for _, ev := range events {
		if ctx.Err() != nil {
			break
		}
		w.deliver(ctx, ev)
	}
	return len(events)
}

func (w *Worker) deliver(ctx context.Context, rec store.EventRecord) {
	// Step 1: If this is a raw reverse-proxy mirrored POST, resolve student/contest/problem metadata
	// via the mirrored Cookie (cached in SQLite) and wipe the raw Cookie from the stored event.
	if rec.Payload.CookieHeader != "" {
		ev, ignoreReason, err := w.enrichFromSession(ctx, rec.Payload)
		if err != nil {
			w.scheduleTransientRetry(ctx, rec, err)
			return
		}
		ev.CookieHeader = ""
		if updErr := w.store.UpdatePayload(ctx, rec.ID, ev); updErr != nil {
			slog.ErrorContext(ctx, "update_payload_failed", "event_id", rec.ID, "err", updErr)
		}
		rec.Payload = ev
		rec.OldContestID = ev.OldContestID

		if ignoreReason != "" {
			slog.InfoContext(ctx, "mirrored_request_ignored",
				"event_id", rec.ID,
				"request_id", rec.OldSubmissionID,
				"reason", ignoreReason,
			)
			_ = w.store.MarkTerminal(ctx, rec.ID, store.StatusIgnored, ignoreReason)
			return
		}
	}

	// Ignore contests not in the mirror allowlist.
	if _, _, ok := w.cfg.Mappings.LookupContest(rec.Payload.OldContestID); !ok {
		reason := fmt.Sprintf("contest %q not in allowlist", rec.Payload.OldContestID)
		slog.InfoContext(ctx, "mirrored_request_ignored", "event_id", rec.ID, "reason", reason)
		_ = w.store.MarkTerminal(ctx, rec.ID, store.StatusIgnored, reason)
		return
	}

	// Step 2: Resolve old IDs to new Gate UUIDs.
	resolved, err := w.resolver.Resolve(ctx, rec.Payload)
	if err != nil {
		var miss *resolver.MissingMappingError
		if errors.As(err, &miss) {
			nextRetry := time.Now().UTC().Add(w.cfg.Worker.MappingRetryInterval.Duration)
			slog.WarnContext(ctx, "delivery_missing_mapping",
				"event_id", rec.ID,
				"old_submission_id", rec.OldSubmissionID,
				"retry_in", w.cfg.Worker.MappingRetryInterval.String(),
				"err", err,
			)
			if schedErr := w.store.ScheduleRetry(ctx, rec.ID, store.StatusNeedsMapping, nextRetry, err.Error()); schedErr != nil {
				slog.ErrorContext(ctx, "schedule_needs_mapping_failed", "event_id", rec.ID, "err", schedErr)
			}
			alertKey := "missing_mapping:" + miss.Kind + ":" + miss.Key
			w.alertDeduped(ctx, alertKey, miss.Error(),
				fmt.Sprintf("[gateway] %s\nWaiting automatically (re-checking every %s).", miss.Error(), w.cfg.Worker.MappingRetryInterval.Duration))
			return
		}
		w.scheduleTransientRetry(ctx, rec, err)
		return
	}

	// Step 3: Import into new Gate preserving the original submission timestamp.
	submittedAt := rec.Payload.SubmittedAt
	newID, err := w.gate.ImportContestSubmission(ctx, resolved.ContestID, gateclient.ImportSubmissionRequest{
		UserID:         resolved.UserID,
		ProblemID:      resolved.ProblemID,
		Language:       resolved.Language,
		Submission:     rec.Payload.Source,
		CreatedAt:      &submittedAt,
		IdempotencyKey: rec.OldSubmissionID,
	})
	if err == nil {
		if markErr := w.store.MarkDelivered(ctx, rec.ID, newID); markErr != nil {
			slog.ErrorContext(ctx, "mark_delivered_failed", "event_id", rec.ID, "new_submission_id", newID, "err", markErr)
			return
		}
		contestKey, _, _ := w.cfg.Mappings.LookupContest(rec.Payload.OldContestID)
		_ = w.store.ClearAlert(ctx, "missing_mapping:problem:"+contestKey+"/"+rec.Payload.OldProblemID)
		_ = w.store.ClearAlert(ctx, "missing_mapping:user:"+rec.Payload.OldUserID)
		slog.InfoContext(ctx, "submission_delivered",
			"event_id", rec.ID,
			"old_submission_id", rec.OldSubmissionID,
			"new_submission_id", newID,
			"attempts", rec.Attempts+1,
		)
		return
	}

	var apiErr *gateclient.APIError
	if errors.As(err, &apiErr) && !apiErr.Retryable() {
		slog.ErrorContext(ctx, "delivery_permanent_failure",
			"event_id", rec.ID,
			"old_submission_id", rec.OldSubmissionID,
			"status", apiErr.StatusCode,
			"body", apiErr.Body,
		)
		if markErr := w.store.MarkTerminal(ctx, rec.ID, store.StatusFailed, err.Error()); markErr != nil {
			slog.ErrorContext(ctx, "mark_failed_error", "event_id", rec.ID, "err", markErr)
		}
		w.alert(ctx, fmt.Sprintf("[gateway] permanent delivery error for %s (contest %s): %s",
			rec.OldSubmissionID, rec.OldContestID, err.Error()))
		return
	}

	w.scheduleTransientRetry(ctx, rec, err)
}

func (w *Worker) enrichFromSession(ctx context.Context, ev store.SubmissionEvent) (store.SubmissionEvent, string, error) {
	if w.oldGate == nil || w.cfg.OldGate.BaseURL == "" {
		return ev, "", fmt.Errorf("old_gate.base_url is not configured for session resolution")
	}

	sessionKey := hashSessionCookie(ev.CookieHeader, w.cfg.OldGate.SessionCookieName)
	now := time.Now().UTC()

	var info *oldgate.SubmitPageInfo
	if cached, ok, err := w.store.GetSessionCache(ctx, sessionKey, now); err == nil && ok {
		problems := map[string]oldgate.ProblemOption{}
		_ = json.Unmarshal([]byte(cached.ProblemsJSON), &problems)
		// If the submitted problem_id isn't in the cached problem list (e.g. a new problem was added),
		// fall through to refresh from old Gate.
		if _, hasProb := problems[ev.OldProblemID]; hasProb {
			info = &oldgate.SubmitPageInfo{
				OldUserID:    cached.OldUserID,
				Username:     cached.Username,
				DisplayName:  cached.DisplayName,
				OldContestID: cached.OldContestID,
				Problems:     problems,
			}
		}
	}

	if info == nil {
		fetched, err := w.oldGate.FetchSubmitPage(ctx, w.cfg.OldGate.BaseURL, w.cfg.OldGate.SubmitPath, ev.CookieHeader)
		if errors.Is(err, oldgate.ErrSessionInvalid) {
			return ev, "unauthenticated session or closed contest", nil
		}
		if err != nil {
			return ev, "", err
		}
		info = fetched
		problemsJSON, _ := json.Marshal(info.Problems)
		_ = w.store.SaveSessionCache(ctx, store.SessionCacheRecord{
			SessionKey:   sessionKey,
			OldUserID:    info.OldUserID,
			Username:     info.Username,
			DisplayName:  info.DisplayName,
			OldContestID: info.OldContestID,
			ProblemsJSON: string(problemsJSON),
			ExpiresAt:    now.Add(w.cfg.OldGate.SessionCacheTTL.Duration),
		})
	}

	if ev.OldContestID == "" {
		ev.OldContestID = info.OldContestID
	}
	if ev.OldUserID == "" {
		ev.OldUserID = info.OldUserID
	}
	if ev.OldUsername == "" {
		ev.OldUsername = info.Username
	}
	if ev.OldUserName == "" {
		ev.OldUserName = info.DisplayName
	}
	if opt, ok := info.Problems[ev.OldProblemID]; ok {
		ev.ProblemLetter = opt.Letter
		ev.ProblemTitle = opt.Title
	}
	if ev.OldUserID == "" && ev.OldUsername == "" && ev.OldUserName == "" {
		return ev, "could not identify user from old gate session page", nil
	}
	return ev, "", nil
}

func hashSessionCookie(cookieHeader, cookieName string) string {
	val := extractCookieValue(cookieHeader, cookieName)
	if val == "" {
		val = cookieHeader
	}
	sum := sha256.Sum256([]byte(val))
	return hex.EncodeToString(sum[:])
}

func extractCookieValue(cookieHeader, name string) string {
	hdr := http.Header{"Cookie": {cookieHeader}}
	req := &http.Request{Header: hdr}
	c, err := req.Cookie(name)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(c.Value)
}

func (w *Worker) scheduleTransientRetry(ctx context.Context, rec store.EventRecord, err error) {
	delay := computeBackoff(rec.Attempts, w.cfg.Worker.InitialBackoff.Duration, w.cfg.Worker.MaxBackoff.Duration)
	nextRetry := time.Now().UTC().Add(delay)
	slog.WarnContext(ctx, "delivery_retry_scheduled",
		"event_id", rec.ID,
		"old_submission_id", rec.OldSubmissionID,
		"attempt", rec.Attempts+1,
		"retry_in", delay.String(),
		"err", err,
	)
	if schedErr := w.store.ScheduleRetry(ctx, rec.ID, store.StatusPending, nextRetry, err.Error()); schedErr != nil {
		slog.ErrorContext(ctx, "schedule_retry_failed", "event_id", rec.ID, "err", schedErr)
	}
	if rec.Attempts == 0 || (rec.Attempts+1)%5 == 0 {
		w.alert(ctx, fmt.Sprintf("[gateway] transient delivery failure (attempt %d, retry in %s) for %s: %s",
			rec.Attempts+1, delay, rec.OldSubmissionID, err.Error()))
	}
}

func computeBackoff(attempts int, initial, maxDelay time.Duration) time.Duration {
	if attempts < 0 {
		attempts = 0
	}
	mult := math.Pow(2, float64(min(attempts, 16)))
	delay := time.Duration(float64(initial) * mult)
	if delay > maxDelay || delay <= 0 {
		return maxDelay
	}
	return delay
}

func (w *Worker) alertDeduped(ctx context.Context, key, fingerprint, msg string) {
	shouldSend, err := w.store.ShouldSendAlert(ctx, key, fingerprint)
	if err != nil || !shouldSend {
		return
	}
	w.alert(ctx, msg)
}

func (w *Worker) alert(ctx context.Context, msg string) {
	if w.notifier == nil {
		return
	}
	if err := w.notifier.Notify(ctx, msg); err != nil {
		slog.ErrorContext(ctx, "telegram_notify_failed", "err", err)
	}
}
