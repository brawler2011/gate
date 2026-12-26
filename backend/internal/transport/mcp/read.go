package mcp

import (
	"context"
	"io"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
	"uuid"

	model "github.com/brawler2011/gate/backend/internal/problems/model"
	"github.com/brawler2011/gate/backend/pkg"
)

const fileLimit = 32 << 10

func clip(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	for limit > 0 && !utf8.RuneStart(text[limit]) {
		limit--
	}
	return text[:limit] + "…"
}

func fileNames(files []model.DraftFile) []string {
	names := make([]string, len(files))
	for i, f := range files {
		names[i] = f.Name
	}
	return names
}

func groupSummary(g model.DraftGroup) result {
	children := make([]result, len(g.Groups))
	for i, child := range g.Groups {
		children[i] = groupSummary(child)
	}
	return result{
		"id": g.ID, "name": g.Name, "aggregate": g.Aggregate, "feedback": g.Feedback,
		"stop_on_failure": g.StopOnFailure, "requires": g.Requires, "groups": children,
	}
}

func (s Services) getStatement(ctx context.Context, in struct {
	Problem  uuid.UUID `json:"problem_id"`
	Language string    `json:"language,omitempty" jsonschema:"Language code, defaults to the first saved language"`
}) (result, error) {
	st, err := s.Drafts.GetStatement(ctx, in.Problem, in.Language)
	if err != nil {
		return nil, err
	}
	out := result{
		"problem_id": in.Problem, "revision": st.Revision, "title": st.Title, "language": st.Language,
		"time_limit_ms": st.TimeLimitMs, "memory_limit_mb": st.MemoryLimitMb, "input_file": st.InputFile, "output_file": st.OutputFile,
		"samples": st.Samples, "pending_samples": st.PendingSamples,
	}
	if st.PDF != "" {
		out["pdf"] = st.PDF
	} else {
		for _, section := range st.Sections() {
			out[section.Name] = section.Text
		}
	}
	return out, nil
}

func (s Services) draft(ctx context.Context, in struct {
	Problem uuid.UUID `json:"problem_id"`
	Offset  int       `json:"test_offset,omitempty" jsonschema:"Number of tests to skip (20 per page)"`
}) (result, error) {
	d, err := s.Drafts.GetDraft(ctx, in.Problem)
	if err != nil {
		return nil, err
	}
	if in.Offset < 0 || in.Offset > len(d.Tests) {
		return nil, invalid("test_offset outside testset")
	}
	statements := []result{}
	for _, st := range d.Statements {
		statements = append(statements, result{"language": st.Language, "title": st.Title, "pdf": st.PDF})
	}
	program := func(p model.DraftNamedProgram) result {
		return result{"name": p.Name, "language": p.Language, "files": slices.Sorted(maps.Keys(p.Files))}
	}
	var checker, interactor result
	if c := d.Checker; c != nil {
		checker = result{"standard": c.Standard, "language": c.Language, "files": slices.Sorted(maps.Keys(c.Files)), "tests": len(c.Tests)}
	}
	if p := d.Interactor; p != nil {
		interactor = result{"language": p.Language, "files": slices.Sorted(maps.Keys(p.Files))}
	}
	validators, generators, solutions := []result{}, []result{}, []result{}
	for _, v := range d.Validators {
		item := program(v.DraftNamedProgram)
		item["groups"], item["adapter"], item["tests"] = v.Groups, v.Adapter, len(v.Tests)
		validators = append(validators, item)
	}
	for _, g := range d.Generators {
		generators = append(generators, program(g))
	}
	for _, sol := range d.Solutions {
		item := program(sol.DraftNamedProgram)
		item["verdicts"], item["points"] = sol.Verdicts, sol.Points
		solutions = append(solutions, item)
	}
	tests := []result{}
	for _, t := range d.Tests[in.Offset:min(in.Offset+20, len(d.Tests))] {
		tests = append(tests, result{"ordinal": t.Ordinal, "group_id": t.GroupID, "sample": t.Sample, "pretest": t.Pretest, "points": t.Points, "input": t.Input.Mode, "input_id": t.Input.ObjectID, "answer": t.Answer, "steps": len(t.Input.Steps)})
	}
	return result{"problem_id": d.ProblemID, "revision": d.Revision, "title": d.Title, "tags": d.Tags, "difficulty": d.Difficulty, "origin": d.Origin, "type": d.Type, "grading": d.Grading, "time_limit_ms": d.TimeLimitMs, "time_rule": d.TimeRule, "memory_limit_mb": d.MemoryLimitMb, "max_score": d.MaxScore,
		"input_file": d.InputFile, "output_file": d.OutputFile, "either_streams": d.EitherStreams, "passes": d.Passes, "processes": d.Processes,
		"statements": statements, "checker": checker, "interactor": interactor,
		"validators": validators, "generators": generators, "solutions": solutions,
		"main_solution": d.MainSolution, "library": slices.Sorted(maps.Keys(d.Library)), "graders": fileNames(d.Graders), "attachments": fileNames(d.Attachments), "assets": d.Assets,
		"testset": groupSummary(d.Testset), "test_count": len(d.Tests), "tests": tests}, nil
}

type fileInput struct {
	Problem  uuid.UUID `json:"problem_id"`
	Kind     string    `json:"kind" jsonschema:"statement, tutorial, checker, interactor, validator, generator, solution, library, grader, attachment, asset or object"`
	Name     string    `json:"name,omitempty" jsonschema:"Program or file name"`
	Language string    `json:"language,omitempty" jsonschema:"Statement language"`
	Section  string    `json:"section,omitempty" jsonschema:"Statement section, default legend"`
	Object   uuid.UUID `json:"object_id,omitempty" jsonschema:"For kind object"`
}

func (s Services) file(ctx context.Context, in fileInput) (result, error) {
	d, err := s.Drafts.GetDraft(ctx, in.Problem)
	if err != nil {
		return nil, err
	}
	text, oid, err := in.lookup(&d)
	if err != nil {
		return nil, err
	}
	if oid != nil {
		r, _, _, err := s.Drafts.DownloadObject(ctx, in.Problem, *oid)
		if err != nil {
			return nil, err
		}
		defer r.Close()
		data, err := io.ReadAll(io.LimitReader(r, fileLimit+1))
		if err != nil {
			return nil, pkg.Wrap(pkg.ErrInternal, err, "read draft object")
		}
		text = string(data)
	}
	text = strings.ToValidUTF8(text, "�")
	return result{"revision": d.Revision, "text": clip(text, fileLimit), "truncated": len(text) > fileLimit}, nil
}

func (in fileInput) lookup(d *model.Draft) (string, *uuid.UUID, error) {
	switch in.Kind {
	case "statement", "tutorial":
		if st := d.Statement(in.Language); st != nil {
			if in.Kind == "tutorial" {
				return st.Tutorial, nil, nil
			}
			if in.Section == "" {
				in.Section = "legend"
			}
			if value := st.Section(in.Section); value != nil {
				return *value, nil, nil
			}
		}
	case "checker":
		if d.Checker != nil {
			return d.Checker.Text(), nil, nil
		}
	case "interactor":
		if d.Interactor != nil {
			return d.Interactor.Source, nil, nil
		}
	case "validator":
		for _, v := range d.Validators {
			if v.Name == in.Name {
				return v.Source, nil, nil
			}
		}
	case "generator":
		if g := d.Generator(in.Name); g != nil {
			return g.Source, nil, nil
		}
	case "solution":
		if p := d.Solution(in.Name); p != nil {
			return p.Source, nil, nil
		}
	case "library":
		if f, ok := d.Library[in.Name]; ok {
			return f.Text(in.Name), f.ObjectID, nil
		}
	case "grader", "attachment":
		files := d.Graders
		if in.Kind == "attachment" {
			files = d.Attachments
		}
		for _, f := range files {
			if f.Name == in.Name {
				return f.Content, nil, nil
			}
		}
	case "asset":
		for _, f := range d.Assets {
			if f.Name == in.Name {
				return "", &f.ObjectID, nil
			}
		}
	case "object":
		return "", &in.Object, nil
	}
	return "", nil, pkg.ErrNotFound
}

func (s Services) preview(ctx context.Context, in struct {
	Problem     uuid.UUID `json:"problem_id"`
	Language    string    `json:"language"`
	IncludeHTML bool      `json:"include_html,omitempty" jsonschema:"Include rendered HTML per section (clipped to 4 KiB each)"`
}) (result, error) {
	d, err := s.Drafts.GetDraft(ctx, in.Problem)
	if err != nil {
		return nil, err
	}
	st := d.Statement(in.Language)
	if st == nil {
		return nil, invalid("upsert a statement for this language first")
	}
	preview, err := s.Drafts.PreviewStatement(ctx, in.Problem, *st)
	if err != nil {
		return nil, err
	}
	out := result{
		"revision":        d.Revision,
		"sections":        slices.Sorted(maps.Keys(preview.HTML)),
		"samples":         len(preview.Samples),
		"pending_samples": preview.PendingSamples,
	}
	if in.IncludeHTML {
		for key, value := range preview.HTML {
			preview.HTML[key] = clip(value, 4096)
		}
		out["html"] = preview.HTML
	}
	return out, nil
}
