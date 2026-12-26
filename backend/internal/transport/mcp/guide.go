package mcp

import (
	"context"
	_ "embed"
	"errors"
	"strings"

	"github.com/brawler2011/gate/docs/gfmt"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const guideURI = "gate://workshop/guide"

//go:embed guide.md
var guide string

//go:embed create_problem.md
var createPrompt string

func guidance(server *sdk.Server) {
	fullGuide := strings.TrimSpace(guide) + "\n\n" + strings.TrimSpace(gfmt.Authoring)
	server.AddResource(&sdk.Resource{URI: guideURI, Name: "Gate workshop guide", MIMEType: "text/markdown"}, func(context.Context, *sdk.ReadResourceRequest) (*sdk.ReadResourceResult, error) {
		return &sdk.ReadResourceResult{Contents: []*sdk.ResourceContents{{URI: guideURI, MIMEType: "text/markdown", Text: fullGuide}}}, nil
	})
	server.AddPrompt(&sdk.Prompt{Name: "create_problem_from_idea", Description: "Turn a teacher's idea into a tested Gate problem.", Arguments: []*sdk.PromptArgument{
		{Name: "idea", Required: true}, {Name: "language"}, {Name: "difficulty"}, {Name: "org"},
	}}, func(_ context.Context, r *sdk.GetPromptRequest) (*sdk.GetPromptResult, error) {
		a := r.Params.Arguments
		if strings.TrimSpace(a["idea"]) == "" {
			return nil, errors.New("provide a problem idea")
		}
		text := strings.NewReplacer(
			"{{idea}}", a["idea"], "{{language}}", a["language"],
			"{{difficulty}}", a["difficulty"], "{{org}}", a["org"],
		).Replace(createPrompt)
		return &sdk.GetPromptResult{Messages: []*sdk.PromptMessage{{Role: "user", Content: &sdk.TextContent{Text: text}}}}, nil
	})
}
