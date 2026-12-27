package gateclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type APIError struct {
	StatusCode int
	Body       string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("gate API status %d: %s", e.StatusCode, e.Body)
}

func (e *APIError) Retryable() bool {
	return e.StatusCode == http.StatusTooManyRequests || e.StatusCode >= 500
}

type Client struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

func New(baseURL, apiKey string, timeout time.Duration) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		httpClient: &http.Client{
			Timeout: timeout,
		},
	}
}

type ImportSubmissionRequest struct {
	UserID         string     `json:"user_id"`
	ProblemID      string     `json:"problem_id"`
	Language       string     `json:"language"`
	Submission     string     `json:"submission"`
	CreatedAt      *time.Time `json:"created_at,omitempty"`
	IdempotencyKey string     `json:"-"`
}

type CreationResponse struct {
	ID string `json:"id"`
}

type SubmissionItem struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	Username  string    `json:"username"`
	ProblemID string    `json:"problem_id"`
	Language  string    `json:"language"`
	State     int32     `json:"state"`
	Score     *float64  `json:"score"`
	CreatedAt time.Time `json:"created_at"`
}

type ListSubmissionsResponse struct {
	Submissions []SubmissionItem `json:"submissions"`
	Pagination  struct {
		Page       int `json:"page"`
		PageSize   int `json:"page_size"`
		TotalItems int `json:"total_items"`
		TotalPages int `json:"total_pages"`
	} `json:"pagination"`
	TotalCount int `json:"total_count"`
}

type ScoreboardProblemResult struct {
	ProblemID       string   `json:"problem_id"`
	Solved          bool     `json:"solved"`
	FailedAttempts  int32    `json:"failed_attempts"`
	PendingAttempts int32    `json:"pending_attempts"`
	TimeMinutes     *int32   `json:"time_minutes"`
	Penalty         *int64   `json:"penalty"`
	Score           *float64 `json:"score"`
}

type ScoreboardItem struct {
	UserID         string                    `json:"user_id"`
	Username       string                    `json:"username"`
	DisplayName    string                    `json:"display_name"`
	ProblemsSolved int32                     `json:"problems_solved"`
	TotalPenalty   int64                     `json:"total_penalty"`
	Score          *float64                  `json:"score"`
	Rank           int32                     `json:"rank"`
	ProblemResults []ScoreboardProblemResult `json:"problem_results"`
	Virtual        bool                      `json:"virtual"`
}

type ScoreboardResponse struct {
	ContestID string           `json:"contest_id"`
	Ranking   string           `json:"ranking"`
	IsFrozen  bool             `json:"is_frozen"`
	Items     []ScoreboardItem `json:"items"`
}

type ContestProblem struct {
	ProblemID string `json:"problem_id"`
	Title     string `json:"title"`
	Ordinal   int    `json:"ordinal"`  // 1-based ordinal from /scoreboard (1=A, 2=B, ...)
	Position  int    `json:"position"` // fallback if position is used
}

func (p ContestProblem) Pos() int {
	if p.Ordinal > 0 {
		return p.Ordinal
	}
	return p.Position
}

type GetContestResponse struct {
	Problems []ContestProblem `json:"problems"`
}

type ContestMember struct {
	UserID      string `json:"user_id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
}

type ListContestMembersResponse struct {
	Members    []ContestMember `json:"members"`
	Pagination struct {
		Page       int `json:"page"`
		PageSize   int `json:"page_size"`
		TotalPages int `json:"total_pages"`
	} `json:"pagination"`
}

func (c *Client) ImportContestSubmission(ctx context.Context, contestID string, req ImportSubmissionRequest) (string, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return "", err
	}
	endpoint := fmt.Sprintf("%s/contests/%s/submissions", c.baseURL, url.PathEscape(contestID))
	var headers map[string]string
	if req.IdempotencyKey != "" {
		headers = map[string]string{"Idempotency-Key": req.IdempotencyKey}
	}
	var out CreationResponse
	if err := c.doJSON(ctx, http.MethodPost, endpoint, bytes.NewReader(body), headers, &out); err != nil {
		return "", err
	}
	if out.ID == "" {
		return "", fmt.Errorf("gate API returned empty submission id")
	}
	return out.ID, nil
}

func (c *Client) ListAllContestSubmissions(ctx context.Context, contestID string) ([]SubmissionItem, error) {
	var all []SubmissionItem
	page := 1
	for {
		endpoint := fmt.Sprintf("%s/contests/%s/submissions?page=%d&page_size=200", c.baseURL, url.PathEscape(contestID), page)
		var resp ListSubmissionsResponse
		if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, nil, &resp); err != nil {
			return nil, err
		}
		all = append(all, resp.Submissions...)
		if page >= resp.Pagination.TotalPages || len(resp.Submissions) == 0 {
			break
		}
		page++
	}
	return all, nil
}

func (c *Client) GetContestScoreboard(ctx context.Context, contestID string) (*ScoreboardResponse, error) {
	endpoint := fmt.Sprintf("%s/contests/%s/scoreboard?unfrozen=true", c.baseURL, url.PathEscape(contestID))
	var resp ScoreboardResponse
	if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, nil, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *Client) GetContestProblems(ctx context.Context, contestID string) ([]ContestProblem, error) {
	endpoint := fmt.Sprintf("%s/contests/%s/scoreboard?unfrozen=true", c.baseURL, url.PathEscape(contestID))
	var resp GetContestResponse
	if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, nil, &resp); err != nil {
		return nil, err
	}
	return resp.Problems, nil
}

func (c *Client) ListAllContestMembers(ctx context.Context, contestID string) ([]ContestMember, error) {
	seen := map[string]struct{}{}
	var all []ContestMember
	add := func(m ContestMember) {
		if m.UserID == "" {
			return
		}
		if _, ok := seen[m.UserID]; ok {
			return
		}
		seen[m.UserID] = struct{}{}
		all = append(all, m)
	}

	page := 1
	for {
		endpoint := fmt.Sprintf("%s/contests/%s/members?page=%d&page_size=200", c.baseURL, url.PathEscape(contestID), page)
		var resp ListContestMembersResponse
		if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, nil, &resp); err != nil {
			return nil, err
		}
		for _, m := range resp.Members {
			add(m)
		}
		if page >= resp.Pagination.TotalPages || len(resp.Members) == 0 {
			break
		}
		page++
	}

	// Also include members of teams attached to the contest (e.g. school classes).
	var teamsResp struct {
		Teams []struct {
			TeamID string `json:"team_id"`
		} `json:"teams"`
	}
	teamsEndpoint := fmt.Sprintf("%s/contests/%s/teams", c.baseURL, url.PathEscape(contestID))
	if err := c.doJSON(ctx, http.MethodGet, teamsEndpoint, nil, nil, &teamsResp); err == nil {
		for _, t := range teamsResp.Teams {
			tPage := 1
			for {
				mEndpoint := fmt.Sprintf("%s/teams/%s/members?page=%d&page_size=200", c.baseURL, url.PathEscape(t.TeamID), tPage)
				var tmResp ListContestMembersResponse
				if err := c.doJSON(ctx, http.MethodGet, mEndpoint, nil, nil, &tmResp); err != nil {
					break
				}
				for _, m := range tmResp.Members {
					add(m)
				}
				if tPage >= tmResp.Pagination.TotalPages || len(tmResp.Members) == 0 {
					break
				}
				tPage++
			}
		}
	}
	return all, nil
}

func (c *Client) doJSON(ctx context.Context, method, endpoint string, body io.Reader, extraHeaders map[string]string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return &APIError{StatusCode: resp.StatusCode, Body: strings.TrimSpace(string(raw))}
	}
	if dst == nil {
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(dst); err != nil {
		return fmt.Errorf("decode response from %s: %w", endpoint, err)
	}
	return nil
}

// StateToVerdict normalizes new Gate integer submission states to old Gate short verdicts.
func StateToVerdict(state int32) string {
	switch state {
	case 1:
		return "PENDING"
	case 101:
		return "CE"
	case 102:
		return "TL"
	case 103:
		return "ML"
	case 104:
		return "RE"
	case 105:
		return "PE"
	case 106:
		return "WA"
	case 107:
		return "IE"
	case 108:
		return "PARTIAL"
	case 109:
		return "OL"
	case 110:
		return "IL"
	case 200:
		return "OK"
	case 300:
		return "DQ"
	default:
		return fmt.Sprintf("STATE_%d", state)
	}
}
