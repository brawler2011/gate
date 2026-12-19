package docs

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"sync"

	"github.com/brawler2011/gate/contracts"
	"gopkg.in/yaml.v3"
)

const publicDescription = `Public HTTP API for Gate automation, CLI tools, bots, and MCP integrations.

### Authentication
Pass your personal or organization API key in the ` + "`Authorization`" + ` header:
` + "```http" + `
Authorization: Bearer gate_<prefix>_<secret>
` + "```" + `

### Scopes
- ` + "`contests:read`" + ` — read contests, scoreboards, members, teams, announcements, clarifications, and ` + "`/ws/contests`" + `
- ` + "`contests:write`" + ` — create/update contests, problems in contests, announcements, clarification answers, invitations, teams
- ` + "`contests:moderate`" + ` — block/unblock problems for users, update submissions, rejudge contests, manage contest members
- ` + "`submissions:read`" + ` — list/read contest submissions, download outputs, and ` + "`/ws/submissions`" + `
- ` + "`problems:read`" + ` — browse problems, packages, languages, and system library
- ` + "`workshop:write`" + ` — create/edit/build problem drafts, preview statements, and ` + "`/ws/imports`" + `
- ` + "`organizations:read`" + ` — read organizations, members, folders, and teams

` + "`GET /api/users/me`" + ` is available to any valid API key.

### WebSocket
Connect to ` + "`/ws/contests?contestId=<uuid>`" + `, ` + "`/ws/submissions?contestId=<uuid>`" + `, or ` + "`/ws/imports?importId=<uuid>`" + ` with the same ` + "`Authorization: Bearer gate_...`" + ` header.`

const scalarHTML = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>Gate API Reference</title>
</head>
<body>
  <script id="api-reference" data-url="/api/docs/openapi.json"></script>
  <script src="https://cdn.jsdelivr.net/npm/@scalar/api-reference"></script>
</body>
</html>
`

var httpMethods = []string{"get", "put", "post", "delete", "options", "head", "patch", "trace"}

// PublicOpenAPIJSON filters the full OpenAPI spec down to operations that accept bearerAuth.
func PublicOpenAPIJSON() ([]byte, error) {
	var doc map[string]any
	if err := yaml.Unmarshal(contracts.CoreOpenAPIYAML, &doc); err != nil {
		return nil, fmt.Errorf("parse openapi.yaml: %w", err)
	}

	if info, ok := doc["info"].(map[string]any); ok {
		info["title"] = "Gate Public API"
		info["description"] = publicDescription
	}
	doc["security"] = []any{map[string]any{"bearerAuth": []any{}}}

	usedTags := map[string]struct{}{}
	if paths, ok := doc["paths"].(map[string]any); ok {
		filteredPaths := make(map[string]any)
		for pathKey, rawItem := range paths {
			item, ok := rawItem.(map[string]any)
			if !ok {
				continue
			}
			filteredItem := make(map[string]any)
			hasOp := false
			for k, v := range item {
				if !slices.Contains(httpMethods, k) {
					filteredItem[k] = v
					continue
				}
				op, ok := v.(map[string]any)
				if !ok || !operationHasBearerAuth(op) {
					continue
				}
				op["security"] = []any{map[string]any{"bearerAuth": []any{}}}
				if tags, ok := op["tags"].([]any); ok {
					for _, t := range tags {
						if name, ok := t.(string); ok {
							usedTags[name] = struct{}{}
						}
					}
				}
				filteredItem[k] = op
				hasOp = true
			}
			if hasOp {
				filteredPaths[pathKey] = filteredItem
			}
		}
		doc["paths"] = filteredPaths
	}

	if tags, ok := doc["tags"].([]any); ok {
		filteredTags := make([]any, 0, len(tags))
		for _, rawTag := range tags {
			tag, ok := rawTag.(map[string]any)
			if !ok {
				continue
			}
			if name, ok := tag["name"].(string); ok {
				if _, used := usedTags[name]; used {
					filteredTags = append(filteredTags, tag)
				}
			}
		}
		doc["tags"] = filteredTags
	}

	if components, ok := doc["components"].(map[string]any); ok {
		if schemes, ok := components["securitySchemes"].(map[string]any); ok {
			if bearer, ok := schemes["bearerAuth"].(map[string]any); ok {
				delete(bearer, "x-ogen-custom-security")
				components["securitySchemes"] = map[string]any{"bearerAuth": bearer}
			}
		}
	}

	out, err := json.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("marshal public openapi json: %w", err)
	}
	return out, nil
}

func operationHasBearerAuth(op map[string]any) bool {
	sec, ok := op["security"].([]any)
	if !ok {
		return false
	}
	for _, entry := range sec {
		m, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		if _, has := m["bearerAuth"]; has {
			return true
		}
	}
	return false
}

// NewHandler serves the Scalar API reference at /api/docs and the filtered spec at /api/docs/openapi.json.
func NewHandler() http.Handler {
	var once sync.Once
	var spec []byte
	var specErr error
	load := func() ([]byte, error) {
		once.Do(func() {
			spec, specErr = PublicOpenAPIJSON()
		})
		return spec, specErr
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/docs", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=300")
		_, _ = w.Write([]byte(scalarHTML))
	})
	mux.HandleFunc("GET /api/docs/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/docs/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=300")
		_, _ = w.Write([]byte(scalarHTML))
	})
	mux.HandleFunc("GET /api/docs/openapi.json", func(w http.ResponseWriter, _ *http.Request) {
		body, err := load()
		if err != nil {
			http.Error(w, "failed to build OpenAPI specification", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=300")
		_, _ = w.Write(body)
	})
	return mux
}
