package integrity

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"uuid"

	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
)

type Client struct {
	URL            string
	HTTP           *http.Client
	ValidateReport func([]byte) error
}

type contestPayload struct {
	Settings
	ContestID    uuid.UUID          `json:"contest_id"`
	Duration     float64            `json:"duration_sec"`
	Start        float64            `json:"start_time"`
	Problems     []problemInput     `json:"problems"`
	Participants []participantInput `json:"participants"`
	Submissions  []submissionInput  `json:"submissions"`
}

type problemInput struct {
	ID    uuid.UUID `json:"id"`
	Code  string    `json:"code"`
	Title string    `json:"title"`
}

type participantInput struct {
	UserID      uuid.UUID `json:"user_id"`
	Login       string    `json:"login"`
	DisplayName string    `json:"display_name"`
	TotalScore  float64   `json:"total_score"`
	SolvedCount int32     `json:"solved_count"`
}

type submissionInput struct {
	ID             uuid.UUID  `json:"id"`
	UserID         string     `json:"user_id"`
	ProblemID      uuid.UUID  `json:"problem_id"`
	Language       string     `json:"language"`
	Verdict        string     `json:"verdict"`
	Score          float64    `json:"score"`
	SubmittedAt    float64    `json:"submitted_at"`
	Code           string     `json:"code"`
	CompilerOutput string     `json:"compiler_output,omitempty"`
	IsReference    bool       `json:"is_reference,omitempty"`
	ReferenceID    *uuid.UUID `json:"reference_id,omitempty"`
	ReferenceLabel string     `json:"reference_label,omitempty"`
	ReferenceKind  string     `json:"reference_kind,omitempty"`
}

func seconds(t time.Time) float64 { return float64(t.UnixMicro()) / 1e6 }

func payload(run Run, in Inputs) contestPayload {
	p := contestPayload{Settings: run.Settings, ContestID: run.ContestID,
		Problems: make([]problemInput, 0, len(in.Problems)), Participants: make([]participantInput, 0, len(in.Participants)),
		Submissions: make([]submissionInput, 0, len(in.Submissions)+len(in.References))}
	if start := in.Contest.StartTime; start != nil {
		p.Start = seconds(*start)
		if end := in.Contest.EndTime; end != nil {
			p.Duration = end.Sub(*start).Seconds()
		}
	}
	for _, problem := range in.Problems {
		p.Problems = append(p.Problems, problemInput{ID: problem.ProblemID, Code: contestsmodel.ProblemLetter(problem.Ordinal), Title: problem.Title})
	}
	for _, item := range in.Participants {
		u := participantInput{UserID: item.UserID, Login: item.Username, SolvedCount: item.ProblemsSolved}
		if item.DisplayName != nil {
			u.DisplayName = *item.DisplayName
		}
		if item.Score != nil {
			u.TotalScore = item.Score.Float64()
		}
		p.Participants = append(p.Participants, u)
	}
	for _, s := range in.Submissions {
		p.Submissions = append(p.Submissions, submissionInput{ID: s.ID, UserID: s.UserID.String(), ProblemID: s.ProblemID, Language: s.Language,
			Verdict: s.Verdict, Score: s.Score, SubmittedAt: seconds(s.SubmittedAt), Code: s.Code, CompilerOutput: s.CompilerOutput})
	}
	for _, r := range in.References {
		p.Submissions = append(p.Submissions, submissionInput{ID: r.ID, UserID: "ref:" + r.ID.String(), ProblemID: r.ProblemID, Language: r.Language,
			Verdict: "AC", Code: r.Code, IsReference: true, ReferenceID: &r.ID, ReferenceLabel: r.Label, ReferenceKind: r.SourceKind})
	}
	return p
}

const maxPayload = 128 << 20

var (
	errPayloadTooLarge = errors.New("integrity payload exceeds 128 MiB")
	errInvalidReport   = errors.New("invalid integrity report")
)

func (c *Client) analyze(ctx context.Context, p contestPayload) (Result, error) {
	data, err := json.Marshal(p)
	if err != nil {
		return Result{}, fmt.Errorf("encode integrity payload: %w", err)
	}
	if len(data) > maxPayload {
		return Result{}, errPayloadTooLarge
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.URL, "/")+"/analyze", bytes.NewReader(data))
	if err != nil {
		return Result{}, fmt.Errorf("create integrity request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return Result{}, fmt.Errorf("request integrity analysis: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Result{}, fmt.Errorf("integrity service returned HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxPayload+1))
	if err != nil {
		return Result{}, fmt.Errorf("read integrity report: %w", err)
	}
	if len(raw) > maxPayload {
		return Result{}, errInvalidReport
	}
	var report struct {
		ContestID     uuid.UUID       `json:"contest_id"`
		ContestFormat string          `json:"contest_format"`
		Summary       json.RawMessage `json:"summary"`
	}
	if err := json.Unmarshal(raw, &report); err != nil {
		return Result{}, fmt.Errorf("%w: %w", errInvalidReport, err)
	}
	if report.ContestID != p.ContestID || report.ContestFormat != p.ContestFormat || len(report.Summary) == 0 || report.Summary[0] != '{' {
		return Result{}, errInvalidReport
	}
	if err := c.ValidateReport(raw); err != nil {
		return Result{}, fmt.Errorf("%w: %w", errInvalidReport, err)
	}
	return Result{Summary: report.Summary, Report: raw}, nil
}
