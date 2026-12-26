package mcp

import (
	"cmp"
	"context"
	"net/url"
	"strings"
	"unicode/utf8"
	"uuid"

	cm "github.com/brawler2011/gate/backend/internal/contests/model"
	identity "github.com/brawler2011/gate/backend/internal/identity/model"
	org "github.com/brawler2011/gate/backend/internal/organizations/model"
	"github.com/brawler2011/gate/backend/internal/page"
	model "github.com/brawler2011/gate/backend/internal/problems/model"
	"github.com/brawler2011/gate/backend/internal/templates"
	"github.com/brawler2011/gate/backend/pkg/formats/spec"
	"github.com/brawler2011/gate/backend/pkg/statement"
	"github.com/brawler2011/gate/backend/pkg/syslib"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type pagination struct {
	Page int32 `json:"page,omitempty"`
	Size int32 `json:"page_size,omitempty" jsonschema:"1 to 100"`
}

type listInput struct {
	pagination
	Organization *uuid.UUID `json:"organization_id,omitempty"`
	Visibility   string     `json:"visibility,omitempty"`
}

func (s Services) catalog(server *sdk.Server) {
	tool(server, identity.APIKeyScopeProblemsRead, "get_workshop_capabilities", "List installed languages, templates, standard checkers, scoring options and quotas.", s.capabilities)
	tool(server, identity.APIKeyScopeProblemsRead, "list_problems", "Search visible problems by title, algorithm or statement. Use canonical tags from get_workshop_capabilities.", s.listProblems)
	tool(server, identity.APIKeyScopeProblemsRead, "get_problem_statement", "Read a search result's saved draft statement, limits and examples. Requires bank access to the problem. Public visibility or contest participation alone is insufficient. PDF-only statements return the asset name.", s.getStatement)
	tool(server, identity.APIKeyScopeOrganizationsRead, "list_organizations", "Find organization IDs and logins for problem and contest creation.", s.listOrganizations)
	tool(server, problemsWrite, "create_problem", "Create a problem from a template (default builtin:empty).", s.createProblem)
	tool(server, identity.APIKeyScopeContestsRead, "list_contests", "List visible contests and their logins.", s.listContests)
	tool(server, identity.APIKeyScopeContestsRead, "list_contest_problems", "List visible problems using the two logins from list_contests.", s.contestProblems)
	tool(server, identity.APIKeyScopeContestsWrite, "create_contest", "Create a private contest. Omit login to derive it from the title.", s.createContest)
	tool(server, identity.APIKeyScopeContestsWrite, "add_problem_to_contest", "Add a problem by ID. Omit package_id for the latest ready package.", s.addProblem)
}

func (s Services) capabilities(context.Context, struct{}) (result, error) {
	languages := []result{}
	for _, id := range s.Languages.Order {
		l := s.Languages.Langs[id]
		languages = append(languages, result{"id": id, "name": l.Name, "extensions": l.Extensions})
	}
	checkers := []result{}
	for _, c := range syslib.Checkers() {
		checkers = append(checkers, result{"name": c.Name, "description": c.Description})
	}
	var headers []string
	for _, f := range syslib.Files() {
		headers = append(headers, f.Name)
	}
	q := s.Quotas
	return result{"languages": languages, "statement_languages": statement.Languages, "standard_checkers": checkers, "system_files": headers,
		"templates": templates.ListBuiltinTemplates(), "problem_types": spec.ProblemTypes, "algorithm_tags": spec.Tags, "grading": spec.Gradings, "aggregations": spec.Aggregations, "feedback": spec.FeedbackPolicies, "verdicts": model.SolutionVerdicts,
		"limits": result{"request_bytes": s.RequestBytes, "file_bytes": int64(q.FileBytes), "text_bytes": int64(q.TextBytes), "files": q.Files, "tests": q.Tests, "groups": q.Groups, "components": q.Components, "generator_steps": model.MaxSteps}}, nil
}

func (s Services) listProblems(ctx context.Context, in struct {
	model.BankFilter
	Search string `json:"search,omitempty"`
	listInput
	IncludeShared bool  `json:"include_shared,omitempty"`
	IsTemplate    *bool `json:"is_template,omitempty"`
}) (result, error) {
	list, err := s.Problems.ListProblems(ctx, &model.ProblemsFilter{
		BankFilter: in.BankFilter, Search: in.Search,
		Page: in.Page, PageSize: in.Size, OrganizationID: in.Organization, Visibility: in.Visibility,
		IncludeShared: in.IncludeShared, IsTemplate: in.IsTemplate,
	})
	if err != nil {
		return nil, err
	}
	items := []result{}
	for _, p := range list.Problems {
		items = append(items, result{"problem_id": p.ID, "tags": p.Tags, "difficulty": p.Difficulty, "origin": p.Origin, "organization_id": p.OrganizationID, "organization_login": p.OrganizationLogin, "title": p.Title, "visibility": p.Visibility, "is_template": p.IsTemplate})
	}
	return result{"semantic": list.Semantic, "problems": items, "pagination": list.Pagination}, nil
}

func (s Services) listOrganizations(ctx context.Context, in pagination) (result, error) {
	p, n, err := page.Normalize(in.Page, in.Size, 50)
	if err != nil {
		return nil, err
	}
	list, err := s.Organizations.ListOrganizations(ctx, &org.OrganizationFilter{Page: p, PageSize: n})
	if err != nil {
		return nil, err
	}
	items := []result{}
	for _, o := range list.Organizations {
		items = append(items, result{"organization_id": o.ID, "login": o.Login, "name": o.Name})
	}
	return result{"organizations": items, "pagination": list.Pagination}, nil
}

func (s Services) webURL(ctx context.Context, orgID uuid.UUID, elems ...string) string {
	base := strings.TrimRight(s.AppBaseURL, "/")
	if base == "" || s.Organizations == nil {
		return ""
	}
	o, err := s.Organizations.GetOrganizationByID(ctx, orgID)
	if err != nil || o == nil || o.Login == "" {
		return ""
	}
	parts := make([]string, 0, len(elems)+1)
	parts = append(parts, url.PathEscape(o.Login))
	for _, elem := range elems {
		parts = append(parts, url.PathEscape(elem))
	}
	joined, err := url.JoinPath(base, parts...)
	if err != nil {
		return ""
	}
	return joined
}

func (s Services) createProblem(ctx context.Context, in struct {
	Organization uuid.UUID `json:"organization_id"`
	Title        string    `json:"title"`
	Template     string    `json:"template_id,omitempty"`
}) (result, error) {
	id, err := s.Drafts.CreateProblem(ctx, &model.CreateProblemInput{OrganizationID: in.Organization, Title: in.Title, TemplateID: cmp.Or(in.Template, "builtin:empty")})
	if err != nil {
		return nil, err
	}
	out := result{"problem_id": id}
	if link := s.webURL(ctx, in.Organization, "problems", id.String()); link != "" {
		out["url"] = link
	}
	return out, nil
}

func (s Services) listContests(ctx context.Context, in listInput) (result, error) {
	p, n, err := page.Normalize(in.Page, in.Size, 50)
	if err != nil {
		return nil, err
	}
	list, err := s.Contests.ListContests(ctx, cm.ListContestsFilter{Page: p, PageSize: n, OrganizationID: in.Organization, Visibility: in.Visibility})
	if err != nil {
		return nil, err
	}
	items := []result{}
	for _, c := range list.Contests {
		items = append(items, result{"contest_id": c.ID, "contest_login": c.Login, "title": c.Title, "organization_id": c.OrganizationID, "organization_login": c.OrganizationLogin, "visibility": c.Visibility, "start_time": c.StartTime, "end_time": c.EndTime})
	}
	return result{"contests": items, "pagination": list.Pagination}, nil
}

func (s Services) contestProblems(ctx context.Context, in struct {
	Organization string `json:"organization_login"`
	Contest      string `json:"contest_login"`
}) (result, error) {
	d, err := s.Details.GetContestDetails(ctx, in.Organization, in.Contest)
	if err != nil {
		return nil, err
	}
	items := []result{}
	for _, p := range d.Problems {
		items = append(items, result{"problem_id": p.ProblemID, "title": p.Title, "position": p.Ordinal, "status": p.Status, "max_score": p.MaxScore})
	}
	return result{"contest_id": d.Contest.ID, "problems": items}, nil
}

func (s Services) createContest(ctx context.Context, in struct {
	Organization uuid.UUID  `json:"organization_id"`
	Folder       *uuid.UUID `json:"folder_id,omitempty"`
	Title        string     `json:"title"`
	Login        string     `json:"login,omitempty"`
}) (result, error) {
	title := strings.TrimSpace(in.Title)
	if n := utf8.RuneCountInString(title); n < 3 || n > 64 {
		return nil, invalid("contest title must be 3 to 64 characters")
	}
	if in.Login != "" {
		if err := cm.ValidateLogin(in.Login); err != nil {
			return nil, err
		}
	}
	id, login, err := s.Contests.CreateContest(ctx, &cm.CreateContestInput{OrganizationID: in.Organization, FolderID: in.Folder, Title: title, Login: in.Login, Visibility: cm.ContestVisibilityPrivate})
	if err != nil {
		return nil, err
	}
	out := result{"contest_id": id, "contest_login": login}
	if link := s.webURL(ctx, in.Organization, login); link != "" {
		out["url"] = link
	}
	return out, nil
}

func (s Services) addProblem(ctx context.Context, in struct {
	Contest uuid.UUID `json:"contest_id"`
	Problem uuid.UUID `json:"problem_id"`
	Package uuid.UUID `json:"package_id,omitempty"`
}) (result, error) {
	err := s.Contests.CreateContestProblem(ctx, cm.ContestProblemCreation{ContestId: in.Contest, ProblemId: in.Problem, PackageId: in.Package})
	return result{"contest_id": in.Contest, "problem_id": in.Problem}, err
}
