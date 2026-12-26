package mcp

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"io"
	"strings"
	"uuid"

	model "github.com/brawler2011/gate/backend/internal/problems/model"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/brawler2011/gate/backend/pkg/formats/spec"
	"github.com/brawler2011/gate/backend/pkg/points"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type target struct {
	ProblemID uuid.UUID `json:"problem_id"`
	Expected  *int64    `json:"expected_revision,omitempty" jsonschema:"Reject if the current revision differs"`
}

func (t target) load(ctx context.Context, s Services) (model.Draft, error) {
	d, err := s.Drafts.GetDraft(ctx, t.ProblemID)
	if err == nil && t.Expected != nil && *t.Expected != d.Revision {
		return model.Draft{}, pkg.ErrStaleRevision
	}
	return d, err
}

func (s Services) workshop(server *sdk.Server) {
	tool(server, problemsWrite, "get_problem_draft", "Inspect draft metadata, component inventory and testset without source or file contents.", s.draft)
	tool(server, problemsWrite, "get_problem_file", "Read one source, statement section, file or object as text (up to 32 KiB).", s.file)
	tool(server, problemsWrite, "preview_statement", "Validate and render the saved statement. Returns rendered section names and sample counts; set include_html=true for HTML.", s.preview)
	tool(server, problemsWrite, "update_problem_draft", "Atomically patch problem metadata, LaTeX (not Markdown) statements, checker, validators, generators, solutions and library headers in one revision.", s.updateDraft)
	tool(server, problemsWrite, "upload_problem_file", "Upload a named statement asset with exactly one of text or base64.", s.upload)
	tool(server, problemsWrite, "update_testset", "Upsert one group or a batch of tests by ordinal. Supply manual input or generator steps. Answers default to the main solution.", s.testset)
}

type draftPatch struct {
	target
	Meta       *metaPatch      `json:"meta,omitempty" jsonschema:"Patch problem metadata. Points grading derives max_score from the testset."`
	Statements []statementEdit `json:"statements,omitempty" jsonschema:"Patch LaTeX (not Markdown) sections per language. Empty strings clear sections. Limits and samples render from metadata/tests."`
	Checker    *checkerEdit    `json:"checker,omitempty" jsonschema:"Set a syslib standard checker or supply language and custom source."`
	Validators []validatorEdit `json:"validators,omitempty" jsonschema:"Upsert validator source by name. Empty groups apply to all tests."`
	Generators []programEdit   `json:"generators,omitempty" jsonschema:"Upsert named test generators."`
	Solutions  []solutionEdit  `json:"solutions,omitempty" jsonschema:"Upsert solution source and expectations by name. Role 'main' supplies generated answers."`
	Library    []libraryEdit   `json:"library,omitempty" jsonschema:"Set header content or auto_update=true for a system header such as testlib.h."`
}

func (s Services) updateDraft(ctx context.Context, in draftPatch) (result, error) {
	if in.Meta == nil && len(in.Statements) == 0 && in.Checker == nil && len(in.Validators) == 0 && len(in.Generators) == 0 && len(in.Solutions) == 0 && len(in.Library) == 0 {
		return nil, invalid("supply at least one draft change")
	}
	d, err := in.load(ctx, s)
	if err != nil {
		return nil, err
	}
	if in.Meta != nil {
		if err = in.Meta.apply(&d); err != nil {
			return nil, err
		}
	}
	for _, st := range in.Statements {
		if err = st.apply(&d); err != nil {
			return nil, err
		}
	}
	if in.Checker != nil {
		if err = in.Checker.apply(s, &d); err != nil {
			return nil, err
		}
	}
	for _, lib := range in.Library {
		if err = lib.apply(&d); err != nil {
			return nil, err
		}
	}
	for _, v := range in.Validators {
		if err = v.apply(s, &d); err != nil {
			return nil, err
		}
	}
	for _, g := range in.Generators {
		if err = g.apply(s, &d); err != nil {
			return nil, err
		}
	}
	for _, sol := range in.Solutions {
		if err = sol.apply(s, &d); err != nil {
			return nil, err
		}
	}
	return s.save(ctx, d)
}

func (s Services) save(ctx context.Context, d model.Draft) (result, error) {
	d.Normalize()
	saved, err := s.Drafts.SaveDraft(ctx, d.ProblemID, d.Revision, d)
	return revision(saved), err
}

func revision(d model.Draft) result { return result{"problem_id": d.ProblemID, "revision": d.Revision} }

func set[T any](dst *T, value *T) {
	if value != nil {
		*dst = *value
	}
}

type metaPatch struct {
	Tags       *[]string      `json:"tags,omitempty"`
	Difficulty *int           `json:"difficulty,omitempty" jsonschema:"100..3500 by 100 or 0 to clear"`
	Origin     *spec.Origin   `json:"origin,omitempty"`
	Title      *string        `json:"title,omitempty"`
	Type       *string        `json:"type,omitempty"`
	Grading    *string        `json:"grading,omitempty"`
	Memory     *int           `json:"memory_limit_mb,omitempty"`
	Time       *int           `json:"time_limit_ms,omitempty"`
	Rule       *spec.TimeRule `json:"time_rule,omitempty"`
	Derive     bool           `json:"derive_time_limit,omitempty"`
	Processes  *int           `json:"processes,omitempty"`
	Passes     *int           `json:"passes,omitempty"`
	Input      *string        `json:"input_file,omitempty"`
	Output     *string        `json:"output_file,omitempty"`
	Either     *bool          `json:"either_streams,omitempty"`
}

func (in metaPatch) apply(d *model.Draft) error {
	if in == (metaPatch{}) {
		return invalid("supply at least one metadata field")
	}
	if in.Derive && in.Time != nil {
		return invalid("choose derive_time_limit or time_limit_ms")
	}
	set(&d.Title, in.Title)
	set(&d.Tags, in.Tags)
	if in.Difficulty != nil {
		d.Difficulty = in.Difficulty
		if *in.Difficulty == 0 {
			d.Difficulty = nil
		}
	}
	if in.Origin != nil {
		d.Origin = in.Origin
		if in.Origin.Name == "" {
			d.Origin = nil
		}
	}
	set(&d.Type, in.Type)
	set(&d.Grading, in.Grading)
	set(&d.MemoryLimitMb, in.Memory)
	set(&d.Processes, in.Processes)
	set(&d.Passes, in.Passes)
	set(&d.InputFile, in.Input)
	set(&d.OutputFile, in.Output)
	set(&d.EitherStreams, in.Either)
	if in.Rule != nil {
		d.TimeRule = in.Rule
	}
	if in.Derive {
		d.TimeLimitMs = nil
	} else if in.Time != nil {
		d.TimeLimitMs = in.Time
	}
	return nil
}

type statementEdit struct {
	Language    string  `json:"language"`
	Title       *string `json:"title,omitempty"`
	Legend      *string `json:"legend,omitempty"`
	Input       *string `json:"input,omitempty"`
	Output      *string `json:"output,omitempty"`
	Interaction *string `json:"interaction,omitempty"`
	Scoring     *string `json:"scoring,omitempty"`
	Notes       *string `json:"notes,omitempty"`
	Tutorial    *string `json:"tutorial,omitempty"`
	PDF         *string `json:"pdf,omitempty"`
}

func (in statementEdit) apply(d *model.Draft) error {
	if in == (statementEdit{Language: in.Language}) {
		return invalid("supply a statement title or section")
	}
	st := d.Statement(in.Language)
	if st == nil {
		d.Statements = append(d.Statements, model.DraftStatement{Language: in.Language})
		st = &d.Statements[len(d.Statements)-1]
	}
	set(&st.Title, in.Title)
	set(&st.Legend, in.Legend)
	set(&st.Input, in.Input)
	set(&st.Output, in.Output)
	set(&st.Interaction, in.Interaction)
	set(&st.Scoring, in.Scoring)
	set(&st.Notes, in.Notes)
	set(&st.Tutorial, in.Tutorial)
	set(&st.PDF, in.PDF)
	return nil
}

type checkerEdit struct {
	Standard string `json:"standard,omitempty"`
	Source   string `json:"source,omitempty"`
	Language string `json:"language,omitempty"`
}

func (in checkerEdit) apply(s Services, d *model.Draft) error {
	if (in.Standard == "") == (in.Source == "") {
		return invalid("supply either standard or custom source")
	}
	if in.Standard != "" {
		in.Language = cmp.Or(in.Language, s.Languages.ForPath("checker.cpp"))
	}
	if d.Checker == nil {
		d.Checker = &model.DraftChecker{}
	}
	d.Checker.Standard, d.Checker.Source, d.Checker.Language = in.Standard, in.Source, in.Language
	d.Checker.DraftJury = model.DraftJury{}
	return nil
}

type programEdit struct {
	Name     string `json:"name"`
	Language string `json:"language"`
	Source   string `json:"source"`
}

// normalizedName strips a redundant language extension (e.g. "main.cpp" -> "main")
// so exported gfmt paths do not end up with doubled extensions like main.cpp.cpp.
func (in programEdit) normalizedName(s Services) string {
	name := in.Name
	if s.Languages == nil || in.Language == "" {
		return name
	}
	lang, err := s.Languages.Lookup(in.Language)
	if err != nil {
		return name
	}
	lower := strings.ToLower(name)
	for _, ext := range lang.Extensions {
		suffix := "." + ext
		if strings.HasSuffix(lower, suffix) && len(name) > len(suffix) {
			return name[:len(name)-len(suffix)]
		}
	}
	return name
}

func (in programEdit) write(name string, p *model.DraftNamedProgram) error {
	if strings.TrimSpace(in.Source) == "" {
		return invalid("provide nonempty program source")
	}
	p.Name, p.Language, p.Source = name, in.Language, in.Source
	return nil
}

func (in programEdit) apply(s Services, d *model.Draft) error {
	name := in.normalizedName(s)
	p := d.Generator(name)
	if p == nil {
		d.Generators = append(d.Generators, model.DraftNamedProgram{})
		p = &d.Generators[len(d.Generators)-1]
	}
	return in.write(name, p)
}

type validatorEdit struct {
	programEdit
	Groups  []uuid.UUID `json:"groups,omitempty"`
	Adapter *string     `json:"adapter,omitempty"`
	Args    []string    `json:"args,omitempty"`
}

func (in validatorEdit) apply(s Services, d *model.Draft) error {
	name := in.normalizedName(s)
	i := 0
	for i < len(d.Validators) && d.Validators[i].Name != name {
		i++
	}
	if i == len(d.Validators) {
		d.Validators = append(d.Validators, model.DraftValidator{})
	}
	v := &d.Validators[i]
	if err := in.write(name, &v.DraftNamedProgram); err != nil {
		return err
	}
	if in.Groups != nil {
		v.Groups = in.Groups
	}
	set(&v.Adapter, in.Adapter)
	if in.Args != nil {
		v.Args = in.Args
	}
	return nil
}

type solutionEdit struct {
	programEdit
	Role     string        `json:"role,omitempty" jsonschema:"main, accepted, wa, tl or another verdict"`
	Verdicts []string      `json:"verdicts,omitempty" jsonschema:"Explicit expectations. Empty excludes this solution from builds."`
	Points   *points.Value `json:"points,omitempty"`
}

func (in solutionEdit) apply(s Services, d *model.Draft) error {
	name := in.normalizedName(s)
	p := d.Solution(name)
	if p == nil {
		d.Solutions = append(d.Solutions, model.DraftSolution{Verdicts: []string{"OK"}})
		p = &d.Solutions[len(d.Solutions)-1]
	}
	if err := in.write(name, &p.DraftNamedProgram); err != nil {
		return err
	}
	if in.Role != "" {
		role := strings.ToUpper(in.Role)
		if role == "MAIN" {
			d.MainSolution = &p.Name
			role = "OK"
		} else if d.MainSolution != nil && *d.MainSolution == name {
			d.MainSolution = nil
		}
		switch role {
		case "ACCEPTED":
			role = "OK"
		case "TL":
			role = "TLE"
		}
		p.Verdicts = []string{role}
		p.Points = nil
	}
	if in.Verdicts != nil {
		p.Verdicts = in.Verdicts
	}
	if in.Points != nil {
		p.Points = in.Points
	}
	return nil
}

type libraryEdit struct {
	Name    string  `json:"name"`
	Content *string `json:"content,omitempty"`
	Auto    bool    `json:"auto_update,omitempty"`
}

func (in libraryEdit) apply(d *model.Draft) error {
	if in.Auto == (in.Content != nil) {
		return invalid("supply content or set auto_update to true")
	}
	if d.Library == nil {
		d.Library = model.DraftFiles{}
	}
	f := model.DraftLibraryFile{AutoUpdate: in.Auto}
	set(&f.Content, in.Content)
	d.Library[in.Name] = f
	return nil
}

func (s Services) upload(ctx context.Context, in struct {
	target
	Name   string  `json:"name"`
	Text   *string `json:"text,omitempty"`
	Base64 *string `json:"base64,omitempty"`
}) (result, error) {
	if !model.ValidFileName(in.Name) || (in.Text == nil) == (in.Base64 == nil) {
		return nil, invalid("provide a valid asset name and exactly one of text or base64")
	}
	d, err := in.load(ctx, s)
	if err != nil {
		return nil, err
	}
	var body io.Reader
	if in.Base64 != nil {
		b, err := base64.StdEncoding.DecodeString(*in.Base64)
		if err != nil {
			return nil, invalid("invalid base64 data")
		}
		body = bytes.NewReader(b)
	} else {
		body = strings.NewReader(*in.Text)
	}
	saved, err := s.Drafts.Upload(ctx, d.ProblemID, d.Revision, model.UploadChange{AssetName: in.Name}, map[string]io.Reader{"asset": body})
	return revision(saved), err
}
