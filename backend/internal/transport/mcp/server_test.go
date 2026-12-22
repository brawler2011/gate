package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	policy "github.com/brawler2011/gate/backend/internal/access"
	"github.com/brawler2011/gate/backend/internal/access/accesstest"
	access "github.com/brawler2011/gate/backend/internal/access/model"
	"github.com/brawler2011/gate/backend/internal/contests"
	cm "github.com/brawler2011/gate/backend/internal/contests/model"
	identity "github.com/brawler2011/gate/backend/internal/identity/model"
	"github.com/brawler2011/gate/backend/internal/problems"
	model "github.com/brawler2011/gate/backend/internal/problems/model"
	"github.com/brawler2011/gate/backend/internal/transport/middleware"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/brawler2011/gate/backend/pkg/sandbox"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"
)

type fixture struct {
	Drafts
	user     uuid.UUID
	draft    model.Draft
	buildID  uuid.UUID
	polls    int
	contest  cm.Contest
	problems []cm.ContestProblem
	asset    string
}

var quotas = model.DraftQuotas{FileBytes: 1 << 20, TextBytes: 2 << 20, Files: 10, Tests: 100, Groups: 20, Components: 10}

func (f *fixture) AuthenticateAPIKey(_ context.Context, token string) (identity.APIKey, access.User, error) {
	scopes := []identity.APIKeyScope{identity.APIKeyScopeProblemsRead}
	switch token {
	case "gate_org":
		key := identity.APIKey{ID: uuid.New(), OrganizationID: &f.contest.OrganizationID, Scopes: []identity.APIKeyScope{problemsWrite, identity.APIKeyScopeContestsWrite}}
		return key, key.OrganizationActor(), nil
	case "gate_read":
	case "gate_write_only":
		scopes = []identity.APIKeyScope{problemsWrite}
	case "gate_write":
		scopes = append(scopes, problemsWrite, identity.APIKeyScopeContestsRead, identity.APIKeyScopeContestsWrite)
	default:
		return identity.APIKey{}, access.User{}, pkg.ErrUnauthenticated
	}
	return identity.APIKey{Scopes: scopes}, access.User{Id: f.user, Role: access.UserRoleUser}, nil
}

func (f *fixture) ListProblems(ctx context.Context, filter *model.ProblemsFilter) (*model.ProblemsList, error) {
	if access.UserFromContext(ctx).Id != f.user {
		return nil, pkg.ErrForbidden
	}
	return &model.ProblemsList{Problems: []model.Problem{{ID: f.draft.ProblemID, Title: f.draft.Title, Visibility: filter.Visibility}}}, nil
}

func (f *fixture) DownloadObject(_ context.Context, id, oid uuid.UUID) (reader io.ReadCloser, sha256, contentType string, err error) {
	for _, a := range f.draft.Assets {
		if id == f.draft.ProblemID && a.ObjectID == oid {
			return io.NopCloser(strings.NewReader(f.asset)), "", "application/octet-stream", nil
		}
	}
	return nil, "", "", pkg.ErrNotFound
}

func (f *fixture) GetDraft(ctx context.Context, id uuid.UUID) (model.Draft, error) {
	if id != f.draft.ProblemID || access.UserFromContext(ctx).Id != f.user {
		return model.Draft{}, pkg.ErrForbidden
	}
	data, err := json.Marshal(f.draft)
	if err != nil {
		return model.Draft{}, fmt.Errorf("encode draft: %w", err)
	}
	var d model.Draft
	if err := json.Unmarshal(data, &d); err != nil {
		return model.Draft{}, fmt.Errorf("decode draft: %w", err)
	}
	return d, nil
}

func (f *fixture) SaveDraft(_ context.Context, id uuid.UUID, expected int64, d model.Draft) (model.Draft, error) {
	if id != f.draft.ProblemID || expected != f.draft.Revision {
		return model.Draft{}, pkg.ErrStaleRevision
	}
	if err := d.ComputeScores(); err != nil {
		return model.Draft{}, err
	}
	if err := d.Validate(quotas); err != nil {
		return model.Draft{}, err
	}
	d.Revision++
	f.draft = d
	return d, nil
}

func (f *fixture) Upload(ctx context.Context, id uuid.UUID, expected int64, c model.UploadChange, files map[string]io.Reader) (model.Draft, error) {
	d, err := f.GetDraft(ctx, id)
	if err != nil {
		return model.Draft{}, err
	}
	if c.AssetName != "" {
		data, err := io.ReadAll(files["asset"])
		if err != nil {
			return model.Draft{}, fmt.Errorf("read asset: %w", err)
		}
		f.asset = string(data)
		d.Assets = append(d.Assets, model.DraftAsset{Name: c.AssetName, ObjectID: uuid.New()})
		return f.SaveDraft(ctx, id, expected, d)
	}
	if c.Test == nil || files["input"] == nil {
		return model.Draft{}, pkg.ErrInvalid
	}
	c.Test.Input.ObjectID = new(uuid.New())
	d.Tests = append(d.Tests, *c.Test)
	return f.SaveDraft(ctx, id, expected, d)
}

func (f *fixture) RequestBuild(context.Context, uuid.UUID, int64) (uuid.UUID, error) {
	f.buildID = uuid.New()
	f.polls = 0
	return f.buildID, nil
}

func (f *fixture) GetBuild(_ context.Context, id, bid uuid.UUID) (model.ProblemBuildReport, error) {
	if bid != f.buildID || id != f.draft.ProblemID {
		return model.ProblemBuildReport{}, pkg.ErrNotFound
	}
	f.polls++
	b := model.ProblemBuildReport{ProblemBuildMetadata: model.ProblemBuildMetadata{ID: bid, ProblemID: id, State: "running"}}
	if f.polls > 1 {
		b.State = "failed"
		b.Diagnostic = json.RawMessage(`{"stage":"validate","test":4,"stderr":"` + strings.Repeat("ж", 8000) + `"}`)
	}
	return b, nil
}

func (f *fixture) CreateContest(_ context.Context, in *cm.CreateContestInput) (uuid.UUID, string, error) {
	f.contest = cm.Contest{ID: uuid.New(), Login: in.Login, OrganizationLogin: "org", Title: in.Title, Visibility: in.Visibility}
	return f.contest.ID, in.Login, nil
}

func (f *fixture) CreateContestProblem(_ context.Context, in cm.ContestProblemCreation) error {
	if in.ContestId != f.contest.ID {
		return pkg.ErrNotFound
	}
	f.problems = append(f.problems, cm.ContestProblem{ProblemID: in.ProblemId})
	return nil
}

func (f *fixture) ListContests(context.Context, cm.ListContestsFilter) (*cm.ContestsList, error) {
	return &cm.ContestsList{Contests: []cm.Contest{f.contest}}, nil
}

func (f *fixture) GetContestDetails(_ context.Context, org, login string) (*contests.ContestDetails, error) {
	if org != f.contest.OrganizationLogin || login != f.contest.Login {
		return nil, pkg.ErrNotFound
	}
	return &contests.ContestDetails{Contest: f.contest, Problems: f.problems}, nil
}

type bearer string

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(b))
	res, err := http.DefaultTransport.RoundTrip(r)
	if err != nil {
		return nil, fmt.Errorf("request: %w", err)
	}
	return res, nil
}

func endpoint(t *testing.T) (string, uuid.UUID) {
	t.Helper()
	id := uuid.New()
	f := &fixture{user: uuid.New(), draft: model.Draft{ProblemID: id, Revision: 1, Type: "standard", Grading: "pass-fail", Title: "Original", TimeLimitMs: new(1000), MemoryLimitMb: 256}}
	f.draft.Normalize()
	h := NewHandler(Services{Drafts: f, Problems: f, Contests: f, Details: f, Quotas: quotas, RequestBytes: 2 << 20, Languages: &sandbox.Config{Order: []string{"cpp"}, Langs: map[string]sandbox.Language{"cpp": {Extensions: []string{"cpp"}}}}})
	mux := http.NewServeMux()
	mux.Handle("/mcp", middleware.APIKeyOnly(f, middleware.ResponseErrorHandler(slog.Default()), h))
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return ts.URL + "/mcp", id
}

func connect(t *testing.T, url, key string, opts *sdk.ClientOptions) *sdk.ClientSession {
	t.Helper()
	client := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, opts)
	cs, err := client.Connect(t.Context(), &sdk.StreamableClientTransport{Endpoint: url, HTTPClient: &http.Client{Transport: bearer(key)}}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func call(t *testing.T, c *sdk.ClientSession, name string, args result) result {
	t.Helper()
	params := &sdk.CallToolParams{Name: name, Arguments: args}
	if name == "build_problem" {
		params.SetProgressToken("build-progress")
	}
	res, err := c.CallTool(t.Context(), params)
	require.NoError(t, err)
	require.False(t, res.IsError, "%v", res.Content[0].(*sdk.TextContent).Text)
	return res.StructuredContent.(map[string]any)
}

func denied(t *testing.T, c *sdk.ClientSession, name string, args result, want string) {
	t.Helper()
	res, err := c.CallTool(t.Context(), &sdk.CallToolParams{Name: name, Arguments: args})
	require.NoError(t, err)
	require.True(t, res.IsError)
	require.Contains(t, res.Content[0].(*sdk.TextContent).Text, want)
}

func TestAuthenticationAndScopes(t *testing.T) {
	url, id := endpoint(t)
	for _, header := range []string{"", "Basic gate_read", "Bearer gate_invalid", "Bearer invalid"} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, url, http.NoBody)
		require.NoError(t, err)
		req.AddCookie(&http.Cookie{Name: "session_id", Value: uuid.New().String()})
		req.Header.Set("Authorization", header)
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		res.Body.Close()
		require.Equal(t, http.StatusUnauthorized, res.StatusCode)
	}
	c := connect(t, url, "gate_read", nil)
	caps := call(t, c, "get_workshop_capabilities", result{})
	require.NotEmpty(t, caps["standard_checkers"])
	list := call(t, c, "list_problems", result{"page_size": 10, "visibility": "private"})
	require.Equal(t, id.String(), list["problems"].([]any)[0].(map[string]any)["problem_id"])
	denied(t, c, "update_problem_meta", result{"problem_id": id, "title": "Denied"}, "problems:write")
	denied(t, c, "get_problem_draft", result{"problem_id": id}, "problems:write")
	denied(t, c, "list_contests", result{}, "contests:read")
	denied(t, c, "create_contest", result{"organization_id": id, "title": "Denied"}, "contests:write")
}

func TestOrganizationKeyCannotCreate(t *testing.T) {
	url, id := endpoint(t)
	c := connect(t, url, "gate_org", nil)
	for _, tool := range []string{"create_problem", "create_contest"} {
		denied(t, c, tool, result{"organization_id": id, "title": "Denied"}, "personal API key")
	}
}

func TestWorkshop(t *testing.T) {
	url, id := endpoint(t)
	c := connect(t, url, "gate_write", nil)
	call(t, c, "upsert_statement", result{"problem_id": id, "language": "en", "legend": "Keep this", "notes": "Old"})
	call(t, c, "upsert_statement", result{"problem_id": id, "language": "en", "notes": "New"})
	denied(t, c, "update_problem_meta", result{"problem_id": id, "expected_revision": 2, "title": "Stale"}, "get_problem_draft")
	call(t, c, "update_problem_meta", result{"problem_id": id, "expected_revision": 3, "title": "Updated", "grading": "points", "tags": []string{"tree-dp"}, "difficulty": 1400, "origin": result{"name": "Example", "id": "01"}})
	meta := call(t, c, "get_problem_draft", result{"problem_id": id})
	require.Equal(t, []any{"tree-dp"}, meta["tags"])
	require.Equal(t, json.Number("1400"), meta["difficulty"])
	call(t, c, "set_checker", result{"problem_id": id, "standard": "wcmp"})
	call(t, c, "upsert_solution", result{"problem_id": id, "name": "ref.cpp", "language": "cpp", "role": "main", "source": strings.Repeat("a", 40000)})
	call(t, c, "upsert_solution", result{"problem_id": id, "name": "slow", "language": "cpp", "role": "tl", "source": "slow code"})
	call(t, c, "upsert_validator", result{"problem_id": id, "name": "validate.cpp", "language": "cpp", "source": "read input"})
	call(t, c, "set_library_file", result{"problem_id": id, "name": "testlib.h", "auto_update": true})
	call(t, c, "upsert_generator", result{"problem_id": id, "name": "gen.cpp", "language": "cpp", "source": "generate"})
	group := call(t, c, "update_testset", result{"problem_id": id, "group": result{"name": "small", "aggregate": "min"}})
	batch := call(t, c, "update_testset", result{"problem_id": id, "tests": []result{
		{"ordinal": 1, "input": "1\n", "sample": true},
		{"ordinal": 2, "group_id": group["group_id"], "points": 2.5, "steps": []result{{"generator": "gen", "args": []string{"42"}}}},
	}})
	require.Equal(t, json.Number("2"), batch["tests"])
	d := call(t, c, "get_problem_draft", result{"problem_id": id})
	require.Equal(t, "Updated", d["title"])
	require.Equal(t, "ref", d["main_solution"])
	require.Equal(t, []any{"TLE"}, d["solutions"].([]any)[1].(map[string]any)["verdicts"])
	require.Equal(t, json.Number("3.50"), d["max_score"])
	require.Len(t, d["tests"], 2)
	require.NotContains(t, d["solutions"].([]any)[0], "source")
	file := call(t, c, "get_problem_file", result{"problem_id": id, "kind": "statement", "language": "en"})
	require.Equal(t, "Keep this", file["text"])
	file = call(t, c, "get_problem_file", result{"problem_id": id, "kind": "solution", "name": "ref"})
	require.Equal(t, true, file["truncated"])
	require.Less(t, len(file["text"].(string)), 33000)
	denied(t, c, "get_problem_draft", result{"problem_id": uuid.New()}, "forbidden")
}

func TestAssetRoundTrip(t *testing.T) {
	url, id := endpoint(t)
	c := connect(t, url, "gate_write", nil)
	denied(t, c, "upload_problem_file", result{"problem_id": id, "name": "file.txt", "base64": "!!!"}, "invalid base64")
	call(t, c, "upload_problem_file", result{"problem_id": id, "name": "file.txt", "base64": "SGVsbG8K", "expected_revision": 1})
	file := call(t, c, "get_problem_file", result{"problem_id": id, "kind": "asset", "name": "file.txt"})
	require.Equal(t, "Hello\n", file["text"])
}

func TestBuild(t *testing.T) {
	url, id := endpoint(t)
	progress := make(chan any, 8)
	c := connect(t, url, "gate_write", &sdk.ClientOptions{ProgressNotificationHandler: func(_ context.Context, r *sdk.ProgressNotificationClientRequest) { progress <- r.Params.ProgressToken }})
	async := call(t, c, "build_problem", result{"problem_id": id, "wait": false})
	require.Equal(t, "queued", async["status"])
	ref := result{"problem_id": id, "build_id": async["build_id"]}
	require.Equal(t, "running", call(t, c, "get_build_status", ref)["status"])
	require.Equal(t, "failed", call(t, c, "get_build_diagnostics", ref)["status"])
	done := call(t, c, "build_problem", result{"problem_id": id})
	require.Equal(t, "failed", done["status"])
	failure := done["diagnostic"].(map[string]any)
	require.Equal(t, "validate", failure["stage"])
	require.Less(t, len(failure["stderr"].(string)), 4096)
	require.Equal(t, true, failure["truncated"])
	select {
	case token := <-progress:
		require.Equal(t, "build-progress", token)
	case <-time.After(time.Second):
		t.Fatal("missing progress notification")
	}
	timed := call(t, c, "build_problem", result{"problem_id": id, "timeout_seconds": 1})
	require.Equal(t, "running", timed["status"])
	require.NotEmpty(t, timed["build_id"])
}

func TestContestAndGuidance(t *testing.T) {
	url, id := endpoint(t)
	c := connect(t, url, "gate_write", nil)
	created := call(t, c, "create_contest", result{"organization_id": uuid.New(), "title": "Round one", "login": "round"})
	call(t, c, "add_problem_to_contest", result{"contest_id": created["contest_id"], "problem_id": id})
	contests := call(t, c, "list_contests", result{})["contests"].([]any)
	contest := contests[0].(map[string]any)
	list := call(t, c, "list_contest_problems", result{"organization_login": contest["organization_login"], "contest_login": contest["contest_login"]})
	require.Equal(t, id.String(), list["problems"].([]any)[0].(map[string]any)["problem_id"])
	guide, err := c.ReadResource(t.Context(), &sdk.ReadResourceParams{URI: guideURI})
	require.NoError(t, err)
	require.Contains(t, guide.Contents[0].Text, "testlib.h")
	prompt, err := c.GetPrompt(t.Context(), &sdk.GetPromptParams{Name: "create_problem_from_idea", Arguments: map[string]string{"idea": "sum two integers"}})
	require.NoError(t, err)
	require.Contains(t, prompt.Messages[0].Content.(*sdk.TextContent).Text, "sum two integers")
}

type statementRepo struct {
	problems.DraftRepository
	draft model.Draft
}

func (r statementRepo) GetProblemById(_ context.Context, id uuid.UUID) (model.Problem, error) {
	return model.Problem{ID: id}, nil
}

func (r statementRepo) GetDraft(_ context.Context, _ uuid.UUID) (model.Draft, error) {
	return r.draft, nil
}

func TestGetProblemStatement(t *testing.T) {
	id, public, private, user := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	loader := accesstest.Loader{Problems: map[uuid.UUID]policy.ProblemFacts{
		id: {ID: id}, public: {ID: public, Public: true}, private: {ID: private},
	}}
	loader.Grant(id, user, "viewer")
	repo := statementRepo{draft: model.Draft{ProblemID: id, Title: "Sum", TimeLimitMs: new(1000), MemoryLimitMb: 256, DraftContent: model.DraftContent{
		Statements: []model.DraftStatement{{Language: "en", Legend: "Add", Tutorial: "secret"}, {Language: "ru", Title: "Сумма", Legend: "Сложите", Input: "Два числа", Output: "Число"}},
		Tests:      []model.DraftTest{{Sample: true, StatementInput: new("1 2"), StatementOutput: new("3")}, {StatementInput: new("secret")}, {Sample: true}},
	}}}
	uc := &problems.DraftUseCase{Access: loader, Problems: repo, Repo: repo}
	h := NewHandler(Services{Drafts: uc})
	ts := httptest.NewServer(middleware.APIKeyOnly(&fixture{user: user}, middleware.ResponseErrorHandler(slog.Default()), h))
	defer ts.Close()
	c := connect(t, ts.URL, "gate_read", nil)
	const toolName = "get_problem_statement"
	denied(t, connect(t, ts.URL, "gate_write_only", nil), toolName, result{"problem_id": id}, "problems:read")
	denied(t, c, toolName, result{"problem_id": public}, "forbidden")
	denied(t, c, toolName, result{"problem_id": private}, "not_found")
	denied(t, c, toolName, result{"problem_id": id, "language": "fr"}, "en ru")
	first := call(t, c, toolName, result{"problem_id": id})
	require.Equal(t, "Sum", first["title"])
	require.Equal(t, "Add", first["legend"])
	require.NotContains(t, first, "tutorial")
	require.NotContains(t, first, "tests")
	require.Equal(t, []any{map[string]any{"input": "1 2", "output": "3"}}, first["samples"])
	require.Equal(t, json.Number("1"), first["pending_samples"])
	ru := call(t, c, toolName, result{"problem_id": id, "language": "ru"})
	require.Equal(t, "Сложите", ru["legend"])
	require.Equal(t, "Два числа", ru["input"])
	require.Equal(t, "Число", ru["output"])
	require.Equal(t, json.Number("1000"), ru["time_limit_ms"])
}
