package problemsmodel

import (
	"cmp"
	"fmt"
	"iter"
	"maps"
	"math"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
	"uuid"

	"github.com/brawler2011/gate/backend/pkg"
	"github.com/brawler2011/gate/backend/pkg/bytesize"
	"github.com/brawler2011/gate/backend/pkg/formats/spec"
	"github.com/brawler2011/gate/backend/pkg/points"
	"github.com/brawler2011/gate/backend/pkg/sandbox"
	"github.com/brawler2011/gate/backend/pkg/statement"
	"github.com/brawler2011/gate/backend/pkg/syslib"
)

// Draft holds typed entries; package paths are assigned only during build, import and export.
type Draft struct {
	ProblemID uuid.UUID `json:"problem_id"`
	Revision  int64     `json:"revision"`
	Title     string    `json:"title"`
	ShortName string    `json:"short_name"`
	Type      string    `json:"type"`
	Grading   string    `json:"grading"`
	// TimeLimitMs is nil when the build derives it by TimeRule.
	TimeLimitMs   *int          `json:"time_limit_ms"`
	MemoryLimitMb int           `json:"memory_limit_mb"`
	MaxScore      *points.Value `json:"max_score"`
	DraftContent
}

// DraftContent is stored as one document; catalog-query fields remain separate columns.
type DraftContent struct {
	// TimeRule makes the build check the time limit against the solutions' run times, or derive a missing one.
	TimeRule     *spec.TimeRule      `json:"time_rule"`
	Checker      *DraftChecker       `json:"checker"`
	Interactor   *DraftInteractor    `json:"interactor"`
	Validators   []DraftValidator    `json:"validators"`
	Generators   []DraftNamedProgram `json:"generators"`
	Solutions    []DraftSolution     `json:"solutions"`
	MainSolution *string             `json:"main_solution"`
	Library      DraftFiles          `json:"library"`
	// Graders are linked with every solution; only languages that compile one of them can be submitted.
	Graders []DraftFile `json:"graders"`
	// SolutionName is the module or class name under which graders import the solution; languages that need it are unavailable while it is empty.
	SolutionName string `json:"solution_name"`
	// Attachments are given to participants with the statement.
	Attachments []DraftFile      `json:"attachments"`
	Statements  []DraftStatement `json:"statements"`
	Assets      []DraftAsset     `json:"assets"`
	// Testset is the root group of every test.
	Testset DraftGroup  `json:"testset"`
	Tests   []DraftTest `json:"tests"`
	// Solutions read InputFile and write OutputFile instead of a standard stream when the name is set.
	InputFile  string `json:"input_file"`
	OutputFile string `json:"output_file"`
	// EitherStreams also lets solutions use the standard stream of a named file.
	EitherStreams bool `json:"either_streams"`
	// Processes is the number of solution copies a communication problem runs at once; 0 for other types.
	Processes int `json:"processes"`
	// Passes is the most runs of a multi-pass problem's solution on a test; 0 for single-pass problems.
	Passes int `json:"passes"`
}

type DraftProgram struct {
	Language string `json:"language"`
	Source   string `json:"source"`
	// Files compile with the program over the library, so a file of a library name replaces that library file for it.
	Files DraftFiles `json:"files"`
}

// DraftJury is how a checker, interactor or validator runs. With Adapter set, a system adapter for its role runs the program,
// which is of another format; Args follow testlib's own arguments and only adapters take them.
type DraftJury struct {
	Adapter string   `json:"adapter"`
	Args    []string `json:"args"`
}

type DraftInteractor struct {
	DraftProgram
	DraftJury
}

// DraftChecker uses the current system source when Standard names a checker and Source is empty.
type DraftChecker struct {
	DraftProgram
	DraftJury
	Standard string             `json:"standard"`
	Tests    []DraftCheckerTest `json:"tests"`
}

// Text returns the standard checker source when Standard is set, or the custom source otherwise.
func (c *DraftChecker) Text() string {
	if checker, ok := syslib.LookupChecker(c.Standard); ok {
		return checker.Content
	}
	return c.Source
}

// ProgramFiles returns the checker's own files, supplying system headers for standard checkers so a draft library cannot override them.
func (c *DraftChecker) ProgramFiles() DraftFiles {
	checker, ok := syslib.LookupChecker(c.Standard)
	if !ok || len(checker.Headers) == 0 {
		return c.Files
	}
	files := DraftFiles{}
	maps.Copy(files, c.Files)
	for name, content := range checker.Headers {
		files[name] = DraftLibraryFile{Content: content}
	}
	return files
}

// DraftNamedProgram names are unique within a role and become package file stems.
type DraftNamedProgram struct {
	Name string `json:"name"`
	DraftProgram
}

// DraftValidator checks the tests of the listed groups and their subgroups, or every test when the list is empty.
type DraftValidator struct {
	DraftNamedProgram
	DraftJury
	Groups []uuid.UUID          `json:"groups"`
	Tests  []DraftValidatorTest `json:"tests"`
}

// Validates reports whether v checks the tests held directly by group.
func (d *Draft) Validates(v *DraftValidator, group uuid.UUID) bool {
	if len(v.Groups) == 0 {
		return true
	}
	for _, g := range d.GroupPath(group) {
		if slices.Contains(v.Groups, g.ID) {
			return true
		}
	}
	return false
}

// DraftFiles maps file names to files, so a name occurs once.
type DraftFiles map[string]DraftLibraryFile

// DraftLibraryFile stores no content when AutoUpdate selects the current system library or ObjectID holds a binary file, such as a jar.
type DraftLibraryFile struct {
	Content    string     `json:"content"`
	AutoUpdate bool       `json:"auto_update"`
	ObjectID   *uuid.UUID `json:"object_id"`
}

func (f DraftLibraryFile) Text(name string) string {
	if system, ok := syslib.Lookup(name); ok && f.AutoUpdate {
		return system.Content
	}
	return f.Content
}

// Programs visits every program of the draft by its JSON pointer.
func (d *Draft) Programs(f func(at string, p *DraftProgram)) {
	if d.Checker != nil {
		f("/checker", &d.Checker.DraftProgram)
	}
	if d.Interactor != nil {
		f("/interactor", &d.Interactor.DraftProgram)
	}
	for i := range d.Validators {
		f(fmt.Sprintf("/validators/%d", i), &d.Validators[i].DraftProgram)
	}
	for i := range d.Generators {
		f(fmt.Sprintf("/generators/%d", i), &d.Generators[i].DraftProgram)
	}
	for i := range d.Solutions {
		f(fmt.Sprintf("/solutions/%d", i), &d.Solutions[i].DraftProgram)
	}
}

// FilePointer escapes a file name as a JSON pointer token.
func FilePointer(at, name string) string {
	return at + "/" + strings.NewReplacer("~", "~0", "/", "~1").Replace(name)
}

type DraftFile struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

// GraderFiles is nil for a problem without graders, so solutions compile alone.
func (d *Draft) GraderFiles() *sandbox.Graders {
	if len(d.Graders) == 0 {
		return nil
	}
	files := map[string][]byte{}
	for _, f := range d.Graders {
		files[f.Name] = []byte(f.Content)
	}
	return &sandbox.Graders{Files: files, Solution: d.SolutionName}
}

func (d *Draft) GraderNames() []string {
	names := make([]string, len(d.Graders))
	for i, f := range d.Graders {
		names[i] = f.Name
	}
	return names
}

type DraftStatement struct {
	Language string `json:"language"`
	// Empty shows the problem title.
	Title       string `json:"title"`
	Legend      string `json:"legend"`
	Input       string `json:"input"`
	Output      string `json:"output"`
	Notes       string `json:"notes"`
	Interaction string `json:"interaction"`
	Scoring     string `json:"scoring"`
	// Tutorial is shown on the site only, as contest settings allow; statement PDFs leave it out.
	Tutorial string `json:"tutorial"`
	// PDF names a PDF asset holding the whole statement instead of LaTeX sections.
	PDF string `json:"pdf,omitempty"`
}

type DraftAsset struct {
	Name     string    `json:"name"`
	ObjectID uuid.UUID `json:"object_id"`
}

// DraftGroup scores its tests and subgroups; tests name their group by ID. Only the testset root is unnamed.
type DraftGroup struct {
	ID uuid.UUID `json:"id"`
	// Validators get --group with a non-empty name, as Polygon passes it only for grouped tests.
	Name string `json:"name"`
	// Aggregate is a spec.Aggregations entry over the tests and subgroups, taken in the order of their first tests.
	Aggregate string `json:"aggregate"`
	// StopOnFailure leaves the results after the first failed test or subgroup out of the score.
	StopOnFailure bool `json:"stop_on_failure"`
	// Requires lists groups that must pass completely, their own requirements included, for this group to score.
	Requires []uuid.UUID `json:"requires"`
	Feedback string      `json:"feedback"`
	// CheckerArgs follow those of the checker or interactor on the group's own tests; ValidatorArgs those of ICPC validators.
	CheckerArgs   []string     `json:"checker_args"`
	ValidatorArgs []string     `json:"validator_args"`
	Groups        []DraftGroup `json:"groups"`
}

// All yields the group and its subgroups, parents first.
func (g *DraftGroup) All() iter.Seq[*DraftGroup] {
	return func(yield func(*DraftGroup) bool) { g.walk(yield) }
}

func (g *DraftGroup) walk(yield func(*DraftGroup) bool) bool {
	if !yield(g) {
		return false
	}
	for i := range g.Groups {
		if !g.Groups[i].walk(yield) {
			return false
		}
	}
	return true
}

type DraftTest struct {
	Points  points.Value `json:"points"`
	ID      uuid.UUID    `json:"id"`
	Ordinal int          `json:"ordinal"`
	GroupID uuid.UUID    `json:"group_id"`
	Sample  bool         `json:"sample"`
	Pretest bool         `json:"pretest"`
	Input   DraftInput   `json:"input"`
	Answer  DraftAnswer  `json:"answer"`
	// The statement shows these instead of the sample's files; an interactive sample without StatementInput is not shown.
	StatementInput  *string `json:"statement_input"`
	StatementOutput *string `json:"statement_output"`
}

type DraftInput struct {
	Mode     string     `json:"mode"`
	ObjectID *uuid.UUID `json:"object_id"`
	// Key identifies the author-controlled recipe that produced ObjectID.
	Key string `json:"key"`
	// Steps run connected by pipes, each step reading the previous one's output.
	Steps []DraftStep `json:"steps"`
	// File names the file the run writes as the input, instead of the last step's output.
	File string `json:"file"`
}

type DraftStep struct {
	Generator string `json:"generator"`
	// Args are the full argv after the generator's name; testlib derives its random seed from them.
	Args []string `json:"args"`
}

// MaxSteps bounds a generator pipeline.
const MaxSteps = 8

type DraftAnswer struct {
	Mode     string     `json:"mode"`
	ObjectID *uuid.UUID `json:"object_id"`
	Solution *string    `json:"solution"`
}

type BuildSnapshot struct {
	OrganizationID uuid.UUID   `json:"organization_id"`
	Draft          Draft       `json:"draft"`
	Limits         BuildLimits `json:"limits"`
	// InputObjects is derived from Draft, never accepted from the caller.
	InputObjects []uuid.UUID `json:"input_objects"`
}

type BuildLimits struct {
	DiskBytes       bytesize.Size `json:"disk_bytes" yaml:"disk_bytes"`
	FileCount       int           `json:"file_count" yaml:"file_count"`
	ObjectBytes     bytesize.Size `json:"object_bytes" yaml:"object_bytes"`
	TestOutputBytes bytesize.Size `json:"test_output_bytes" yaml:"test_output_bytes"`
	// Every run's wall-clock limit is its CPU limit times this factor.
	WallFactor int `json:"wall_factor" yaml:"wall_factor"`
	// TimeCeiling bounds accepted solutions while a build derives the time limit from their run times.
	TimeCeiling time.Duration         `json:"time_ceiling" yaml:"time_ceiling"`
	Compile     sandbox.FileRunLimits `json:"compile" yaml:"compile"`
	Auxiliary   sandbox.FileRunLimits `json:"auxiliary" yaml:"auxiliary"`
	// Typesetting runs in its own sandbox, outside build snapshots.
	Typeset sandbox.FileRunLimits `json:"-" yaml:"typeset"`
}

// WithCPU sets a run's CPU limit and the wall-clock limit that follows from it.
func (l BuildLimits) WithCPU(r sandbox.FileRunLimits, cpu time.Duration) sandbox.FileRunLimits {
	r.CPU, r.Wall = cpu, time.Duration(l.WallFactor)*cpu
	return r
}

// DeriveWalls sets the wall-clock limits of the configured runs.
func (l *BuildLimits) DeriveWalls() {
	for _, r := range []*sandbox.FileRunLimits{&l.Compile, &l.Auxiliary, &l.Typeset} {
		*r = l.WithCPU(*r, r.CPU)
	}
}

// Solution limits a solution's run on a test.
func (l BuildLimits) Solution(timeLimit time.Duration, memory bytesize.Size) sandbox.FileRunLimits {
	r := l.WithCPU(l.Auxiliary, timeLimit)
	r.Memory, r.Output = memory, l.TestOutputBytes
	return r
}

// DraftQuotas counts library files and assets as Files, and programs as Components.
type DraftQuotas struct {
	FileBytes  bytesize.Size `yaml:"file_bytes"`
	TextBytes  bytesize.Size `yaml:"text_bytes"`
	Files      int           `yaml:"files"`
	Tests      int           `yaml:"tests"`
	Components int           `yaml:"components"`
	Groups     int           `yaml:"groups"`
}

var StatementSections = []string{"legend", "input", "output", "notes", "interaction", "scoring", "tutorial"}

func (s *DraftStatement) Section(name string) *string {
	switch name {
	case "legend":
		return &s.Legend
	case "input":
		return &s.Input
	case "output":
		return &s.Output
	case "notes":
		return &s.Notes
	case "interaction":
		return &s.Interaction
	case "scoring":
		return &s.Scoring
	case "tutorial":
		return &s.Tutorial
	}
	return nil
}

// TrimStatements drops trailing whitespace, as the import does, so an exported draft imports back unchanged.
func (d *Draft) TrimStatements() {
	for i := range d.Statements {
		d.Statements[i].Title = strings.TrimSpace(d.Statements[i].Title)
		for _, name := range StatementSections {
			section := d.Statements[i].Section(name)
			*section = strings.TrimRightFunc(*section, unicode.IsSpace)
		}
	}
}

func (d *Draft) Streams() sandbox.Streams {
	return sandbox.Streams{Input: d.InputFile, Output: d.OutputFile, Either: d.EitherStreams}
}

func (d *Draft) Statement(language string) *DraftStatement {
	for i := range d.Statements {
		if d.Statements[i].Language == language {
			return &d.Statements[i]
		}
	}
	return nil
}

func findProgram(list []DraftNamedProgram, name string) *DraftNamedProgram {
	for i := range list {
		if list[i].Name == name {
			return &list[i]
		}
	}
	return nil
}

func (d *Draft) Generator(name string) *DraftNamedProgram { return findProgram(d.Generators, name) }

func (d *Draft) Solution(name string) *DraftSolution {
	for i := range d.Solutions {
		if d.Solutions[i].Name == name {
			return &d.Solutions[i]
		}
	}
	return nil
}

func (d *Draft) Group(id uuid.UUID) *DraftGroup {
	path := d.GroupPath(id)
	if len(path) == 0 {
		return nil
	}
	return path[len(path)-1]
}

// GroupPath lists the groups from the root down to the one with id; it is empty for an unknown id.
func (d *Draft) GroupPath(id uuid.UUID) []*DraftGroup {
	var find func(*DraftGroup) []*DraftGroup
	find = func(g *DraftGroup) []*DraftGroup {
		if g.ID == id {
			return []*DraftGroup{g}
		}
		for i := range g.Groups {
			if path := find(&g.Groups[i]); path != nil {
				return append([]*DraftGroup{g}, path...)
			}
		}
		return nil
	}
	return find(&d.Testset)
}

func (d *Draft) ValidatorPrograms() []DraftNamedProgram {
	programs := make([]DraftNamedProgram, len(d.Validators))
	for i := range d.Validators {
		programs[i] = d.Validators[i].DraftNamedProgram
	}
	return programs
}

func (d *Draft) SolutionPrograms() []DraftNamedProgram {
	programs := make([]DraftNamedProgram, len(d.Solutions))
	for i := range d.Solutions {
		programs[i] = d.Solutions[i].DraftNamedProgram
	}
	return programs
}

// Normalize keeps absent lists from serializing as null in the contract.
func (d *Draft) Normalize() {
	empty := func(list *[]DraftNamedProgram) {
		if *list == nil {
			*list = []DraftNamedProgram{}
		}
	}
	if d.Validators == nil {
		d.Validators = []DraftValidator{}
	}
	for i := range d.Validators {
		if d.Validators[i].Groups == nil {
			d.Validators[i].Groups = []uuid.UUID{}
		}
		if d.Validators[i].Tests == nil {
			d.Validators[i].Tests = []DraftValidatorTest{}
		}
	}
	if d.Checker != nil && d.Checker.Tests == nil {
		d.Checker.Tests = []DraftCheckerTest{}
	}
	for _, j := range d.juries() {
		if j.Args == nil {
			j.Args = []string{}
		}
	}
	empty(&d.Generators)
	if d.Solutions == nil {
		d.Solutions = []DraftSolution{}
	}
	for i := range d.Solutions {
		if d.Solutions[i].Verdicts == nil {
			d.Solutions[i].Verdicts = []string{}
		}
	}
	if d.Library == nil {
		d.Library = DraftFiles{}
	}
	d.Programs(func(_ string, p *DraftProgram) {
		if p.Files == nil {
			p.Files = DraftFiles{}
		}
	})
	for _, files := range []*[]DraftFile{&d.Graders, &d.Attachments} {
		if *files == nil {
			*files = []DraftFile{}
		}
	}
	if d.Statements == nil {
		d.Statements = []DraftStatement{}
	}
	if d.Assets == nil {
		d.Assets = []DraftAsset{}
	}
	// A new draft's testset takes the problem's ID, so every read of it names the same group.
	if d.Testset.ID == uuid.Nil() {
		d.Testset.ID = d.ProblemID
	}
	for g := range d.Testset.All() {
		for _, list := range []*[]string{&g.CheckerArgs, &g.ValidatorArgs} {
			if *list == nil {
				*list = []string{}
			}
		}
		if g.Requires == nil {
			g.Requires = []uuid.UUID{}
		}
		if g.Groups == nil {
			g.Groups = []DraftGroup{}
		}
		g.Aggregate = cmp.Or(g.Aggregate, "sum")
		g.Feedback = cmp.Or(g.Feedback, "complete")
	}
	if d.Tests == nil {
		d.Tests = []DraftTest{}
	}
	for i := range d.Tests {
		in := &d.Tests[i].Input
		if in.Steps == nil {
			in.Steps = []DraftStep{}
		}
		for j := range in.Steps {
			if in.Steps[j].Args == nil {
				in.Steps[j].Args = []string{}
			}
		}
	}
}

func ValidFileName(name string) bool {
	if name == "" || name == "." || name == ".." || len(name) > 255 || !utf8.ValidString(name) || strings.ContainsAny(name, `/\`) {
		return false
	}
	return !strings.ContainsFunc(name, unicode.IsControl)
}

var (
	generationKey = regexp.MustCompile(`^[0-9a-f]{64}$`)
	languageKey   = regexp.MustCompile(`^[a-z0-9][a-z0-9+_.-]{0,31}$`)
)

// EachObject visits every stored object reference with a description of it; f may replace the ID.
func (d *Draft) EachObject(f func(ref string, id *uuid.UUID)) {
	for i := range d.Tests {
		t := &d.Tests[i]
		if t.Input.ObjectID != nil {
			f(fmt.Sprintf("test %d input", t.Ordinal), t.Input.ObjectID)
		}
		if t.Answer.ObjectID != nil {
			f(fmt.Sprintf("test %d answer", t.Ordinal), t.Answer.ObjectID)
		}
	}
	for i := range d.Assets {
		f(fmt.Sprintf("asset %q", d.Assets[i].Name), &d.Assets[i].ObjectID)
	}
	objects := func(what string, files DraftFiles) {
		for _, name := range slices.Sorted(maps.Keys(files)) {
			if file := files[name]; file.ObjectID != nil {
				f(fmt.Sprintf("%s %q", what, name), file.ObjectID)
				files[name] = file
			}
		}
	}
	objects("library file", d.Library)
	d.Programs(func(at string, p *DraftProgram) { objects("file of "+at+":", p.Files) })
	if d.Checker != nil {
		for i := range d.Checker.Tests {
			t := &d.Checker.Tests[i]
			f(fmt.Sprintf("checker test %d input", i+1), &t.Input)
			f(fmt.Sprintf("checker test %d output", i+1), &t.Output)
			f(fmt.Sprintf("checker test %d answer", i+1), &t.Answer)
		}
	}
	for _, v := range d.Validators {
		for i := range v.Tests {
			f(fmt.Sprintf("validator %s test %d input", v.Name, i+1), &v.Tests[i].Input)
		}
	}
}

func (d *Draft) InputObjects() []uuid.UUID {
	ids := make(map[uuid.UUID]struct{})
	d.EachObject(func(_ string, id *uuid.UUID) { ids[*id] = struct{}{} })
	result := make([]uuid.UUID, 0, len(ids))
	for id := range ids {
		result = append(result, id)
	}
	slices.SortFunc(result, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	return result
}

const maxFieldErrors = 50

type validation struct{ errs pkg.FieldErrors }

func (v *validation) fail(pointer string, code *pkg.Error, params map[string]any, format string, args ...any) {
	if len(v.errs) < maxFieldErrors {
		v.errs = append(v.errs, pkg.FieldError{Pointer: pointer, Code: code.Code, Params: params, Message: fmt.Sprintf(format, args...)})
	}
}

func value(x any) map[string]any { return map[string]any{"value": x} }

// with names the field that the failing one contradicts.
func with(pointer string) map[string]any { return map[string]any{"with": pointer} }

func maximum(n any) map[string]any { return map[string]any{"max": n} }

func positive() map[string]any { return map[string]any{"min": 1} }

// name reports an invalid or repeated file or program name.
func (v *validation) name(pointer, name string, valid bool, seen map[string]bool) {
	switch {
	case !valid:
		v.fail(pointer, pkg.ErrFormat, nil, "invalid name %q", name)
	case seen[name]:
		v.fail(pointer, pkg.ErrDuplicate, value(name), "duplicate name %q", name)
	}
	seen[name] = true
}

func (v *validation) title(pointer, title string) {
	if !utf8.ValidString(title) {
		v.fail(pointer, pkg.ErrNotUTF8, nil, "title must be UTF-8")
	}
	if len(title) > 1024 {
		v.fail(pointer, pkg.ErrLength, maximum(1024), "title exceeds 1024 bytes")
	}
}

// identity checks the ID and ordinal of a test.
func (v *validation) identity(at string, id uuid.UUID, seenID bool, ordinal int, seenOrdinal bool) {
	switch {
	case id == uuid.Nil():
		v.fail(at+"/id", pkg.ErrRequired, nil, "ID is missing")
	case seenID:
		v.fail(at+"/id", pkg.ErrDuplicate, nil, "ID is not unique")
	}
	switch {
	case ordinal <= 0:
		v.fail(at+"/ordinal", pkg.ErrRange, positive(), "ordinal must be positive")
	case seenOrdinal:
		v.fail(at+"/ordinal", pkg.ErrDuplicate, value(ordinal), "ordinal is not unique")
	}
}

func (v *validation) err() error {
	if len(v.errs) == 0 {
		return nil
	}
	return v.errs
}

// Validate allows incomplete drafts; violations return pkg.FieldErrors.
func (d *Draft) Validate(q DraftQuotas) error {
	v := &validation{}
	d.validate(v, q)
	return v.err()
}

// ValidateBuild requires complete selections.
func (d *Draft) ValidateBuild(q DraftQuotas, languages map[string]sandbox.Language) error {
	v := &validation{}
	d.validate(v, q)
	d.eachProgram(func(at string, p DraftProgram) {
		if _, ok := languages[p.Language]; !ok {
			v.fail(at+"/language", pkg.ErrUnknown, value(p.Language), "language %q is unavailable in the toolchain", p.Language)
		}
	})
	if d.Checker != nil && d.Checker.Standard != "" && !slices.Contains(languages[d.Checker.Language].Extensions, "cpp") {
		v.fail("/checker/language", pkg.ErrInconsistent, with("/checker/standard"), "a standard checker compiles as C++")
	}
	if len(d.Graders) > 0 {
		graders := d.GraderNames()
		graded := false
		for _, lang := range languages {
			graded = graded || lang.Graded(graders, d.SolutionName)
		}
		if !graded {
			v.fail("/graders", pkg.ErrInconsistent, nil, "no language compiles a solution with these graders")
		}
		if d.MainSolution == nil {
			v.fail("/main_solution", pkg.ErrRequired, with("/graders"), "a problem with graders needs a main solution, whose build checks that they compile")
		}
		for i, s := range d.Solutions {
			if lang, ok := languages[s.Language]; ok && !lang.Graded(graders, d.SolutionName) {
				v.fail(fmt.Sprintf("/solutions/%d/language", i), pkg.ErrInconsistent, with("/graders"), "language %q does not compile with the graders", s.Language)
			}
		}
	}
	if d.Type == "output-only" {
		for i, f := range d.Attachments {
			// Inputs share the participants' archive as <ordinal>.in.
			if strings.HasSuffix(f.Name, ".in") {
				v.fail(fmt.Sprintf("/attachments/%d/name", i), pkg.ErrInconsistent, with("/type"), "an output-only problem's attachments cannot end in .in")
			}
		}
	}
	if !spec.Interactive(d.Type) && d.Checker == nil {
		v.fail("/checker", pkg.ErrRequired, nil, "checker is required")
	}
	if spec.Interactive(d.Type) && d.Interactor == nil {
		v.fail("/interactor", pkg.ErrRequired, nil, "interactor is required")
	}
	if spec.Interactive(d.Type) && d.MainSolution == nil {
		v.fail("/main_solution", pkg.ErrRequired, nil, "interactive problem requires a main solution")
	}
	if d.Passes > 0 && d.MainSolution == nil {
		v.fail("/main_solution", pkg.ErrRequired, nil, "multi-pass problem requires a main solution")
	}
	if strings.TrimSpace(d.Title) == "" {
		v.fail("/title", pkg.ErrRequired, nil, "title is required")
	}
	if len(d.Tests) == 0 {
		v.fail("/tests", pkg.ErrRequired, nil, "at least one test is required")
	}
	return v.err()
}

func (d *Draft) validate(v *validation, q DraftQuotas) {
	if d.ProblemID == uuid.Nil() {
		v.fail("/problem_id", pkg.ErrRequired, nil, "problem ID is required")
	}
	if d.Revision < 1 {
		v.fail("/revision", pkg.ErrRange, positive(), "revision must be positive")
	}
	v.title("/title", d.Title)
	if d.ShortName == "" {
		v.fail("/short_name", pkg.ErrRequired, nil, "short name is required")
	}
	if len(d.ShortName) > 128 {
		v.fail("/short_name", pkg.ErrLength, maximum(128), "short name exceeds 128 bytes")
	}
	if !slices.Contains(spec.ProblemTypes, d.Type) {
		v.fail("/type", pkg.ErrUnknown, value(d.Type), "invalid problem type %q", d.Type)
	}
	if !slices.Contains(spec.Gradings, d.Grading) {
		v.fail("/grading", pkg.ErrUnknown, value(d.Grading), "invalid grading %q", d.Grading)
	}
	switch {
	case d.TimeLimitMs == nil && d.TimeRule == nil:
		v.fail("/time_limit_ms", pkg.ErrRequired, nil, "time limit is required without a time rule to derive it")
	case d.TimeLimitMs != nil && *d.TimeLimitMs <= 0:
		v.fail("/time_limit_ms", pkg.ErrRange, positive(), "time limit must be positive")
	}
	if r := d.TimeRule; r != nil {
		if r.AcceptedFactor < 1 || r.TLEFactor < 1 || math.IsNaN(r.AcceptedFactor) || math.IsNaN(r.TLEFactor) || r.AcceptedFactor > 100 || r.TLEFactor > 100 {
			v.fail("/time_rule", pkg.ErrRange, map[string]any{"min": 1, "max": 100}, "time rule factors must be from 1 to 100")
		}
		if r.ResolutionMs <= 0 {
			v.fail("/time_rule/resolution_ms", pkg.ErrRange, positive(), "time resolution must be positive")
		}
	}
	if d.MemoryLimitMb <= 0 {
		v.fail("/memory_limit_mb", pkg.ErrRange, positive(), "memory limit must be positive")
	}
	switch {
	case d.Type != "communication" && d.Processes != 0:
		v.fail("/processes", pkg.ErrInconsistent, with("/type"), "only a communication problem runs several processes")
	case d.Type == "communication" && (d.Processes < 1 || d.Processes > spec.MaxProcesses):
		v.fail("/processes", pkg.ErrRange, map[string]any{"min": 1, "max": spec.MaxProcesses}, "processes are out of range")
	}
	if !spec.ValidPasses(d.Type, d.Passes) {
		v.fail("/passes", pkg.ErrRange, map[string]any{"min": 2, "max": spec.MaxPasses}, "only standard and interactive problems run from 2 to %d passes", spec.MaxPasses)
	}
	programs := len(d.Validators) + len(d.Generators) + len(d.Solutions)
	if d.Checker != nil {
		programs++
	}
	if d.Interactor != nil {
		programs++
	}
	if programs > q.Components {
		v.fail("", pkg.ErrTooMany, maximum(q.Components), "more than %d programs", q.Components)
	}
	files := len(d.Library) + len(d.Assets) + len(d.Graders) + len(d.Attachments)
	d.Programs(func(_ string, p *DraftProgram) { files += len(p.Files) })
	if files > q.Files {
		v.fail("/library", pkg.ErrTooMany, maximum(q.Files), "more than %d files", q.Files)
	}
	if len(d.Tests) > q.Tests {
		v.fail("/tests", pkg.ErrTooMany, maximum(q.Tests), "more than %d tests", q.Tests)
	}

	var total int64
	text := func(pointer, content string) {
		if !utf8.ValidString(content) || strings.ContainsRune(content, 0) {
			v.fail(pointer, pkg.ErrNotUTF8, nil, "text must be UTF-8 without NUL characters")
		}
		if int64(len(content)) > int64(q.FileBytes) {
			v.fail(pointer, pkg.ErrTooLarge, maximum(int64(q.FileBytes)), "text exceeds %d bytes", int64(q.FileBytes))
		}
		total += int64(len(content))
	}
	fileMap := func(list string, files DraftFiles) {
		for _, name := range slices.Sorted(maps.Keys(files)) {
			f, at := files[name], FilePointer(list, name)
			if !ValidFileName(name) {
				v.fail(at, pkg.ErrFormat, nil, "invalid name %q", name)
			}
			text(at+"/content", f.Content)
			if _, ok := syslib.Lookup(name); f.AutoUpdate && (!ok || f.Content != "") {
				v.fail(at+"/auto_update", pkg.ErrInconsistent, with(at+"/content"), "only an empty system library file can be auto-updated")
			}
			if f.ObjectID != nil && (f.AutoUpdate || f.Content != "") {
				v.fail(at+"/object_id", pkg.ErrInconsistent, with(at+"/content"), "a binary file has neither text nor auto-update")
			}
		}
	}
	fileMap("/library", d.Library)
	d.Programs(func(at string, p *DraftProgram) { fileMap(at+"/files", p.Files) })
	for list, files := range map[string][]DraftFile{"graders": d.Graders, "attachments": d.Attachments} {
		names := make(map[string]bool)
		for i, f := range files {
			at := fmt.Sprintf("/%s/%d", list, i)
			v.name(at+"/name", f.Name, ValidFileName(f.Name), names)
			text(at+"/content", f.Content)
		}
	}
	if d.Type == "output-only" && len(d.Graders) > 0 {
		v.fail("/graders", pkg.ErrInconsistent, with("/type"), "an output-only problem runs no solutions to link with graders")
	}
	if d.SolutionName != "" && !sandbox.ValidSolutionName(d.SolutionName) {
		v.fail("/solution_name", pkg.ErrFormat, nil, "a solution name is a letter or underscore followed by up to 63 letters, digits or underscores")
	}
	program := func(at string, p DraftProgram) {
		if !languageKey.MatchString(p.Language) {
			v.fail(at+"/language", pkg.ErrUnknown, value(p.Language), "invalid language %q", p.Language)
		}
		text(at+"/source", p.Source)
	}
	if d.Checker != nil {
		program("/checker", d.Checker.DraftProgram)
		_, ok := syslib.LookupChecker(d.Checker.Standard)
		switch {
		case d.Checker.Standard == "":
		case !ok:
			v.fail("/checker/standard", pkg.ErrUnknown, value(d.Checker.Standard), "unknown standard checker %q", d.Checker.Standard)
		case d.Checker.Source != "":
			v.fail("/checker/standard", pkg.ErrInconsistent, with("/checker/source"), "a standard checker has no source")
		}
	}
	if d.Interactor != nil {
		program("/interactor", d.Interactor.DraftProgram)
	}
	for at, j := range d.juries() {
		adapter, ok := syslib.LookupAdapter(j.Adapter)
		switch {
		case j.Adapter != "" && (!ok || adapter.Role != juryRole(at)):
			v.fail(at+"/adapter", pkg.ErrUnknown, value(j.Adapter), "unknown %s adapter %q", juryRole(at), j.Adapter)
		case j.Adapter == "" && len(j.Args) > 0:
			// testlib reads arguments after its own files as a result file and flags.
			v.fail(at+"/args", pkg.ErrInconsistent, with(at+"/adapter"), "only programs behind an adapter take arguments")
		}
	}
	if d.Checker != nil && d.Checker.Standard != "" && d.Checker.Adapter != "" {
		v.fail("/checker/adapter", pkg.ErrInconsistent, with("/checker/standard"), "a standard checker has no adapter")
	}
	for _, list := range []struct {
		role     string
		programs []DraftNamedProgram
	}{{"validators", d.ValidatorPrograms()}, {"generators", d.Generators}, {"solutions", d.SolutionPrograms()}} {
		names := make(map[string]bool)
		for i, p := range list.programs {
			at := fmt.Sprintf("/%s/%d", list.role, i)
			v.name(at+"/name", p.Name, ValidFileName(p.Name), names)
			program(at, p.DraftProgram)
		}
	}
	for i, validator := range d.Validators {
		seen := make(map[uuid.UUID]bool)
		for j, id := range validator.Groups {
			at := fmt.Sprintf("/validators/%d/groups/%d", i, j)
			switch {
			case d.Group(id) == nil:
				v.fail(at, pkg.ErrUnknown, nil, "unknown group")
			case id == d.Testset.ID:
				v.fail(at, pkg.ErrInconsistent, nil, "an empty list checks the testset")
			case seen[id]:
				v.fail(at, pkg.ErrDuplicate, nil, "duplicate group")
			}
			seen[id] = true
		}
	}
	for i, s := range d.Solutions {
		at := fmt.Sprintf("/solutions/%d", i)
		seen := make(map[string]bool)
		for j, verdict := range s.Verdicts {
			pointer := fmt.Sprintf("%s/verdicts/%d", at, j)
			switch {
			case !slices.Contains(SolutionVerdicts, verdict):
				v.fail(pointer, pkg.ErrUnknown, value(verdict), "unknown verdict %q", verdict)
			case seen[verdict]:
				v.fail(pointer, pkg.ErrDuplicate, value(verdict), "duplicate verdict %q", verdict)
			}
			seen[verdict] = true
		}
		if s.Points != nil {
			switch {
			case d.Grading != spec.GradingPoints:
				v.fail(at+"/points", pkg.ErrInconsistent, with("/grading"), "expected points need a points problem")
			case len(s.Verdicts) == 0:
				v.fail(at+"/points", pkg.ErrInconsistent, with(at+"/verdicts"), "expected points need a solution that runs")
			case *s.Points < 0 || *s.Points > points.Max:
				v.fail(at+"/points", pkg.ErrRange, map[string]any{"min": 0, "max": points.Max}, "expected points are out of range")
			}
		}
	}
	if d.MainSolution != nil && d.Solution(*d.MainSolution) == nil {
		v.fail("/main_solution", pkg.ErrUnknown, value(*d.MainSolution), "unknown solution %q", *d.MainSolution)
	}
	for pointer, name := range map[string]string{"/input_file": d.InputFile, "/output_file": d.OutputFile} {
		switch {
		case name == "":
		case !ValidFileName(name) || !sandbox.ValidSolutionFile(name):
			v.fail(pointer, pkg.ErrFormat, nil, "invalid file name %q", name)
		case spec.Interactive(d.Type):
			v.fail(pointer, pkg.ErrInconsistent, with("/type"), "an interactive problem has no file I/O")
		}
	}
	if d.InputFile != "" && d.InputFile == d.OutputFile {
		v.fail("/output_file", pkg.ErrInconsistent, with("/input_file"), "input and output files must differ")
	}
	if d.EitherStreams && d.InputFile == "" && d.OutputFile == "" {
		v.fail("/either_streams", pkg.ErrInconsistent, with("/input_file"), "streams or files need a file name")
	}

	languages := make(map[string]bool)
	for i, s := range d.Statements {
		at := fmt.Sprintf("/statements/%d", i)
		if slices.Contains(statement.Languages, s.Language) {
			v.name(at+"/language", s.Language, true, languages)
		} else {
			v.fail(at+"/language", pkg.ErrUnknown, value(s.Language), "statements cannot be written in %q", s.Language)
		}
		v.title(at+"/title", s.Title)
		if s.PDF != "" {
			if !strings.EqualFold(path.Ext(s.PDF), ".pdf") || !d.HasAsset(s.PDF) {
				v.fail(at+"/pdf", pkg.ErrUnknown, value(s.PDF), "statement PDF %q must name an existing .pdf asset", s.PDF)
			}
			for _, name := range statement.Order {
				if strings.TrimSpace(*s.Section(name)) != "" {
					v.fail(at+"/"+name, pkg.ErrConflict, nil, "statement with PDF cannot also have a %s section", name)
				}
			}
			text(at+"/tutorial", s.Tutorial)
			continue
		}
		for _, name := range StatementSections {
			text(at+"/"+name, *s.Section(name))
		}
	}
	for i, t := range d.Tests {
		for name, example := range map[string]*string{"statement_input": t.StatementInput, "statement_output": t.StatementOutput} {
			if example != nil {
				text(fmt.Sprintf("/tests/%d/%s", i, name), *example)
			}
		}
	}
	if total > int64(q.TextBytes) {
		v.fail("", pkg.ErrTooLarge, maximum(int64(q.TextBytes)), "texts exceed %d bytes together", int64(q.TextBytes))
	}
	assets := make(map[string]bool)
	for i, a := range d.Assets {
		at := fmt.Sprintf("/assets/%d", i)
		v.name(at+"/name", a.Name, ValidFileName(a.Name), assets)
		if a.ObjectID == uuid.Nil() {
			v.fail(at+"/object_id", pkg.ErrRequired, nil, "asset has no content")
		}
	}

	d.validateGroups(v, q)
	d.validateTests(v)
	d.validateProgramTests(v, q)
}

// validateGroups checks the testset tree; requirements may not point to the group itself, its ancestors or descendants, or form a cycle.
func (d *Draft) validateGroups(v *validation, q DraftQuotas) {
	type node struct {
		at    string
		group *DraftGroup
		path  []uuid.UUID
	}
	nodes := map[uuid.UUID]node{}
	names := map[string]bool{}
	var order []uuid.UUID
	var visit func(g *DraftGroup, at string, path []uuid.UUID)
	visit = func(g *DraftGroup, at string, path []uuid.UUID) {
		_, seen := nodes[g.ID]
		switch {
		case g.ID == uuid.Nil():
			v.fail(at+"/id", pkg.ErrRequired, nil, "ID is missing")
		case seen:
			v.fail(at+"/id", pkg.ErrDuplicate, nil, "ID is not unique")
		}
		root := len(path) == 0
		switch {
		case root && g.Name != "":
			v.fail(at+"/name", pkg.ErrInconsistent, nil, "the testset is unnamed")
		case !root && g.Name == "":
			v.fail(at+"/name", pkg.ErrRequired, nil, "group name is required")
		case names[g.Name]:
			// Names are gfmt group names and validator --group values, so an export keeps them exact.
			v.fail(at+"/name", pkg.ErrDuplicate, value(g.Name), "duplicate group name %q", g.Name)
		}
		names[g.Name] = true
		if !slices.Contains(spec.Aggregations, g.Aggregate) {
			v.fail(at+"/aggregate", pkg.ErrUnknown, value(g.Aggregate), "invalid aggregation %q", g.Aggregate)
		}
		if !slices.Contains(spec.FeedbackPolicies, g.Feedback) {
			v.fail(at+"/feedback", pkg.ErrUnknown, value(g.Feedback), "invalid feedback policy %q", g.Feedback)
		}
		d.validateGroupArgs(v, g, at)
		path = append(slices.Clone(path), g.ID)
		if !seen {
			nodes[g.ID] = node{at: at, group: g, path: path}
			order = append(order, g.ID)
		}
		for i := range g.Groups {
			visit(&g.Groups[i], fmt.Sprintf("%s/groups/%d", at, i), path)
		}
	}
	visit(&d.Testset, "/testset", nil)
	if len(order) > q.Groups {
		v.fail("/testset", pkg.ErrTooMany, maximum(q.Groups), "more than %d groups", q.Groups)
	}
	state := map[uuid.UUID]int{}
	var requires func(uuid.UUID) bool
	requires = func(id uuid.UUID) bool {
		n := nodes[id]
		state[id] = 1
		seen := map[uuid.UUID]bool{}
		for j, required := range n.group.Requires {
			at := fmt.Sprintf("%s/requires/%d", n.at, j)
			other, ok := nodes[required]
			switch {
			case !ok:
				v.fail(at, pkg.ErrUnknown, nil, "unknown group")
			case seen[required]:
				v.fail(at, pkg.ErrDuplicate, nil, "duplicate requirement")
			case slices.Contains(n.path, required) || slices.Contains(other.path, id):
				v.fail(at, pkg.ErrInconsistent, nil, "a group cannot require itself, its ancestor or its subgroup")
			case state[required] == 1:
				v.fail(at, pkg.ErrCycle, nil, "group requirements form a cycle")
				return false
			case state[required] == 0 && !requires(required):
				return false
			}
			seen[required] = true
		}
		state[id] = 2
		return true
	}
	for _, id := range order {
		if state[id] == 0 && !requires(id) {
			break
		}
	}
	max, err := d.maxScore()
	switch {
	case err != nil:
		v.fail("/tests", pkg.ErrRange, maximum(points.Max), "test points exceed the score limit")
	case d.Grading == spec.GradingPoints && (d.MaxScore == nil || *d.MaxScore != max):
		v.fail("/max_score", pkg.ErrInconsistent, with("/testset"), "max score must equal the testset score")
	case d.Grading != spec.GradingPoints && d.MaxScore != nil:
		v.fail("/max_score", pkg.ErrInconsistent, with("/grading"), "max score requires points grading")
	}
}

// validateGroupArgs allows arguments only where the programs that take them run behind an adapter.
func (d *Draft) validateGroupArgs(v *validation, g *DraftGroup, at string) {
	for name, args := range map[string][]string{"checker_args": g.CheckerArgs, "validator_args": g.ValidatorArgs} {
		for j, arg := range args {
			if len(arg) > 4096 || strings.ContainsRune(arg, 0) || !utf8.ValidString(arg) {
				v.fail(fmt.Sprintf("%s/%s/%d", at, name, j), pkg.ErrFormat, nil, "invalid argument")
			}
		}
	}
	if len(g.CheckerArgs) > 0 {
		for pointer, j := range d.juries() {
			if (pointer == "/checker" || pointer == "/interactor") && j.Adapter == "" {
				v.fail(at+"/checker_args", pkg.ErrInconsistent, with(pointer+"/adapter"), "only programs behind an adapter take arguments")
			}
		}
	}
	if len(g.ValidatorArgs) > 0 {
		for i := range d.Validators {
			if d.Validators[i].Adapter == "" && d.Validates(&d.Validators[i], g.ID) {
				v.fail(at+"/validator_args", pkg.ErrInconsistent, with(fmt.Sprintf("/validators/%d/adapter", i)), "only programs behind an adapter take arguments")
			}
		}
	}
}

func (d *Draft) validateTests(v *validation) {
	groups := make(map[uuid.UUID]bool)
	for g := range d.Testset.All() {
		groups[g.ID] = true
	}
	orders := make(map[int]bool)
	ids := make(map[uuid.UUID]bool)
	for n, test := range d.Tests {
		at := fmt.Sprintf("/tests/%d", n)
		if test.Points < 0 || test.Points > points.Max {
			v.fail(at+"/points", pkg.ErrRange, map[string]any{"min": 0, "max": points.Max}, "invalid test weight")
		}
		v.identity(at, test.ID, ids[test.ID], test.Ordinal, orders[test.Ordinal])
		if !groups[test.GroupID] {
			v.fail(at+"/group_id", pkg.ErrUnknown, nil, "unknown group")
		}
		ids[test.ID] = true
		orders[test.Ordinal] = true
		if !test.Sample && (test.StatementInput != nil || test.StatementOutput != nil) {
			v.fail(at+"/sample", pkg.ErrInconsistent, with(at+"/statement_input"), "only a sample has a statement example")
		}
		i := test.Input
		switch i.Mode {
		case "manual":
			if i.ObjectID == nil || *i.ObjectID == uuid.Nil() || len(i.Steps) != 0 || i.File != "" || i.Key != "" {
				v.fail(at+"/input", pkg.ErrInconsistent, with(at+"/input/mode"), "manual input needs content and no generator")
			}
		case "generator":
			if (i.ObjectID == nil) != (i.Key == "") || (i.ObjectID != nil && (*i.ObjectID == uuid.Nil() || !generationKey.MatchString(i.Key))) {
				v.fail(at+"/input/key", pkg.ErrInconsistent, with(at+"/input/object_id"), "saved generated input needs an object and its recipe key")
			}
			switch {
			case len(i.Steps) == 0:
				v.fail(at+"/input/steps", pkg.ErrRequired, nil, "generator is missing")
			case len(i.Steps) > MaxSteps:
				v.fail(at+"/input/steps", pkg.ErrTooMany, maximum(MaxSteps), "too many generator steps")
			}
			if i.File != "" && (!ValidFileName(i.File) || !sandbox.ValidSolutionFile(i.File)) {
				v.fail(at+"/input/file", pkg.ErrFormat, nil, "invalid generated file name %q", i.File)
			}
		default:
			v.fail(at+"/input/mode", pkg.ErrUnknown, value(i.Mode), "invalid input mode %q", i.Mode)
		}
		for j, step := range i.Steps {
			stepAt := fmt.Sprintf("%s/input/steps/%d", at, j)
			if d.Generator(step.Generator) == nil {
				v.fail(stepAt+"/generator", pkg.ErrUnknown, value(step.Generator), "unknown generator %q", step.Generator)
			}
			if len(step.Args) > 256 {
				v.fail(stepAt+"/args", pkg.ErrTooMany, maximum(256), "too many generator arguments")
			}
			for k, arg := range step.Args {
				if len(arg) > 4096 || strings.ContainsRune(arg, 0) || !utf8.ValidString(arg) {
					v.fail(fmt.Sprintf("%s/args/%d", stepAt, k), pkg.ErrFormat, nil, "invalid generator argument")
				}
			}
		}
		a := test.Answer
		if spec.Interactive(d.Type) && a.Mode != "provided" {
			if a.Mode != "interactive" || a.ObjectID != nil || a.Solution != nil {
				v.fail(at+"/answer", pkg.ErrInconsistent, with("/type"), "interactive test answer is the interactor's output or provided")
			}
			continue
		}
		switch a.Mode {
		case "generated":
			if a.ObjectID != nil {
				v.fail(at+"/answer/object_id", pkg.ErrInconsistent, with(at+"/answer/mode"), "generated answer cannot have content")
			}
			switch {
			case a.Solution == nil:
				v.fail(at+"/answer/solution", pkg.ErrRequired, nil, "solution is missing")
			case d.Solution(*a.Solution) == nil:
				v.fail(at+"/answer/solution", pkg.ErrUnknown, value(*a.Solution), "unknown solution %q", *a.Solution)
			}
		case "provided":
			if a.ObjectID == nil || *a.ObjectID == uuid.Nil() || a.Solution != nil {
				v.fail(at+"/answer", pkg.ErrInconsistent, with(at+"/answer/mode"), "provided answer needs content and no solution")
			}
		default:
			v.fail(at+"/answer/mode", pkg.ErrUnknown, value(a.Mode), "invalid answer mode %q", a.Mode)
		}
	}
}

// Adapters names the system adapters the draft's jury programs run behind.
func (d *Draft) Adapters() []string {
	var names []string
	for _, j := range d.juries() {
		if j.Adapter != "" && !slices.Contains(names, j.Adapter) {
			names = append(names, j.Adapter)
		}
	}
	return names
}

func juryRole(pointer string) string {
	if strings.HasPrefix(pointer, "/validators/") {
		return "validator"
	}
	return strings.TrimPrefix(pointer, "/")
}

// juries yields the JSON pointers of the checker, interactor and validators with how they are called.
func (d *Draft) juries() iter.Seq2[string, *DraftJury] {
	return func(yield func(string, *DraftJury) bool) {
		if d.Checker != nil && !yield("/checker", &d.Checker.DraftJury) {
			return
		}
		if d.Interactor != nil && !yield("/interactor", &d.Interactor.DraftJury) {
			return
		}
		for i := range d.Validators {
			if !yield(fmt.Sprintf("/validators/%d", i), &d.Validators[i].DraftJury) {
				return
			}
		}
	}
}

func (d *Draft) eachProgram(f func(at string, p DraftProgram)) {
	if d.Checker != nil {
		f("/checker", d.Checker.DraftProgram)
	}
	if d.Interactor != nil {
		f("/interactor", d.Interactor.DraftProgram)
	}
	for _, list := range []struct {
		role     string
		programs []DraftNamedProgram
	}{{"validators", d.ValidatorPrograms()}, {"generators", d.Generators}, {"solutions", d.SolutionPrograms()}} {
		for i, p := range list.programs {
			f(fmt.Sprintf("/%s/%d", list.role, i), p.DraftProgram)
		}
	}
}

// ComputeScores sets the max score from the testset.
func (d *Draft) ComputeScores() error {
	max, err := d.maxScore()
	if err != nil {
		return err
	}
	d.MaxScore = nil
	if d.Grading == spec.GradingPoints {
		d.MaxScore = &max
	}
	return nil
}

// maxScore aggregates test points up the testset, leaving out groups without tests as grading does.
func (d *Draft) maxScore() (points.Value, error) {
	tests := map[uuid.UUID][]points.Value{}
	for _, t := range d.Tests {
		if t.Points < 0 || t.Points > points.Max {
			return 0, fmt.Errorf("test weights exceed score limit")
		}
		tests[t.GroupID] = append(tests[t.GroupID], t.Points)
	}
	var grade func(*DraftGroup) (points.Value, bool)
	grade = func(g *DraftGroup) (points.Value, bool) {
		scores := slices.Clone(tests[g.ID])
		for i := range g.Groups {
			if score, ok := grade(&g.Groups[i]); ok {
				scores = append(scores, score)
			}
		}
		return spec.Aggregate(g.Aggregate, scores), len(scores) > 0
	}
	var total points.Value
	for _, t := range d.Tests {
		if total > points.Max-t.Points {
			return 0, fmt.Errorf("test weights exceed score limit")
		}
		total += t.Points
	}
	max, _ := grade(&d.Testset)
	return max, nil
}
