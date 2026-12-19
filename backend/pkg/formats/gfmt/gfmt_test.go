package gfmt_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/brawler2011/gate/backend/pkg/formats/gfmt"
	"github.com/brawler2011/gate/backend/pkg/formats/spec"
	"github.com/brawler2011/gate/backend/pkg/points"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestReadFormatVersion(t *testing.T) {
	base := "title: X\ntype: standard\ngrading: pass-fail\nlimits:\n  time_ms: 1000\n  memory_mb: 256\ntestset: {}\n"

	for _, tc := range []struct {
		name    string
		yaml    string
		wantErr string
	}{
		{"valid 1.0", "format_version: \"1.0\"\n" + base, ""},
		{"missing version", base, "unsupported gfmt format_version"},
		{"rejected 2.0", "format_version: \"2.0\"\n" + base, "unsupported gfmt format_version"},
		{"unknown field rejected", "format_version: \"1.0\"\nunknown_key: true\n" + base, "field unknown_key not found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fsys := fstest.MapFS{"problem.yaml": {Data: []byte(tc.yaml)}}
			_, err := gfmt.Read(fsys)
			if tc.wantErr == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, tc.wantErr)
			}
		})
	}
}

func TestReadStandardChecker(t *testing.T) {
	manifest := `format_version: "1.0"
title: "Standard Checker"
type: standard
grading: pass-fail
limits:
  time_ms: 1000
  memory_mb: 256
checker: wcmp
testset: {}
`
	t.Run("author package without checkers file", func(t *testing.T) {
		p, err := gfmt.Read(fstest.MapFS{"problem.yaml": {Data: []byte(manifest)}})
		require.NoError(t, err)
		require.NotNil(t, p.Checker)
		require.Equal(t, "wcmp", p.Checker.Standard)
		require.Equal(t, "wcmp.cpp", p.Checker.Name)
		require.Equal(t, "checkers/wcmp.cpp", p.Checker.Path)
	})

	t.Run("built package with checkers file and headers", func(t *testing.T) {
		fsys := fstest.MapFS{
			"problem.yaml":             {Data: []byte(manifest)},
			"checkers/wcmp.cpp":        {Data: []byte("int main(){}\n")},
			"checkers/wcmp/testlib.h":  {Data: []byte("// header\n")},
		}
		p, err := gfmt.Read(fsys)
		require.NoError(t, err)
		require.NotNil(t, p.Checker)
		require.Equal(t, "wcmp", p.Checker.Standard)
		require.Empty(t, p.Checker.Files)
	})
}

func TestReadStatementsMetadata(t *testing.T) {
	t.Run("title override and pdf", func(t *testing.T) {
		manifest := `format_version: "1.0"
title: "Default"
type: standard
grading: pass-fail
limits:
  time_ms: 1000
  memory_mb: 256
statements:
  en:
    title: "English Title"
  ru:
    title: "Русское название"
    pdf: "statement-ru.pdf"
testset: {}
`
		fsys := fstest.MapFS{
			"problem.yaml":            {Data: []byte(manifest)},
			"statements/en/legend.tex": {Data: []byte("Hello")},
			"assets/statement-ru.pdf":  {Data: []byte("%PDF")},
		}
		p, err := gfmt.Read(fsys)
		require.NoError(t, err)
		require.Len(t, p.Statements, 2)
		require.Equal(t, "en", p.Statements[0].Language)
		require.Equal(t, "English Title", p.Statements[0].Title)
		require.Equal(t, "ru", p.Statements[1].Language)
		require.Equal(t, "Русское название", p.Statements[1].Title)
		require.Equal(t, "statement-ru.pdf", p.Statements[1].PDF)
	})

	t.Run("title without statement fails", func(t *testing.T) {
		manifest := `format_version: "1.0"
title: "Default"
type: standard
grading: pass-fail
limits:
  time_ms: 1000
  memory_mb: 256
statements:
  fr:
    title: "Sans texte"
testset: {}
`
		_, err := gfmt.Read(fstest.MapFS{"problem.yaml": {Data: []byte(manifest)}})
		require.ErrorContains(t, err, "title in fr has no statement")
	})
}

// TestJSONSchemaConformance checks that docs/gfmt/problem.schema.json stays in sync
// with the Go structs and validates all repository fixtures, templates, and a full Problem manifest.
func TestJSONSchemaConformance(t *testing.T) {
	repoRoot, err := filepath.Abs("../../../..")
	require.NoError(t, err)

	schemaBytes, err := os.ReadFile(filepath.Join(repoRoot, "docs/gfmt/problem.schema.json"))
	require.NoError(t, err)

	var schema map[string]any
	require.NoError(t, json.Unmarshal(schemaBytes, &schema))

	defs, ok := schema["$defs"].(map[string]any)
	require.True(t, ok, "schema must define $defs")

	// 1. Verify Go struct YAML tags match JSON Schema properties in both directions.
	assertStructMatchesSchema(t, reflect.TypeFor[gfmt.Problem](), schema)
	assertStructMatchesSchema(t, reflect.TypeFor[spec.Origin](), schema["properties"].(map[string]any)["origin"].(map[string]any))
	assertStructMatchesSchema(t, reflect.TypeFor[gfmt.Limits](), defs["limits"].(map[string]any))
	assertStructMatchesSchema(t, reflect.TypeFor[spec.TimeRule](), defs["timeRule"].(map[string]any))
	assertStructMatchesSchema(t, reflect.TypeFor[gfmt.Statement](), defs["statement"].(map[string]any))
	assertStructMatchesSchema(t, reflect.TypeFor[gfmt.Group](), defs["group"].(map[string]any))
	assertStructMatchesSchema(t, reflect.TypeFor[gfmt.Test](), defs["test"].(map[string]any))
	assertStructMatchesSchema(t, reflect.TypeFor[gfmt.Source](), defs["source"].(map[string]any))
	assertStructMatchesSchema(t, reflect.TypeFor[gfmt.ProgramTest](), defs["programTest"].(map[string]any))

	// 2. Validate every fixture and template problem.yaml in the repository.
	globs := []string{
		filepath.Join(repoRoot, "backend/pkg/testdata/gfmt/*/problem.yaml"),
		filepath.Join(repoRoot, "backend/internal/templates/testdata/*/problem.yaml"),
	}
	var manifests []string
	for _, g := range globs {
		matches, err := filepath.Glob(g)
		require.NoError(t, err)
		manifests = append(manifests, matches...)
	}
	require.NotEmpty(t, manifests)

	for _, path := range manifests {
		rel, _ := filepath.Rel(repoRoot, path)
		t.Run("fixture/"+rel, func(t *testing.T) {
			data, err := os.ReadFile(path)
			require.NoError(t, err)
			doc := yamlToJSONValue(t, data)
			require.NoError(t, validateSchema(schema, schema, doc, "$"))
		})
	}

	// 3. Validate every YAML manifest example embedded in docs/gfmt/gfmt.md.
	t.Run("docs_examples", func(t *testing.T) {
		docBytes, err := os.ReadFile(filepath.Join(repoRoot, "docs/gfmt/gfmt.md"))
		require.NoError(t, err)
		blocks := extractYAMLBlocks(string(docBytes))
		checked := 0
		for i, block := range blocks {
			if !strings.Contains(block, "format_version:") {
				continue
			}
			checked++
			doc := yamlToJSONValue(t, []byte(block))
			require.NoError(t, validateSchema(schema, schema, doc, "$"), "docs/gfmt/gfmt.md YAML block %d", i+1)
		}
		require.GreaterOrEqual(t, checked, 3)
	})

	// 4. Validate a maximally populated gfmt.Problem marshaled to YAML.
	t.Run("full_manifest", func(t *testing.T) {
		maxScore := points.Value(10000)
		partial := points.Value(5000)
		autoUpdate := true
		full := gfmt.Problem{
			FormatVersion:   gfmt.FormatVersion,
			Title:           "Full Example",
			Type:            "standard",
			Grading:         "points",
			MaxScore:        &maxScore,
			Limits:          gfmt.Limits{TimeMs: 2000, MemoryMb: 512, TimeRule: &spec.TimeRule{AcceptedFactor: 2, TLEFactor: 1.5, ResolutionMs: 500}},
			InputFile:       "input.txt",
			OutputFile:      "output.txt",
			AllowStdio:      true,
			Passes:          2,
			SolutionName:    "solve",
			Checker:         "wcmp",
			MainSolution:    "ok.cpp",
			SystemLibrary:   []string{"testlib.h"},
			Statements: map[string]gfmt.Statement{
				"en": {Title: "Full Example"},
				"ru": {Title: "Полный пример", PDF: "ru.pdf"},
			},
			Testset: gfmt.Group{
				Aggregate:     "sum",
				StopOnFailure: false,
				Feedback:      "complete",
				CheckerArgs:   []string{"--eps", "1e-6"},
				ValidatorArgs: []string{"--max-n", "100"},
				Groups: []gfmt.Group{
					{
						Name:          "samples",
						Aggregate:     "min",
						StopOnFailure: true,
						Feedback:      "complete",
						Tests: []gfmt.Test{
							{Ordinal: 1, Points: 0, Input: "01.in", Answer: "01.ans", Sample: true, Pretest: true, StatementInput: "01.ex.in", StatementOutput: "01.ex.out"},
						},
					},
					{
						Name:     "subtask1",
						Requires: []string{"samples"},
						Feedback: "points",
						Tests: []gfmt.Test{
							{Ordinal: 2, Points: 10000, Generate: "gen 100 | filter", GenerateFile: "out.txt", AnswerSolution: "ok.cpp"},
						},
					},
				},
			},
			Solutions: map[string]gfmt.Expectation{
				"ok.cpp":      {Verdicts: []string{"OK"}},
				"flaky.cpp":   {Verdicts: []string{"TLE", "OK"}},
				"partial.cpp": {Verdicts: []string{"POINTS"}, Points: &partial},
			},
			Sources: map[string]gfmt.Source{
				"lib/testlib.h": {AutoUpdate: &autoUpdate},
				"validators/val.cpp": {
					Language: "cpp17",
					Adapter:  "icpc-validator",
					Args:     []string{"--strict"},
					Groups:   []string{"subtask1"},
					Tests: []gfmt.ProgramTest{
						{Input: "v01.in", Verdict: "valid", Group: "subtask1"},
						{Input: "v02.in", Verdict: "invalid"},
					},
				},
				"checkers/wcmp.cpp": {
					Language: "cpp17",
					Tests: []gfmt.ProgramTest{
						{Input: "c01.in", Output: "c01.out", Answer: "c01.ans", Verdict: "POINTS", Points: &partial},
					},
				},
			},
		}
		raw, err := yaml.Marshal(full)
		require.NoError(t, err)
		doc := yamlToJSONValue(t, raw)
		require.NoError(t, validateSchema(schema, schema, doc, "$"))
	})

	// 4. Verify invalid manifests are rejected.
	t.Run("rejects_invalid", func(t *testing.T) {
		cases := []string{
			"format_version: \"2.0\"\ntitle: X\ntype: standard\ngrading: pass-fail\nlimits: {memory_mb: 256}\ntestset: {}\n",
			"format_version: \"1.0\"\ntitle: X\ntype: bogus\ngrading: pass-fail\nlimits: {memory_mb: 256}\ntestset: {}\n",
			"format_version: \"1.0\"\ntitle: X\ntype: standard\ngrading: pass-fail\nlimits: {memory_mb: 256}\ntestset: {}\nunknown_field: 1\n",
			"format_version: \"1.0\"\ntitle: X\ntype: standard\ngrading: pass-fail\nlimits: {memory_mb: 256}\ntestset: {name: root}\n",
		}
		for i, raw := range cases {
			doc := yamlToJSONValue(t, []byte(raw))
			require.Error(t, validateSchema(schema, schema, doc, "$"), "case %d should fail schema validation", i)
		}
	})
}

func assertStructMatchesSchema(t *testing.T, typ reflect.Type, schemaObj map[string]any) {
	t.Helper()
	props, ok := schemaObj["properties"].(map[string]any)
	require.True(t, ok, "schema for %s missing properties", typ.Name())

	var goFields []string
	for _, field := range reflect.VisibleFields(typ) {
		tag := field.Tag.Get("yaml")
		name, _, _ := strings.Cut(tag, ",")
		if name == "" || name == "-" {
			continue
		}
		goFields = append(goFields, name)
	}
	var schemaFields []string
	for k := range props {
		schemaFields = append(schemaFields, k)
	}
	slices.Sort(goFields)
	slices.Sort(schemaFields)
	require.Equal(t, goFields, schemaFields, "YAML fields of %s diverged from JSON Schema", typ.Name())
}

func yamlToJSONValue(t *testing.T, data []byte) any {
	t.Helper()
	var v any
	require.NoError(t, yaml.Unmarshal(data, &v))
	b, err := json.Marshal(v)
	require.NoError(t, err)
	var out any
	require.NoError(t, json.Unmarshal(b, &out))
	return out
}

// validateSchema is a minimal Draft 2020-12 validator covering the keywords used in problem.schema.json.
func validateSchema(root, node map[string]any, val any, loc string) error {
	if ref, ok := node["$ref"].(string); ok {
		target, err := resolveRef(root, ref)
		if err != nil {
			return err
		}
		return validateSchema(root, target, val, loc)
	}
	if oneOf, ok := node["oneOf"].([]any); ok {
		matched := 0
		for _, sub := range oneOf {
			if validateSchema(root, sub.(map[string]any), val, loc) == nil {
				matched++
			}
		}
		if matched != 1 {
			return fmt.Errorf("%s: expected exactly 1 oneOf match, got %d", loc, matched)
		}
		return nil
	}
	if c, ok := node["const"]; ok {
		if !reflect.DeepEqual(val, c) {
			return fmt.Errorf("%s: expected const %v, got %v", loc, c, val)
		}
	}
	if enum, ok := node["enum"].([]any); ok {
		if !slices.ContainsFunc(enum, func(e any) bool { return reflect.DeepEqual(e, val) }) {
			return fmt.Errorf("%s: value %v not in enum %v", loc, val, enum)
		}
	}
	if typ, ok := node["type"].(string); ok {
		switch typ {
		case "object":
			m, ok := val.(map[string]any)
			if !ok {
				return fmt.Errorf("%s: expected object, got %T", loc, val)
			}
			if req, ok := node["required"].([]any); ok {
				for _, r := range req {
					key := r.(string)
					if _, exists := m[key]; !exists {
						return fmt.Errorf("%s: missing required property %q", loc, key)
					}
				}
			}
			props, _ := node["properties"].(map[string]any)
			addl := node["additionalProperties"]
			for k, v := range m {
				childLoc := loc + "." + k
				if sub, ok := props[k].(map[string]any); ok {
					if err := validateSchema(root, sub, v, childLoc); err != nil {
						return err
					}
					continue
				}
				switch a := addl.(type) {
				case bool:
					if !a {
						return fmt.Errorf("%s: unexpected property %q", loc, k)
					}
				case map[string]any:
					if err := validateSchema(root, a, v, childLoc); err != nil {
						return err
					}
				}
			}
		case "array":
			arr, ok := val.([]any)
			if !ok {
				return fmt.Errorf("%s: expected array, got %T", loc, val)
			}
			if itemSchema, ok := node["items"].(map[string]any); ok {
				for i, elem := range arr {
					if err := validateSchema(root, itemSchema, elem, fmt.Sprintf("%s[%d]", loc, i)); err != nil {
						return err
					}
				}
			}
		case "string":
			s, ok := val.(string)
			if !ok {
				return fmt.Errorf("%s: expected string, got %T", loc, val)
			}
			if minLen, ok := node["minLength"].(float64); ok && len(s) < int(minLen) {
				return fmt.Errorf("%s: string shorter than %d", loc, int(minLen))
			}
		case "boolean":
			if _, ok := val.(bool); !ok {
				return fmt.Errorf("%s: expected boolean, got %T", loc, val)
			}
		case "integer", "number":
			n, ok := val.(float64)
			if !ok {
				return fmt.Errorf("%s: expected %s, got %T", loc, typ, val)
			}
			if typ == "integer" && n != float64(int64(n)) {
				return fmt.Errorf("%s: expected integer, got %v", loc, n)
			}
			if minVal, ok := node["minimum"].(float64); ok && n < minVal {
				return fmt.Errorf("%s: %v < minimum %v", loc, n, minVal)
			}
			if exMin, ok := node["exclusiveMinimum"].(float64); ok && n <= exMin {
				return fmt.Errorf("%s: %v <= exclusiveMinimum %v", loc, n, exMin)
			}
			if maxVal, ok := node["maximum"].(float64); ok && n > maxVal {
				return fmt.Errorf("%s: %v > maximum %v", loc, n, maxVal)
			}
		}
	}
	return nil
}

func extractYAMLBlocks(md string) []string {
	var blocks []string
	const fence = "```yaml\n"
	for {
		idx := strings.Index(md, fence)
		if idx < 0 {
			return blocks
		}
		md = md[idx+len(fence):]
		end := strings.Index(md, "\n```")
		if end < 0 {
			return blocks
		}
		blocks = append(blocks, md[:end])
		md = md[end+4:]
	}
}

func resolveRef(root map[string]any, ref string) (map[string]any, error) {
	if !strings.HasPrefix(ref, "#/") {
		return nil, fmt.Errorf("unsupported ref %q", ref)
	}
	cur := any(root)
	for _, part := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("cannot resolve ref %q", ref)
		}
		cur, ok = m[part]
		if !ok {
			return nil, fmt.Errorf("ref %q not found", ref)
		}
	}
	res, ok := cur.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("ref %q is not an object", ref)
	}
	return res, nil
}

func TestBankMetadata(t *testing.T) {
	for _, bad := range []string{"tags: [unknown]", "tags: [bfs,bfs]", "difficulty: 1401", "difficulty: 0", "difficulty: 3600", "origin: {id: X}"} {
		_, err := gfmt.Read(fstest.MapFS{"problem.yaml": {Data: []byte("format_version: \"1.0\"\n" + bad + "\n")}})
		require.Error(t, err, bad)
	}
	require.Equal(t, []string{"dynamic-programming", "binary-search"}, spec.ExternalTags([]string{"dp, binary search", "Динамика", "easy"}))
	require.Contains(t, spec.SearchTags([]string{"dijkstra"}), "graphs")
}
