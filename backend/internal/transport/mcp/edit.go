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
	tool(server, problemsWrite, "preview_statement", "Render the saved statement and report HTML sections and sample counts.", s.preview)
	edit[meta](s, server, "update_problem_meta", "Patch problem metadata. Points grading derives max_score from the testset.")
	edit[statementEdit](s, server, "upsert_statement", "Patch LaTeX (not Markdown) sections for one statement language. Empty strings clear sections. Limits and samples render from metadata/tests.")
	edit[checker](s, server, "set_checker", "Set a syslib standard checker or supply language and custom source.")
	edit[validator](s, server, "upsert_validator", "Replace validator source by name. Empty groups apply to all tests.")
	edit[program](s, server, "upsert_generator", "Create or replace a named test generator.")
	edit[solution](s, server, "upsert_solution", "Set solution source and expectations by name. main supplies generated answers.")
	edit[library](s, server, "set_library_file", "Set header content or select auto_update for a system header such as testlib.h.")
	tool(server, problemsWrite, "upload_problem_file", "Upload a named statement asset with exactly one of text or base64.", s.upload)
	tool(server, problemsWrite, "update_testset", "Upsert one group or test by ordinal per call. Supply manual input or generator steps. Answers default to the main solution.", s.testset)
}

type change interface {
	load(context.Context, Services) (model.Draft, error)
	apply(Services, *model.Draft) error
}

func edit[T change](s Services, server *sdk.Server, name, description string) {
	tool(server, problemsWrite, name, description, func(ctx context.Context, in T) (result, error) {
		d, err := in.load(ctx, s)
		if err != nil {
			return nil, err
		}
		if err = in.apply(s, &d); err != nil {
			return nil, err
		}
		return s.save(ctx, d)
	})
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

type meta struct {
	Tags       *[]string    `json:"tags,omitempty"`
	Difficulty *int         `json:"difficulty,omitempty" jsonschema:"100..3500 by 100 or 0 to clear"`
	Origin     *spec.Origin `json:"origin,omitempty"`
	target
	Title     *string        `json:"title,omitempty"`
	Type      *string        `json:"type,omitempty"`
	Grading   *string        `json:"grading,omitempty"`
	Memory    *int           `json:"memory_limit_mb,omitempty"`
	Time      *int           `json:"time_limit_ms,omitempty"`
	Rule      *spec.TimeRule `json:"time_rule,omitempty"`
	Derive    bool           `json:"derive_time_limit,omitempty"`
	Processes *int           `json:"processes,omitempty"`
	Passes    *int           `json:"passes,omitempty"`
	Input     *string        `json:"input_file,omitempty"`
	Output    *string        `json:"output_file,omitempty"`
	Either    *bool          `json:"either_streams,omitempty"`
}

func (in meta) apply(_ Services, d *model.Draft) error {
	if in == (meta{target: in.target}) {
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
	target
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

func (in statementEdit) apply(_ Services, d *model.Draft) error {
	if in == (statementEdit{target: in.target, Language: in.Language}) {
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

type checker struct {
	target
	Standard string `json:"standard,omitempty"`
	Source   string `json:"source,omitempty"`
	Language string `json:"language,omitempty"`
}

func (in checker) apply(s Services, d *model.Draft) error {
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

type program struct {
	target
	Name     string `json:"name"`
	Language string `json:"language"`
	Source   string `json:"source"`
}

// normalizedName strips a redundant language extension (e.g. "main.cpp" -> "main")
// so exported gfmt paths do not end up with doubled extensions like main.cpp.cpp.
func (in program) normalizedName(s Services) string {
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

func (in program) write(name string, p *model.DraftNamedProgram) error {
	if strings.TrimSpace(in.Source) == "" {
		return invalid("provide nonempty program source")
	}
	p.Name, p.Language, p.Source = name, in.Language, in.Source
	return nil
}

func (in program) apply(s Services, d *model.Draft) error {
	name := in.normalizedName(s)
	p := d.Generator(name)
	if p == nil {
		d.Generators = append(d.Generators, model.DraftNamedProgram{})
		p = &d.Generators[len(d.Generators)-1]
	}
	return in.write(name, p)
}

type validator struct {
	program
	Groups  []uuid.UUID `json:"groups,omitempty"`
	Adapter *string     `json:"adapter,omitempty"`
	Args    []string    `json:"args,omitempty"`
}

func (in validator) apply(s Services, d *model.Draft) error {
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

type solution struct {
	program
	Role     string        `json:"role,omitempty" jsonschema:"main, accepted, wa, tl or another verdict"`
	Verdicts []string      `json:"verdicts,omitempty" jsonschema:"Explicit expectations. Empty excludes this solution from builds."`
	Points   *points.Value `json:"points,omitempty"`
}

func (in solution) apply(s Services, d *model.Draft) error {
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

type library struct {
	target
	Name    string  `json:"name"`
	Content *string `json:"content,omitempty"`
	Auto    bool    `json:"auto_update,omitempty"`
}

func (in library) apply(_ Services, d *model.Draft) error {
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
