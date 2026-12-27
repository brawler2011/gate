package resolver

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/brawler2011/gate/gateway/internal/config"
	"github.com/brawler2011/gate/gateway/internal/gateclient"
	"github.com/brawler2011/gate/gateway/internal/store"
)

type GateDirectory interface {
	GetContestProblems(ctx context.Context, contestID string) ([]gateclient.ContestProblem, error)
	ListAllContestMembers(ctx context.Context, contestID string) ([]gateclient.ContestMember, error)
}

type Resolved struct {
	ContestID string
	ProblemID string
	UserID    string
	Language  string
}

type MissingMappingError struct {
	Kind string // "contest", "problem", "user", "compiler"
	Key  string
	Hint string
}

func (e *MissingMappingError) Error() string {
	if e.Hint != "" {
		return fmt.Sprintf("missing %s mapping for %q (%s)", e.Kind, e.Key, e.Hint)
	}
	return fmt.Sprintf("missing %s mapping for %q", e.Kind, e.Key)
}

// Resolver maps legacy IDs to new Gate UUIDs using SQLite cache, optional config overrides,
// and safe automatic discovery via the new Gate API.
type Resolver struct {
	cfg   *config.Config
	store *store.Store
	gate  GateDirectory
}

func New(cfg *config.Config, st *store.Store, gate GateDirectory) *Resolver {
	return &Resolver{cfg: cfg, store: st, gate: gate}
}

func (r *Resolver) Resolve(ctx context.Context, ev store.SubmissionEvent) (Resolved, error) {
	contestKey, cm, ok := r.cfg.Mappings.LookupContest(ev.OldContestID)
	if !ok {
		return Resolved{}, &MissingMappingError{Kind: "contest", Key: ev.OldContestID}
	}

	lang, ok := r.cfg.Mappings.Compilers[ev.OldCompilerID]
	if !ok {
		return Resolved{}, &MissingMappingError{Kind: "compiler", Key: ev.OldCompilerID}
	}

	problemID, err := r.resolveProblem(ctx, contestKey, cm, ev)
	if err != nil {
		return Resolved{}, err
	}

	userID, err := r.resolveUser(ctx, cm, ev)
	if err != nil {
		return Resolved{}, err
	}

	return Resolved{
		ContestID: cm.ContestID,
		ProblemID: problemID,
		UserID:    userID,
		Language:  lang,
	}, nil
}

func (r *Resolver) resolveProblem(ctx context.Context, contestKey string, cm config.ContestMapping, ev store.SubmissionEvent) (string, error) {
	// 1. SQLite cache / manual override (e.g. via Telegram /map).
	if id, ok, err := r.store.GetProblemMapping(ctx, contestKey, ev.OldProblemID); err != nil {
		return "", err
	} else if ok {
		return id, nil
	}

	// 2. Optional static override in config.yaml.
	if pm, ok := cm.Problems[ev.OldProblemID]; ok && pm.ProblemID != "" {
		return pm.ProblemID, nil
	}

	// 3. Safe two-pass auto-discovery from new Gate contest problems:
	//    Pass 1: exact title match (safe even if problem ordering changed).
	//    Conflict check: if title was provided but did not match, refuse to guess by letter.
	//    Pass 2: fallback to letter only when title is absent.
	if r.gate != nil && (ev.ProblemTitle != "" || ev.ProblemLetter != "") {
		problems, err := r.gate.GetContestProblems(ctx, cm.ContestID)
		if err != nil {
			return "", fmt.Errorf("discover contest problems: %w", err)
		}

		wantTitle := strings.ToLower(strings.TrimSpace(ev.ProblemTitle))
		wantLetter := strings.ToUpper(strings.TrimSpace(ev.ProblemLetter))

		if wantTitle != "" {
			var titleMatches []gateclient.ContestProblem
			for _, p := range problems {
				if strings.ToLower(strings.TrimSpace(p.Title)) == wantTitle {
					titleMatches = append(titleMatches, p)
				}
			}
			if len(titleMatches) == 1 {
				p := titleMatches[0]
				letter := PositionToLetter(p.Pos())
				_ = r.store.SaveProblemMapping(ctx, contestKey, ev.OldProblemID, p.ProblemID, letter)
				slog.InfoContext(ctx, "problem_auto_mapped",
					"old_contest_id", contestKey,
					"old_problem_id", ev.OldProblemID,
					"match", "title",
					"letter", letter,
					"title", p.Title,
					"new_problem_id", p.ProblemID,
				)
				return p.ProblemID, nil
			}
			// Title did not uniquely match; check if a different problem sits at wantLetter to give a clear conflict hint.
			if wantLetter != "" {
				for _, p := range problems {
					if PositionToLetter(p.Pos()) == wantLetter {
						hint := fmt.Sprintf("title conflict on letter %s: old=%q vs new=%q; confirm with /map problem %s/%s %s",
							wantLetter, ev.ProblemTitle, p.Title, contestKey, ev.OldProblemID, p.ProblemID)
						return "", &MissingMappingError{Kind: "problem", Key: contestKey + "/" + ev.OldProblemID, Hint: hint}
					}
				}
			}
			hint := fmt.Sprintf("problem %q (letter %s) not found in new contest; add it in UI or /map problem %s/%s <uuid>",
				ev.ProblemTitle, ev.ProblemLetter, contestKey, ev.OldProblemID)
			return "", &MissingMappingError{Kind: "problem", Key: contestKey + "/" + ev.OldProblemID, Hint: hint}
		}

		// No title provided -> fallback to letter match.
		for _, p := range problems {
			letter := PositionToLetter(p.Pos())
			if wantLetter != "" && letter == wantLetter {
				_ = r.store.SaveProblemMapping(ctx, contestKey, ev.OldProblemID, p.ProblemID, letter)
				slog.InfoContext(ctx, "problem_auto_mapped",
					"old_contest_id", contestKey,
					"old_problem_id", ev.OldProblemID,
					"match", "letter",
					"letter", letter,
					"new_problem_id", p.ProblemID,
				)
				return p.ProblemID, nil
			}
		}
	}

	hint := fmt.Sprintf("problem %s/%s (letter %s) not found in new contest; add it in UI or /map problem %s/%s <uuid>",
		contestKey, ev.OldProblemID, ev.ProblemLetter, contestKey, ev.OldProblemID)
	return "", &MissingMappingError{Kind: "problem", Key: contestKey + "/" + ev.OldProblemID, Hint: hint}
}

func (r *Resolver) resolveUser(ctx context.Context, cm config.ContestMapping, ev store.SubmissionEvent) (string, error) {
	if rec, ok, err := r.store.GetUserMapping(ctx, ev.OldUserID); err != nil {
		return "", err
	} else if ok {
		return rec.NewUserID, nil
	}

	if um, ok := r.cfg.Mappings.Users[ev.OldUserID]; ok && um.UserID != "" {
		return um.UserID, nil
	}

	if r.gate != nil && (ev.OldUsername != "" || ev.OldUserName != "") {
		members, err := r.gate.ListAllContestMembers(ctx, cm.ContestID)
		if err != nil {
			return "", fmt.Errorf("discover contest members: %w", err)
		}
		wantUser := strings.ToLower(strings.TrimSpace(ev.OldUsername))
		wantName := strings.ToLower(strings.TrimSpace(ev.OldUserName))
		for _, m := range members {
			matchedUser := wantUser != "" && strings.ToLower(strings.TrimSpace(m.Username)) == wantUser
			matchedName := wantName != "" && strings.ToLower(strings.TrimSpace(m.DisplayName)) == wantName
			if matchedUser || matchedName {
				rec := store.UserMappingRecord{
					OldUserID:   ev.OldUserID,
					NewUserID:   m.UserID,
					Username:    m.Username,
					DisplayName: m.DisplayName,
				}
				_ = r.store.SaveUserMapping(ctx, rec)
				slog.InfoContext(ctx, "user_auto_mapped",
					"old_user_id", ev.OldUserID,
					"username", m.Username,
					"new_user_id", m.UserID,
				)
				return m.UserID, nil
			}
		}
	}

	hint := fmt.Sprintf("user %q (%q) not found in new contest; add participant in UI or /map user %s <uuid>",
		ev.OldUsername, ev.OldUserName, ev.OldUserID)
	return "", &MissingMappingError{Kind: "user", Key: ev.OldUserID, Hint: hint}
}

// PositionToLetter converts a 1-based contest problem position to A..Z, AA..ZZ.
func PositionToLetter(pos int) string {
	if pos <= 0 {
		return ""
	}
	var chars []byte
	for pos > 0 {
		pos--
		chars = append(chars, byte('A'+(pos%26)))
		pos /= 26
	}
	for i, j := 0, len(chars)-1; i < j; i, j = i+1, j-1 {
		chars[i], chars[j] = chars[j], chars[i]
	}
	return string(chars)
}
