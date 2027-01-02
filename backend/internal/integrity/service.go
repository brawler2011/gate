// Package integrity manages contest analysis and the evidence available to contest managers.
package integrity

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/access"
	m "github.com/brawler2011/gate/backend/internal/access/model"
	"github.com/brawler2011/gate/backend/pkg"
)

type Settings struct {
	ContestFormat     string  `json:"contest_format"`
	PriorityMinScore  float64 `json:"priority_min_score"`
	PriorityMinSolved int32   `json:"priority_min_solved"`
}

type ReferenceInput struct {
	ProblemID                         uuid.UUID
	Label, SourceKind, Language, Code string
}

type Reference struct {
	ReferenceInput
	ID        uuid.UUID
	CreatedBy *uuid.UUID
	CreatedAt time.Time
}

type Run struct {
	Settings
	ID, ContestID         uuid.UUID
	Status                string
	Summary, Report       json.RawMessage
	ErrorMessage          *string
	CreatedBy             *uuid.UUID
	CreatedAt             time.Time
	StartedAt, FinishedAt *time.Time
}

type Submission struct {
	ID, UserID, ProblemID uuid.UUID
	Language, Verdict     string
	Score                 float64
	SubmittedAt           time.Time
	Code                  string
	CompilerOutput        string
	Blocked               bool
}

type RunDetail struct {
	Run         Run
	Submissions map[uuid.UUID]Submission
	References  map[uuid.UUID]Reference
}

type Reader interface {
	GetSettings(context.Context, uuid.UUID) (Settings, error)
	ListReferences(context.Context, uuid.UUID) ([]Reference, error)
	ListRuns(context.Context, uuid.UUID) ([]Run, error)
	GetRun(context.Context, uuid.UUID, uuid.UUID) (Run, error)
	ListSubmissions(context.Context, uuid.UUID, []uuid.UUID) ([]Submission, error)
}

type TxStore interface {
	access.Loader
	Commands
}

type Commands interface {
	GetSettings(context.Context, uuid.UUID) (Settings, error)
	UpdateSettings(context.Context, uuid.UUID, Settings) error
	CreateReference(context.Context, uuid.UUID, ReferenceInput, *uuid.UUID) (Reference, error)
	DeleteReference(context.Context, uuid.UUID, uuid.UUID) error
	StartRun(context.Context, uuid.UUID, Settings, *uuid.UUID) (Run, error)
}

type Service struct {
	Access       access.Loader
	Reads        Reader
	Transactions access.Transactions[TxStore]
	Enabled      bool
}

func (s *Service) GetSettings(ctx context.Context, id uuid.UUID) (Settings, error) {
	if _, err := access.Contest(ctx, s.Access, id, m.ContestManage); err != nil {
		return Settings{}, err
	}
	return s.Reads.GetSettings(ctx, id)
}

func (s *Service) UpdateSettings(ctx context.Context, id uuid.UUID, input Settings) error {
	return access.WithinContest(ctx, s.Transactions, id, m.ContestManage, func(tx TxStore, _ access.ContestAccess) error {
		if input.ContestFormat != "onsite" && input.ContestFormat != "online" || input.PriorityMinSolved < 0 || input.PriorityMinScore < 0 || math.IsNaN(input.PriorityMinScore) || math.IsInf(input.PriorityMinScore, 0) {
			return pkg.Wrap(pkg.ErrInvalid, nil, "invalid contest format or priority thresholds")
		}
		return tx.UpdateSettings(ctx, id, input)
	})
}

func (s *Service) ListReferences(ctx context.Context, id uuid.UUID) ([]Reference, error) {
	if _, err := access.Contest(ctx, s.Access, id, m.ContestManage); err != nil {
		return nil, err
	}
	return s.Reads.ListReferences(ctx, id)
}

func (s *Service) CreateReference(ctx context.Context, id uuid.UUID, input ReferenceInput) (Reference, error) {
	var ref Reference
	err := access.WithinContest(ctx, s.Transactions, id, m.ContestManage, func(tx TxStore, a access.ContestAccess) error {
		input.Label = strings.TrimSpace(input.Label)
		input.Language = strings.TrimSpace(input.Language)
		if input.Label == "" || input.Language == "" || strings.TrimSpace(input.Code) == "" {
			return pkg.Wrap(pkg.ErrRequired, nil, "reference label, language and code are required")
		}
		switch input.SourceKind {
		case "ai", "author", "template":
		default:
			return pkg.Wrap(pkg.ErrInvalid, nil, "invalid reference kind")
		}
		var err error
		ref, err = tx.CreateReference(ctx, id, input, a.Actor.UserID())
		return err
	})
	return ref, err
}

func (s *Service) DeleteReference(ctx context.Context, id, refID uuid.UUID) error {
	return access.WithinContest(ctx, s.Transactions, id, m.ContestManage, func(tx TxStore, _ access.ContestAccess) error {
		return tx.DeleteReference(ctx, id, refID)
	})
}

func (s *Service) ListRuns(ctx context.Context, id uuid.UUID) ([]Run, error) {
	if _, err := access.Contest(ctx, s.Access, id, m.ContestManage); err != nil {
		return nil, err
	}
	return s.Reads.ListRuns(ctx, id)
}

func (s *Service) StartRun(ctx context.Context, id uuid.UUID) (Run, error) {
	var run Run
	err := access.WithinContest(ctx, s.Transactions, id, m.ContestManage, func(tx TxStore, a access.ContestAccess) error {
		if !s.Enabled {
			return pkg.Wrap(pkg.ErrConflict, nil, disabledMessage)
		}
		settings, err := tx.GetSettings(ctx, id)
		if err != nil {
			return err
		}
		run, err = tx.StartRun(ctx, id, settings, a.Actor.UserID())
		return err
	})
	return run, err
}

func (s *Service) GetRun(ctx context.Context, id, runID uuid.UUID) (RunDetail, error) {
	if _, err := access.Contest(ctx, s.Access, id, m.ContestManage); err != nil {
		return RunDetail{}, err
	}
	run, err := s.Reads.GetRun(ctx, id, runID)
	if err != nil {
		return RunDetail{}, err
	}
	detail := RunDetail{Run: run, Submissions: make(map[uuid.UUID]Submission), References: make(map[uuid.UUID]Reference)}
	if len(run.Report) == 0 {
		return detail, nil
	}
	users, err := flaggedUsers(run.Report)
	if err != nil {
		return RunDetail{}, err
	}
	if len(users) > 0 {
		subs, err := s.Reads.ListSubmissions(ctx, id, users)
		if err != nil {
			return RunDetail{}, err
		}
		for _, sub := range subs {
			detail.Submissions[sub.ID] = sub
		}
	}
	refs, err := s.Reads.ListReferences(ctx, id)
	if err != nil {
		return RunDetail{}, err
	}
	for _, ref := range refs {
		detail.References[ref.ID] = ref
	}
	return detail, nil
}

func flaggedUsers(raw json.RawMessage) ([]uuid.UUID, error) {
	var evidence struct {
		Suspects []struct {
			UserID uuid.UUID `json:"user_id"`
		} `json:"suspects"`
		Pairs []struct {
			First     uuid.UUID `json:"user1_id"`
			Second    string    `json:"user2_id"`
			Reference bool      `json:"is_reference_match"`
		} `json:"pairs"`
	}
	if err := json.Unmarshal(raw, &evidence); err != nil {
		return nil, fmt.Errorf("read integrity evidence: %w", err)
	}
	users := make(map[uuid.UUID]struct{})
	for _, s := range evidence.Suspects {
		users[s.UserID] = struct{}{}
	}
	for _, p := range evidence.Pairs {
		users[p.First] = struct{}{}
		if !p.Reference {
			id, err := uuid.Parse(p.Second)
			if err != nil {
				return nil, fmt.Errorf("read pair user: %w", err)
			}
			users[id] = struct{}{}
		}
	}
	ids := make([]uuid.UUID, 0, len(users))
	for id := range users {
		ids = append(ids, id)
	}
	return ids, nil
}
