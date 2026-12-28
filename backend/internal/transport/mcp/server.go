// Package mcp exposes Gate's workshop and contest use cases over Streamable HTTP.
package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"time"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/contests"
	cm "github.com/brawler2011/gate/backend/internal/contests/model"
	identity "github.com/brawler2011/gate/backend/internal/identity/model"
	org "github.com/brawler2011/gate/backend/internal/organizations/model"
	model "github.com/brawler2011/gate/backend/internal/problems/model"
	"github.com/brawler2011/gate/backend/internal/transport/middleware"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/brawler2011/gate/backend/pkg/logging"
	"github.com/brawler2011/gate/backend/pkg/points"
	"github.com/brawler2011/gate/backend/pkg/sandbox"
	"github.com/google/jsonschema-go/jsonschema"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type Drafts interface {
	CreateProblem(context.Context, *model.CreateProblemInput) (uuid.UUID, error)
	GetStatement(context.Context, uuid.UUID, string) (model.SavedStatement, error)
	GetDraft(context.Context, uuid.UUID) (model.Draft, error)
	SaveDraft(context.Context, uuid.UUID, int64, model.Draft) (model.Draft, error)
	PreviewStatement(context.Context, uuid.UUID, model.DraftStatement) (model.StatementPreview, error)
	Upload(context.Context, uuid.UUID, int64, model.UploadChange, map[string]io.Reader) (model.Draft, error)
	DownloadObject(context.Context, uuid.UUID, uuid.UUID) (reader io.ReadCloser, sha256, contentType string, err error)
	RequestBuild(context.Context, uuid.UUID, int64) (uuid.UUID, error)
	GetBuild(context.Context, uuid.UUID, uuid.UUID) (model.ProblemBuildReport, error)
	CancelBuild(context.Context, uuid.UUID, uuid.UUID) error
}

type Services struct {
	Drafts   Drafts
	Problems interface {
		ListProblems(context.Context, *model.ProblemsFilter) (*model.ProblemsList, error)
	}
	Organizations interface {
		ListOrganizations(context.Context, *org.OrganizationFilter) (*org.OrganizationList, error)
		GetOrganizationByID(context.Context, uuid.UUID) (*org.Organization, error)
	}
	Contests interface {
		ListContests(context.Context, cm.ListContestsFilter) (*cm.ContestsList, error)
		CreateContest(context.Context, *cm.CreateContestInput) (uuid.UUID, string, error)
		CreateContestProblem(context.Context, cm.ContestProblemCreation) error
	}
	Details interface {
		GetContestDetails(context.Context, string, string) (*contests.ContestDetails, error)
	}
	Languages    *sandbox.Config
	Quotas       model.DraftQuotas
	RequestBytes int64
	AppBaseURL   string
}

// NewHandler runs behind middleware.APIKeyOnly. Stateless requests keep each
// operation bound to the credentials and permissions of its own HTTP request.
func NewHandler(s Services) http.Handler {
	server := sdk.NewServer(&sdk.Implementation{Name: "gate", Version: "1"}, &sdk.ServerOptions{
		Instructions: "Read " + guideURI + " before authoring or editing problems.",
	})
	s.catalog(server)
	s.workshop(server)
	s.builds(server)
	guidance(server)
	h := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, &sdk.StreamableHTTPOptions{
		Stateless:                    true,
		MaxRequestBodyBytes:          s.RequestBytes,
		PropagateRequestCancellation: true,
		StreamKeepAlive:              15 * time.Second,
	})
	return http.NewCrossOriginProtection().Handler(h)
}

type result = map[string]any

const problemsWrite = identity.APIKeyScopeProblemsWrite

func tool[T any](server *sdk.Server, scope identity.APIKeyScope, name, description string, run func(context.Context, T) (result, error)) {
	schema, err := jsonschema.For[T](&jsonschema.ForOptions{TypeSchemas: map[reflect.Type]*jsonschema.Schema{
		reflect.TypeFor[uuid.UUID]():    {Type: "string", Format: "uuid"},
		reflect.TypeFor[points.Value](): {Type: "number", Description: "Nonnegative, up to two decimal places"},
	}})
	if err != nil {
		panic(fmt.Errorf("%s input schema: %w", name, err))
	}
	sdk.AddTool(server, &sdk.Tool{Name: name, Description: description + " Requires " + string(scope) + ".", InputSchema: schema}, func(ctx context.Context, req *sdk.CallToolRequest, in T) (*sdk.CallToolResult, any, error) {
		key, ok := middleware.GetAPIKey(ctx)
		if key.OrganizationID != nil && (name == "create_problem" || name == "create_contest") {
			return nil, nil, fmt.Errorf("creation requires a personal API key")
		}
		if !ok || !key.HasScope(scope) {
			return nil, nil, fmt.Errorf("use an API key with the %s scope", scope)
		}
		if token := req.Params.GetProgressToken(); token != nil {
			ctx = context.WithValue(ctx, progressKey{}, req)
		}
		out, err := run(ctx, in)
		if err != nil {
			return nil, nil, toolError(ctx, err)
		}
		data, err := json.Marshal(out)
		if err != nil {
			return nil, nil, toolError(ctx, err)
		}
		return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: string(data)}}}, nil, nil
	})
}

func toolError(ctx context.Context, err error) error {
	var fields pkg.FieldErrors
	var public *pkg.Error
	switch {
	case errors.Is(err, pkg.ErrStaleRevision), errors.Is(err, pkg.ErrConcurrentUpdate):
		return errors.New("revision conflict. Call get_problem_draft, review the changes and retry with the new expected_revision")
	case errors.As(err, &fields):
		return errors.New(clip(fields.Error(), 3072))
	case errors.As(err, &public) && public.Code != pkg.CodeInternal:
		if public.Message != "" {
			return fmt.Errorf("%s: %s", public.Code, clip(public.Message, 3072))
		}
		return errors.New(string(public.Code))
	default:
		logging.Component("mcp").ErrorContext(ctx, "MCP tool failed", "error", err)
		return pkg.ErrInternal
	}
}

func invalid(message string) error { return pkg.Wrap(pkg.ErrInvalid, nil, message) }
