package mcp

import (
	"context"
	"io"
	"slices"
	"strings"
	"uuid"

	model "github.com/brawler2011/gate/backend/internal/problems/model"
	"github.com/brawler2011/gate/backend/pkg/formats/spec"
	"github.com/brawler2011/gate/backend/pkg/points"
)

type groupEdit struct {
	ID        *uuid.UUID  `json:"id,omitempty" jsonschema:"Omit to create. Use the root ID to edit testset scoring."`
	Parent    *uuid.UUID  `json:"parent_id,omitempty" jsonschema:"For new groups. Defaults to the root."`
	Name      *string     `json:"name,omitempty"`
	Aggregate *string     `json:"aggregate,omitempty"`
	Requires  []uuid.UUID `json:"requires,omitempty"`
	Feedback  *string     `json:"feedback,omitempty"`
	Stop      *bool       `json:"stop_on_failure,omitempty"`
}

type testEdit struct {
	Ordinal  int               `json:"ordinal"`
	Group    *uuid.UUID        `json:"group_id,omitempty"`
	Points   *points.Value     `json:"points,omitempty"`
	Sample   *bool             `json:"sample,omitempty"`
	Pretest  *bool             `json:"pretest,omitempty"`
	Input    *string           `json:"input,omitempty" jsonschema:"Manual test text including final newline"`
	Steps    []model.DraftStep `json:"steps,omitempty" jsonschema:"Generator pipeline with generator and args per step"`
	Answer   *string           `json:"answer,omitempty" jsonschema:"Manual answer text"`
	Solution *string           `json:"solution,omitempty" jsonschema:"Name of the solution to generate the answer"`
}

func (s Services) testset(ctx context.Context, in struct {
	target
	Group *groupEdit `json:"group,omitempty"`
	Test  *testEdit  `json:"test,omitempty"`
	Tests []testEdit `json:"tests,omitempty" jsonschema:"Batch of tests to add or update in order"`
}) (result, error) {
	modes := 0
	if in.Group != nil {
		modes++
	}
	if in.Test != nil {
		modes++
	}
	if len(in.Tests) > 0 {
		modes++
	}
	if modes != 1 {
		return nil, invalid("provide exactly one of group, test or tests")
	}
	d, err := in.load(ctx, s)
	if err != nil {
		return nil, err
	}
	if in.Group != nil {
		return s.group(ctx, d, *in.Group)
	}
	if in.Test != nil {
		return s.tests(ctx, d, []testEdit{*in.Test})
	}
	return s.tests(ctx, d, in.Tests)
}

func (s Services) group(ctx context.Context, d model.Draft, in groupEdit) (result, error) {
	var g *model.DraftGroup
	if in.ID == nil {
		parent := &d.Testset
		if in.Parent != nil {
			parent = d.Group(*in.Parent)
		}
		if parent == nil {
			return nil, invalid("unknown parent_id")
		}
		parent.Groups = append(parent.Groups, model.DraftGroup{ID: uuid.New()})
		g = &parent.Groups[len(parent.Groups)-1]
	} else {
		if in.Parent != nil {
			return nil, invalid("parent_id is only for new groups")
		}
		g = d.Group(*in.ID)
		if g == nil {
			return nil, invalid("unknown group id")
		}
	}
	set(&g.Name, in.Name)
	set(&g.Aggregate, in.Aggregate)
	set(&g.Feedback, in.Feedback)
	set(&g.StopOnFailure, in.Stop)
	if in.Requires != nil {
		g.Requires = in.Requires
	}
	out, err := s.save(ctx, d)
	out["group_id"] = g.ID
	return out, err
}

func (s Services) tests(ctx context.Context, d model.Draft, edits []testEdit) (result, error) {
	dirty := false
	for _, in := range edits {
		if in.Ordinal <= 0 || in.Input != nil && in.Steps != nil || in.Answer != nil && in.Solution != nil {
			return nil, invalid("use a positive ordinal, at most one input or steps, and at most one answer or solution")
		}
		hasFiles := in.Input != nil || in.Answer != nil
		if hasFiles && dirty {
			saved, err := s.Drafts.SaveDraft(ctx, d.ProblemID, d.Revision, d)
			if err != nil {
				return nil, err
			}
			d = saved
			dirty = false
		}
		i := slices.IndexFunc(d.Tests, func(t model.DraftTest) bool { return t.Ordinal == in.Ordinal })
		if i < 0 {
			if in.Input == nil && len(in.Steps) == 0 {
				return nil, invalid("new tests require input or steps")
			}
			i = len(d.Tests)
			d.Tests = append(d.Tests, model.DraftTest{ID: uuid.New(), Ordinal: in.Ordinal, GroupID: d.Testset.ID, Points: points.Unit})
		}
		t := &d.Tests[i]
		set(&t.GroupID, in.Group)
		set(&t.Points, in.Points)
		set(&t.Sample, in.Sample)
		set(&t.Pretest, in.Pretest)
		if !t.Sample {
			t.StatementInput, t.StatementOutput = nil, nil
		}
		files := map[string]io.Reader{}
		switch {
		case in.Input != nil:
			t.Input = model.DraftInput{Mode: "manual"}
			files["input"] = strings.NewReader(*in.Input)
		case in.Steps != nil:
			t.Input = model.DraftInput{Mode: "generator", Steps: in.Steps}
		}
		switch {
		case in.Answer != nil:
			t.Answer = model.DraftAnswer{Mode: "provided"}
			files["answer"] = strings.NewReader(*in.Answer)
		case in.Solution != nil:
			t.Answer = model.DraftAnswer{Mode: "generated", Solution: in.Solution}
		case t.Answer.Mode == "" && spec.Interactive(d.Type):
			t.Answer = model.DraftAnswer{Mode: "interactive"}
		case t.Answer.Mode == "":
			if d.MainSolution == nil {
				return nil, invalid("provide an answer, name a solution or set a main solution first")
			}
			t.Answer = model.DraftAnswer{Mode: "generated", Solution: d.MainSolution}
		}
		if len(files) == 0 {
			dirty = true
			continue
		}
		saved, err := s.Drafts.Upload(ctx, d.ProblemID, d.Revision, model.UploadChange{Test: t}, files)
		if err != nil {
			return nil, err
		}
		d = saved
	}
	if dirty {
		saved, err := s.Drafts.SaveDraft(ctx, d.ProblemID, d.Revision, d)
		if err != nil {
			return nil, err
		}
		d = saved
	}
	out := revision(d)
	out["tests"] = len(d.Tests)
	return out, nil
}
