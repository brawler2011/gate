package reconciler

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/brawler2011/gate/gateway/internal/config"
	"github.com/brawler2011/gate/gateway/internal/gateclient"
	"github.com/brawler2011/gate/gateway/internal/oldgate"
	"github.com/brawler2011/gate/gateway/internal/store"
	"github.com/brawler2011/gate/gateway/internal/telegram"
)

type NewGateReader interface {
	ListAllContestSubmissions(ctx context.Context, contestID string) ([]gateclient.SubmissionItem, error)
	GetContestScoreboard(ctx context.Context, contestID string) (*gateclient.ScoreboardResponse, error)
}

type OldGateReader interface {
	FetchMonitor(ctx context.Context, monitorURL, scoring string) ([]oldgate.MonitorRow, error)
	FetchSubmissions(ctx context.Context, submissionsURL string) ([]oldgate.Submission, error)
}

type Reconciler struct {
	cfg      *config.Config
	store    *store.Store
	newGate  NewGateReader
	oldGate  OldGateReader
	notifier telegram.Notifier
}

func New(cfg *config.Config, st *store.Store, newGate NewGateReader, oldGate OldGateReader, notifier telegram.Notifier) *Reconciler {
	return &Reconciler{
		cfg:      cfg,
		store:    st,
		newGate:  newGate,
		oldGate:  oldGate,
		notifier: notifier,
	}
}

func (r *Reconciler) Run(ctx context.Context) {
	for {
		if r.cfg.Reconciler.Enabled {
			r.RunOnce(ctx)
		}
		timer := time.NewTimer(r.cfg.Reconciler.Interval.Duration)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (r *Reconciler) RunOnce(ctx context.Context) {
	now := time.Now().UTC()
	for oldCID, cm := range r.cfg.Mappings.Contests {
		if ctx.Err() != nil {
			return
		}
		if cm.OldSubmissionsURL != "" {
			r.reconcileSubmissions(ctx, oldCID, cm, now)
		}
		if cm.OldMonitorURL != "" {
			r.reconcileScoreboard(ctx, oldCID, cm)
		}
	}
}

func (r *Reconciler) reconcileSubmissions(ctx context.Context, oldCID string, cm config.ContestMapping, now time.Time) {
	oldSubs, err := r.oldGate.FetchSubmissions(ctx, cm.OldSubmissionsURL)
	if err != nil {
		slog.WarnContext(ctx, "reconcile_fetch_old_submissions_failed", "old_contest_id", oldCID, "err", err)
		return
	}
	newSubs, err := r.newGate.ListAllContestSubmissions(ctx, cm.ContestID)
	if err != nil {
		slog.WarnContext(ctx, "reconcile_fetch_new_submissions_failed", "contest_id", cm.ContestID, "err", err)
		return
	}

	grace := r.cfg.Reconciler.GracePeriod.Duration

	// Skip while either side still has submissions actively judging or within grace_period.
	for _, s := range oldSubs {
		if !s.IsFinished() {
			return
		}
		if s.Timestamp > 0 && now.Sub(s.SubmittedAt()) < grace {
			return
		}
	}
	for _, s := range newSubs {
		if s.State == 1 {
			return
		}
		if !s.CreatedAt.IsZero() && now.Sub(s.CreatedAt) < grace {
			return
		}
	}

	type bucketKey struct {
		oldUserID    string
		oldProblemID string
	}
	oldBuckets := map[bucketKey][]string{}
	newBuckets := map[bucketKey][]string{}
	userLabels := map[string]string{}

	for _, s := range oldSubs {
		if s.UserID == "" || s.ProblemID == "" {
			continue
		}
		k := bucketKey{oldUserID: s.UserID, oldProblemID: s.ProblemID}
		oldBuckets[k] = append(oldBuckets[k], formatVerdict(normalizeOldVerdict(s.Verdict), s.Points, cm.Scoring == "kirov"))
		if s.UserName != "" {
			userLabels[s.UserID] = s.UserName
		}
	}

	for _, s := range newSubs {
		oldUID, displayName, okU := r.lookupUser(ctx, s.UserID)
		oldPID, okP := r.lookupProblem(ctx, oldCID, cm, s.ProblemID)
		if !okU || !okP {
			continue
		}
		k := bucketKey{oldUserID: oldUID, oldProblemID: oldPID}
		score := 0.0
		if s.Score != nil {
			score = *s.Score
		}
		newBuckets[k] = append(newBuckets[k], formatVerdict(gateclient.StateToVerdict(s.State), score, cm.Scoring == "kirov"))
		if _, exists := userLabels[oldUID]; !exists {
			if s.Username != "" {
				userLabels[oldUID] = s.Username
			} else if displayName != "" {
				userLabels[oldUID] = displayName
			}
		}
	}

	allKeys := map[bucketKey]struct{}{}
	for k := range oldBuckets {
		allKeys[k] = struct{}{}
	}
	for k := range newBuckets {
		allKeys[k] = struct{}{}
	}

	var diffs []string
	if len(oldSubs) != len(newSubs) {
		diffs = append(diffs, fmt.Sprintf("total submissions count: old=%d vs new=%d", len(oldSubs), len(newSubs)))
	}
	for k := range allKeys {
		oldV := append([]string(nil), oldBuckets[k]...)
		newV := append([]string(nil), newBuckets[k]...)
		sort.Strings(oldV)
		sort.Strings(newV)
		if strings.Join(oldV, ",") != strings.Join(newV, ",") {
			label := userLabels[k.oldUserID]
			if label == "" {
				label = "user#" + k.oldUserID
			}
			diffs = append(diffs, fmt.Sprintf("%s (old#%s) problem#%s: old=[%s] vs new=[%s]",
				label, k.oldUserID, k.oldProblemID, strings.Join(oldV, ", "), strings.Join(newV, ", ")))
		}
	}

	alertKey := "submissions:" + oldCID
	if len(diffs) == 0 {
		_ = r.store.ClearAlert(ctx, alertKey)
		return
	}
	sort.Strings(diffs)
	msg := fmt.Sprintf("[gateway] submission diffs in contest %s (%d diffs):\n- %s",
		oldCID, len(diffs), strings.Join(limitSlice(diffs, 15), "\n- "))
	r.sendDedupedAlert(ctx, alertKey, strings.Join(diffs, "\n"), msg)
}

func (r *Reconciler) reconcileScoreboard(ctx context.Context, oldCID string, cm config.ContestMapping) {
	scoring := cm.Scoring
	if scoring == "" {
		scoring = "acm"
	}
	oldRows, err := r.oldGate.FetchMonitor(ctx, cm.OldMonitorURL, scoring)
	if err != nil {
		slog.WarnContext(ctx, "reconcile_fetch_old_monitor_failed", "old_contest_id", oldCID, "err", err)
		return
	}
	newBoard, err := r.newGate.GetContestScoreboard(ctx, cm.ContestID)
	if err != nil {
		slog.WarnContext(ctx, "reconcile_fetch_new_scoreboard_failed", "contest_id", cm.ContestID, "err", err)
		return
	}

	// Skip scoreboard check if any new Gate participant still has pending attempts.
	for _, item := range newBoard.Items {
		for _, pr := range item.ProblemResults {
			if pr.PendingAttempts > 0 {
				return
			}
		}
	}

	// Index old rows by old_user_id and by normalized display name as fallback.
	oldByUID := make(map[string]oldgate.MonitorRow, len(oldRows))
	oldByName := make(map[string]oldgate.MonitorRow, len(oldRows))
	for _, row := range oldRows {
		if row.OldUserID != "" {
			oldByUID[row.OldUserID] = row
		}
		if row.UserName != "" {
			oldByName[strings.TrimSpace(row.UserName)] = row
		}
	}

	var diffs []string
	for _, item := range newBoard.Items {
		if item.Virtual {
			continue
		}
		oldUID, displayName, mapped := r.lookupUser(ctx, item.UserID)
		if !mapped {
			continue
		}
		oldRow, ok := oldByUID[oldUID]
		if !ok && displayName != "" {
			oldRow, ok = oldByName[strings.TrimSpace(displayName)]
		}
		if !ok {
			if item.ProblemsSolved > 0 || (item.Score != nil && *item.Score > 0) {
				diffs = append(diffs, fmt.Sprintf("user %s (old#%s): present in new scoreboard, missing in old", item.Username, oldUID))
			}
			continue
		}

		if scoring == "kirov" {
			newScore := 0.0
			if item.Score != nil {
				newScore = *item.Score
			}
			if math.Abs(oldRow.TotalScore-newScore) > 1e-6 {
				diffs = append(diffs, fmt.Sprintf("user %s (old#%s): score old=%.1f vs new=%.1f",
					item.Username, oldUID, oldRow.TotalScore, newScore))
			}
		} else if oldRow.Solved != int(item.ProblemsSolved) || oldRow.Penalty != item.TotalPenalty {
			diffs = append(diffs, fmt.Sprintf("user %s (old#%s): solved/penalty old=%d/%d vs new=%d/%d",
				item.Username, oldUID, oldRow.Solved, oldRow.Penalty, item.ProblemsSolved, item.TotalPenalty))
		}
	}

	alertKey := "scoreboard:" + oldCID
	if len(diffs) == 0 {
		_ = r.store.ClearAlert(ctx, alertKey)
		return
	}
	sort.Strings(diffs)
	msg := fmt.Sprintf("[gateway] scoreboard mismatch in contest %s (%d users differ):\n- %s",
		oldCID, len(diffs), strings.Join(limitSlice(diffs, 15), "\n- "))
	r.sendDedupedAlert(ctx, alertKey, strings.Join(diffs, "\n"), msg)
}

func (r *Reconciler) lookupUser(ctx context.Context, newUserID string) (oldUID, displayName string, ok bool) {
	if rec, found, err := r.store.GetUserMappingByNewID(ctx, newUserID); err == nil && found {
		return rec.OldUserID, rec.DisplayName, true
	}
	if oldID, um, found := r.cfg.Mappings.UserByNewID(newUserID); found {
		return oldID, um.Name, true
	}
	return "", "", false
}

func (r *Reconciler) lookupProblem(ctx context.Context, oldCID string, cm config.ContestMapping, newProblemID string) (string, bool) {
	if oldPID, found, err := r.store.GetProblemMappingByNewID(ctx, oldCID, newProblemID); err == nil && found {
		return oldPID, true
	}
	for oldPID, pm := range cm.Problems {
		if pm.ProblemID == newProblemID {
			return oldPID, true
		}
	}
	return "", false
}

func formatVerdict(verdict string, score float64, includePoints bool) string {
	if includePoints {
		return fmt.Sprintf("%s(%.1f)", verdict, score)
	}
	return verdict
}

func (r *Reconciler) sendDedupedAlert(ctx context.Context, alertKey, raw, message string) {
	sum := sha256.Sum256([]byte(raw))
	fp := hex.EncodeToString(sum[:])
	shouldSend, err := r.store.ShouldSendAlert(ctx, alertKey, fp)
	if err != nil {
		slog.ErrorContext(ctx, "reconcile_alert_dedup_failed", "key", alertKey, "err", err)
		return
	}
	if !shouldSend {
		return
	}
	slog.WarnContext(ctx, "reconcile_mismatch_detected", "key", alertKey, "message", message)
	if r.notifier != nil {
		if err := r.notifier.Notify(ctx, message); err != nil {
			slog.ErrorContext(ctx, "reconcile_telegram_notify_failed", "err", err)
		}
	}
}

func normalizeOldVerdict(v string) string {
	v = strings.ToUpper(strings.TrimSpace(v))
	switch v {
	case "AC", "OK":
		return "OK"
	case "TLE", "TL":
		return "TL"
	case "MLE", "ML":
		return "ML"
	case "RTE", "RE":
		return "RE"
	case "WA", "CE", "PE", "IE", "OL", "IL":
		return v
	default:
		return v
	}
}

func limitSlice(items []string, maxItems int) []string {
	if len(items) <= maxItems {
		return items
	}
	out := append([]string(nil), items[:maxItems]...)
	out = append(out, fmt.Sprintf("... and %d more", len(items)-maxItems))
	return out
}
