package mcp

import (
	"context"
	"errors"
	"fmt"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const guideURI = "gate://workshop/guide"
const guide = `# Gate workshop

1. Call get_workshop_capabilities for installed language IDs, grading modes and limits. Use list_organizations to find the teacher's organization. Create a problem, then inspect get_problem_draft. Gate imports and exports gfmt packages. Edit the working draft by component (set canonical tags for essential algorithms including alternatives, omit incidental operations, estimate difficulty 100..3500 by 100 and preserve origin when known) and let the build assign package paths.
2. Pass the last revision as expected_revision with each edit. On a conflict, reread the draft and the affected file before retrying. Write LaTeX sections with upsert_statement and check preview_statement.
3. Choose a standard checker such as wcmp for tokens or ncmp for integers. For custom C++ jury code include "testlib.h". Use set_library_file with auto_update=true for the system header. Validate constraints and EOF, and seed generators with registerGen(argc, argv, 1) and distinct arguments.
4. Add a main solution before generating answers. Add independent accepted solutions and plausible WA and TL solutions. A WA or TL solution must fail at least one test as expected. Add samples, boundaries and large generated cases through update_testset. A manual sample can include input and answer text. A generated test uses steps such as [{"generator":"gen","args":["100","1"]}]. For subtasks create groups first and use their IDs with test points.
5. Call build_problem. Use get_build_status after a timeout and get_build_diagnostics to locate the first failure. Fix the relevant component and build again. Add a ready package to a contest only when requested.`

func guidance(server *sdk.Server) {
	server.AddResource(&sdk.Resource{URI: guideURI, Name: "Gate workshop guide", MIMEType: "text/markdown"}, func(context.Context, *sdk.ReadResourceRequest) (*sdk.ReadResourceResult, error) {
		return &sdk.ReadResourceResult{Contents: []*sdk.ResourceContents{{URI: guideURI, MIMEType: "text/markdown", Text: guide}}}, nil
	})
	server.AddPrompt(&sdk.Prompt{Name: "create_problem_from_idea", Description: "Turn a teacher's idea into a tested Gate problem.", Arguments: []*sdk.PromptArgument{
		{Name: "idea", Required: true}, {Name: "language"}, {Name: "difficulty"}, {Name: "org"},
	}}, func(_ context.Context, r *sdk.GetPromptRequest) (*sdk.GetPromptResult, error) {
		a := r.Params.Arguments
		if strings.TrimSpace(a["idea"]) == "" {
			return nil, errors.New("provide a problem idea")
		}
		text := fmt.Sprintf(`Develop this problem idea for Gate.
Idea: %s
Language: %s
Difficulty: %s
Organization: %s

Follow gate://workshop/guide. First check capabilities and resolve the organization. Clarify missing constraints and target complexity. Create the problem, set limits, write and preview the statement, then choose a checker. Write a validator, generators, a main solution and negative solutions. Add manual samples and generated tests targeting edge cases. Build, inspect diagnostics and iterate until expectations pass. Report the problem and build IDs, coverage and unresolved concerns. If the teacher requested a contest, confirm the destination and add the built problem.`, a["idea"], a["language"], a["difficulty"], a["org"])
		return &sdk.GetPromptResult{Messages: []*sdk.PromptMessage{{Role: "user", Content: &sdk.TextContent{Text: text}}}}, nil
	})
}
