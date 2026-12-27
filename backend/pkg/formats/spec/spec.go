// Package spec describes author packages independently of their eventual draft layout.
package spec

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"iter"
	"math"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/brawler2011/gate/backend/pkg"
	"github.com/brawler2011/gate/backend/pkg/points"
	"golang.org/x/text/language"
)

// Syntax reports a metadata file that does not parse, keeping coded errors of custom decoders.
func Syntax(path string, err error) error {
	var coded *pkg.Error
	if errors.As(err, &coded) {
		return err
	}
	return Fail(pkg.ErrPackageSyntax, path, "", "parse %s: %v", path, err)
}

// Fail reports a package defect at path; value names the offending entry. Either may be empty.
func Fail(code *pkg.Error, path, value, format string, args ...any) error {
	params := map[string]any{}
	if path != "" {
		params["path"] = path
	}
	if value != "" {
		params["value"] = value
	}
	return pkg.Invalid(code, fmt.Sprintf(format, args...), params)
}

// Paths are slash-separated relative to the package root; names may repeat.
type Problem struct {
	Metadata
	Title   string
	Type    string // one of ProblemTypes
	Grading string // one of Gradings
	// TimeLimitMs is zero when the build derives it by TimeRule.
	TimeLimitMs   int
	MemoryLimitMb int
	// TimeRule is nil for formats that leave the time limit to the author alone.
	TimeRule   *TimeRule
	Checker    *Program
	Validators []Program
	Interactor *Program
	// Processes is the number of solution copies a communication problem runs at once.
	Processes int
	// Passes is the most runs of a multi-pass problem's solution on a test; 0 for single-pass problems.
	Passes int
	// Tests identify generators by path.
	Generators []Program
	Solutions  []Program
	// Identifies a solution by path; empty means none.
	MainSolution string
	Library      []File
	Graders      []File
	// SolutionName is the module or class name under which graders import the solution.
	SolutionName string
	Attachments  []File
	Statements   []Statement
	Assets       []File
	// Pictures are PostScript images, MetaPost sources and standalone TikZ figures that the import converts to SVG assets.
	Pictures []File
	// Testset is the root group of every test.
	Testset Group
	// Empty names keep standard input and output.
	InputFile, OutputFile string
	// EitherStreams also lets solutions use the standard stream of a named file.
	EitherStreams bool
	// Text test line endings are normalized from CRLF to LF during import.
	TextTests bool
}

type File struct {
	Name string
	Path string
	// Gate supplies system library contents; Path still identifies the dependency.
	System bool
	// Pinned keeps the file's text even when it is an upstream copy of a system file.
	Pinned bool
	// Kept is a program's file the package gives it on purpose; another format's identical copies may merge into the library.
	Kept bool
}

type Program struct {
	File
	// An absent language lets the file extension suggest a configuration.
	Language string
	// Dependencies maps include names to library paths; nil exposes the whole library by file name.
	Dependencies map[string]string
	// Files compile only with this program, over the library files of the same names.
	Files []File
	// Standard checker sources remain in the package even when identified by testlib name.
	Standard string
	// Adapter names a system adapter that runs this checker, interactor or validator of another format.
	Adapter string
	Args    []string
	// Text is the source of a program the importer writes itself instead of reading Path.
	Text string
	// Groups limits a validator to the tests of these groups; empty means every test.
	Groups []string
	// Verdicts a solution may get on a test; empty keeps it out of the build (see problemsmodel.DraftSolution).
	Verdicts []string
	// Points is the score a solution of a scoring problem is expected to get.
	Points         *points.Value
	CheckerTests   []CheckerTest
	ValidatorTests []ValidatorTest
}

// CheckerTest expects a problemsmodel.CheckerVerdicts verdict for Output.
type CheckerTest struct {
	Input, Output, Answer string
	Verdict               string
	Points                *points.Value
}

type ValidatorTest struct {
	Input string
	Valid bool
	Group string
}

// Statements are a whole-problem LaTeX or Markdown file, or LaTeX files per section.
type Statement struct {
	Language string
	// Empty uses the problem title.
	Title string
	// Charset names the encoding of the statement files; empty means detect.
	Charset  string
	TeX      string
	Markdown string
	HTML     string
	// Fragments hold the HTML of each section that the reader takes out of a file of another kind, such as ejudge XML.
	Fragments map[string]string
	// PDF names an asset holding the whole statement.
	PDF string
	// Sections maps a section to a LaTeX or Markdown file, told apart by extension.
	Sections map[string]string
	// Tutorial is a LaTeX or Markdown file, told apart by extension.
	Tutorial string
	// Drop names commands, with at most one argument, that the format's own site fills in; the import removes them.
	Drop []string
}

var languageNames = map[string]string{
	"afrikaans": "af", "arabic": "ar", "armenian": "hy", "azerbaijani": "az",
	"belarusian": "be", "bulgarian": "bg", "catalan": "ca", "chinese": "zh",
	"croatian": "hr", "czech": "cs", "danish": "da", "dutch": "nl",
	"english": "en", "estonian": "et", "finnish": "fi", "french": "fr",
	"georgian": "ka", "german": "de", "greek": "el", "hebrew": "he",
	"hindi": "hi", "hungarian": "hu", "icelandic": "is", "indonesian": "id",
	"italian": "it", "japanese": "ja", "kazakh": "kk", "korean": "ko",
	"kyrgyz": "ky", "latvian": "lv", "lithuanian": "lt", "malay": "ms",
	"mongolian": "mn", "norwegian": "nb", "persian": "fa", "polish": "pl",
	"portuguese": "pt", "romanian": "ro", "russian": "ru", "serbian": "sr",
	"slovak": "sk", "slovenian": "sl", "spanish": "es", "swedish": "sv",
	"tajik": "tg", "thai": "th", "turkish": "tr", "turkmen": "tk",
	"ukrainian": "uk", "uzbek": "uz", "vietnamese": "vi",
}

// LanguageCode turns Polygon, PCMS2 and ICPC language names or tags into ISO 639-1 codes.
func LanguageCode(lang string) string {
	norm := strings.ToLower(strings.TrimSpace(lang))
	if norm == "" {
		return ""
	}
	if norm == "no" {
		// Gate writes Norwegian Bokmål, which ICPC packages also label "no".
		return "nb"
	}
	if code, ok := languageNames[norm]; ok {
		return code
	}
	if tag, err := language.Parse(norm); err == nil {
		if base, conf := tag.Base(); conf >= language.High {
			code := base.String()
			if code == "no" {
				return "nb"
			}
			return code
		}
	}
	return norm
}

// IncludesHeader reports whether C/C++ source has a non-commented #include directive for header.
func IncludesHeader(source, header string) bool {
	cleaned := stripCComments(source)
	for line := range strings.Lines(cleaned) {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "#") {
			continue
		}
		rest := strings.TrimSpace(trimmed[1:])
		if !strings.HasPrefix(rest, "include") {
			continue
		}
		rest = strings.TrimSpace(rest[len("include"):])
		if len(rest) < 2 {
			continue
		}
		var closeByte byte
		switch rest[0] {
		case '"':
			closeByte = '"'
		case '<':
			closeByte = '>'
		default:
			continue
		}
		if end := strings.IndexByte(rest[1:], closeByte); end >= 0 && rest[1:1+end] == header {
			return true
		}
	}
	return false
}

func stripCComments(src string) string {
	var b strings.Builder
	b.Grow(len(src))
	for i := 0; i < len(src); {
		switch {
		case src[i] == '/' && i+1 < len(src) && src[i+1] == '/':
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case src[i] == '/' && i+1 < len(src) && src[i+1] == '*':
			i += 2
			for i+1 < len(src) && (src[i] != '*' || src[i+1] != '/') {
				if src[i] == '\n' {
					b.WriteByte('\n')
				}
				i++
			}
			if i+1 < len(src) {
				i += 2
			} else {
				i = len(src)
			}
		case src[i] == '"' || src[i] == '\'':
			quote := src[i]
			b.WriteByte(quote)
			i++
			for i < len(src) && src[i] != quote {
				if src[i] == '\\' && i+1 < len(src) {
					b.WriteByte(src[i])
					b.WriteByte(src[i+1])
					i += 2
					continue
				}
				b.WriteByte(src[i])
				i++
			}
			if i < len(src) {
				b.WriteByte(src[i])
				i++
			}
		default:
			b.WriteByte(src[i])
			i++
		}
	}
	return b.String()
}

// IsImage reports a file \includegraphics can show.
func IsImage(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".pdf", ".svg":
		return true
	}
	return false
}

// AddAsset keeps the first file of each name, since statements in several languages often share images.
func (p *Problem) AddAsset(name, rel string) {
	addFirst(&p.Assets, name, rel)
}

// AddStatementFile keeps an image as an asset and a PostScript, MetaPost or TikZ picture for conversion; it ignores other files.
// MetaPost names its outputs pic.1, pic.2, and so on, like Polygon's example.01, so only PostScript content tells them apart.
func (p *Problem) AddStatementFile(fsys fs.FS, name, rel string) {
	switch ext := strings.ToLower(path.Ext(name)); {
	case ext == ".eps" || ext == ".ps" || ext == ".mp" || ext == ".mps" || metapostOutput.MatchString(ext) && postScript(fsys, rel):
		addFirst(&p.Pictures, name, rel)
	case ext == ".tex" && tikzFigure(fsys, rel):
		addFirst(&p.Pictures, name, rel)
	default:
		if IsImage(name) {
			addFirst(&p.Assets, name, rel)
		}
	}
}

var metapostOutput = regexp.MustCompile(`^\.[0-9]+$`)

func postScript(fsys fs.FS, name string) bool {
	f, err := fsys.Open(name)
	if err != nil {
		return false
	}
	defer f.Close()
	head := make([]byte, 2)
	n, _ := io.ReadFull(f, head)
	return string(head[:n]) == "%!"
}

// tikzFigure reports a whole LaTeX document that draws with TikZ, as figure sources beside a statement are.
func tikzFigure(fsys fs.FS, name string) bool {
	data, err := fs.ReadFile(fsys, name)
	return err == nil && bytes.Contains(data, []byte("\\documentclass")) && bytes.Contains(data, []byte("\\begin{tikzpicture}"))
}

func addFirst(files *[]File, name, rel string) {
	if !slices.ContainsFunc(*files, func(f File) bool { return f.Name == name }) {
		*files = append(*files, File{Name: name, Path: rel})
	}
}

// Group scores its tests and subgroups by an Aggregations entry; only the root is unnamed.
type Group struct {
	Name          string
	Aggregate     string
	StopOnFailure bool
	Requires      []string
	// Feedback is one of FeedbackPolicies; empty means complete.
	Feedback string
	// CheckerArgs follow those of the checker or interactor on the group's own tests; ValidatorArgs those of ICPC validators.
	CheckerArgs   []string
	ValidatorArgs []string
	Tests         []Test
	Groups        []Group
}

// All yields the group and its subgroups, parents first.
func (g *Group) All() iter.Seq[*Group] {
	return func(yield func(*Group) bool) { g.walk(yield) }
}

func (g *Group) walk(yield func(*Group) bool) bool {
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

// Aggregations combine the scores of a group's tests and subgroups.
var Aggregations = []string{"sum", "min", "max", "avg"}

// ProblemTypes lists how a solution runs; an output-only problem judges submitted outputs instead of running a program.
var ProblemTypes = []string{"standard", "interactive", "communication", "output-only"}

// Gradings list how tests score, whatever the type: all or nothing, or points per test.
var Gradings = []string{"pass-fail", "points"}

const GradingPoints = "points"

// TestGrading is points when some test has them, for formats that only say so through test points.
func TestGrading(root *Group) string {
	for g := range root.All() {
		for _, t := range g.Tests {
			if t.Points > 0 {
				return GradingPoints
			}
		}
	}
	return "pass-fail"
}

// Interactive reports whether the interactor, a manager on communication problems, talks to the running solution.
func Interactive(problemType string) bool {
	return problemType == "interactive" || problemType == "communication"
}

// MaxPasses bounds the passes of a multi-pass problem, each with the full time limit.
const MaxPasses = 32

// ValidPasses reports whether a problem of the type can run that many passes, 0 meaning one without nextpass.in.
func ValidPasses(problemType string, passes int) bool {
	return passes == 0 || (problemType == "standard" || problemType == "interactive") && passes >= 2 && passes <= MaxPasses
}

// MaxProcesses bounds the solution copies of a communication problem, each with the full memory limit.
const MaxProcesses = 8

// Aggregate combines scores by an Aggregations entry, empty meaning sum; avg rounds down to hundredths.
func Aggregate(kind string, scores []points.Value) points.Value {
	if len(scores) == 0 {
		return 0
	}
	var sum points.Value
	for _, s := range scores {
		sum += s
	}
	switch kind {
	case "min":
		return slices.Min(scores)
	case "max":
		return slices.Max(scores)
	case "avg":
		return sum / points.Value(len(scores))
	}
	return sum
}

// An empty Answer is generated by AnswerSolution, or by the main solution when that is empty too.
type Test struct {
	Input string
	// Steps generate the input when Input is empty: they run connected by pipes.
	Steps []Step
	// File names the file the generator run writes as the input; empty takes the last step's output.
	File           string
	Answer         string
	AnswerSolution string
	Points         points.Value
	Sample         bool
	Pretest        bool
	// StatementInput and StatementOutput name files the statement shows instead of a sample's own.
	StatementInput, StatementOutput string
	// Interaction names an ICPC .interaction log that the import turns into the statement input and output.
	Interaction string
	// Positive ordinals order tests across groups; zero keeps the group order.
	Ordinal int
}

// Step runs a generator, named by its package path, with Args after its name.
type Step struct {
	Generator string
	Args      []string
}

// FeedbackPolicies are Polygon's: every test, tests up to the first failure, the group's points, nothing.
var FeedbackPolicies = []string{"complete", "icpc", "points", "none"}

// Metadata reads have a separate bound from the draft quotas enforced during content import.
const MaxMetadataBytes = 4 << 20

func ReadFile(fsys fs.FS, name string) ([]byte, error) {
	f, err := fsys.Open(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, Fail(pkg.ErrPackageLayout, name, "", "%s is missing", name)
	}
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", name, err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxMetadataBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	if len(data) > MaxMetadataBytes {
		return nil, pkg.Invalid(pkg.ErrTooLarge, fmt.Sprintf("%s is larger than %d bytes", name, MaxMetadataBytes), map[string]any{"path": name, "max": MaxMetadataBytes})
	}
	return data, nil
}

// Titles of languages without a statement are dropped.
func (p *Problem) SetStatementTitle(language, title string) {
	for i := range p.Statements {
		if p.Statements[i].Language == language && title != p.Title {
			p.Statements[i].Title = title
		}
	}
}

// AddTutorial gives a tutorial to the statement in its language, or else to the first one without a tutorial,
// since the site shows a tutorial with statements in every language.
func AddTutorial(statements []Statement, language, path string) {
	has := func(s Statement) bool { return s.Tutorial != "" || s.Sections["tutorial"] != "" }
	i := slices.IndexFunc(statements, func(s Statement) bool { return s.Language == language })
	if i < 0 {
		i = slices.IndexFunc(statements, func(s Statement) bool { return !has(s) })
	}
	if i >= 0 && !has(statements[i]) {
		statements[i].Tutorial = path
	}
}

// SetExamples reads dir/example.NN and example.NN.a, the statement versions of the samples in order as Polygon and PCMS2 write them,
// keeping those that differ from the test files; files gives a sample's input and answer paths.
func (p *Problem) SetExamples(fsys fs.FS, dir string, files func(Test) (input, answer string)) {
	var samples []*Test
	for g := range p.Testset.All() {
		for j := range g.Tests {
			if g.Tests[j].Sample {
				samples = append(samples, &g.Tests[j])
			}
		}
	}
	slices.SortStableFunc(samples, func(a, b *Test) int { return a.Ordinal - b.Ordinal })
	for n, t := range samples {
		input, answer := files(*t)
		example := path.Join(dir, fmt.Sprintf("example.%02d", n+1))
		// The interactor's files are never what the participant sees.
		if Interactive(p.Type) || differs(fsys, example, input) {
			t.StatementInput = regularFile(fsys, example)
		}
		if Interactive(p.Type) || differs(fsys, example+".a", answer) {
			t.StatementOutput = regularFile(fsys, example+".a")
		}
	}
}

// SplitInteraction lays an ICPC .interaction log out as two columns: each run of < lines beside the > lines after it,
// padded with empty lines to stay aligned, and a --- line in both between passes.
func SplitInteraction(log string) (input, output string, err error) {
	var in, out strings.Builder
	var read, written []string
	flush := func(pad bool) {
		for pad && len(read) < len(written) {
			read = append(read, "")
		}
		for pad && len(written) < len(read) {
			written = append(written, "")
		}
		for _, line := range read {
			in.WriteString(line)
			in.WriteByte('\n')
		}
		for _, line := range written {
			out.WriteString(line)
			out.WriteByte('\n')
		}
		read, written = nil, nil
	}
	for i, line := range strings.Split(strings.TrimSuffix(log, "\n"), "\n") {
		switch {
		case strings.TrimSpace(line) == "---":
			flush(true)
			in.WriteString("---\n")
			out.WriteString("---\n")
		case strings.HasPrefix(line, "<"):
			if len(written) > 0 {
				flush(true)
			}
			read = append(read, line[1:])
		case strings.HasPrefix(line, ">"):
			written = append(written, line[1:])
		default:
			return "", "", fmt.Errorf("line %d starts with neither < nor >", i+1)
		}
	}
	flush(false)
	return in.String(), out.String(), nil
}

// ExampleDir is the first language folder in root holding example.01.
func ExampleDir(fsys fs.FS, root string) string {
	languages, _ := fs.ReadDir(fsys, root)
	for _, language := range languages {
		if dir := path.Join(root, language.Name()); language.IsDir() && regularFile(fsys, path.Join(dir, "example.01")) != "" {
			return dir
		}
	}
	return ""
}

func IsRegularFile(fsys fs.FS, name string) bool {
	info, err := fs.Stat(fsys, name)
	return err == nil && info.Mode().IsRegular()
}

func regularFile(fsys fs.FS, name string) string {
	if IsRegularFile(fsys, name) {
		return name
	}
	return ""
}

// differs reports an example whose text is not that of the test file, which may be absent.
func differs(fsys fs.FS, example, test string) bool {
	a, err := fs.ReadFile(fsys, example)
	if err != nil {
		return false
	}
	b, err := fs.ReadFile(fsys, test)
	normalize := func(data []byte) string {
		return strings.TrimRightFunc(strings.ReplaceAll(string(data), "\r\n", "\n"), unicode.IsSpace)
	}
	return err != nil || normalize(a) != normalize(b)
}

// Generators run as argv, never through a shell; only quoting, escaping and | between generators are supported.
// Polygon/gfmt output redirection (> $) is stripped; other shell syntax is rejected.
func ParseCommand(command string) ([][]string, error) {
	command = strings.TrimSpace(command)
	command = strings.TrimSpace(strings.TrimSuffix(command, "> $"))
	var steps [][]string
	args := []string{}
	var current strings.Builder
	var quote rune
	escaped, started := false, false
	end := func() error {
		if started {
			args = append(args, current.String())
			current.Reset()
			started = false
		}
		if len(args) == 0 {
			return Fail(pkg.ErrRequired, "", command, "empty step in generator command %q", command)
		}
		steps = append(steps, args)
		args = []string{}
		return nil
	}
	for _, r := range command {
		switch {
		case escaped:
			current.WriteRune(r)
			escaped = false
		case r == '\\' && quote != '\'':
			escaped = true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				current.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote = r
		case r == ' ' || r == '\t':
			if started {
				args = append(args, current.String())
				current.Reset()
				started = false
			}
			continue
		case r == '|':
			if err := end(); err != nil {
				return nil, err
			}
			continue
		case strings.ContainsRune(";&><`$\n\r", r):
			return nil, Fail(pkg.ErrUnsupported, "", command, "shell syntax other than | is not supported in generator command %q", command)
		default:
			current.WriteRune(r)
		}
		started = true
	}
	if quote != 0 || escaped {
		return nil, Fail(pkg.ErrPackageSyntax, "", command, "unterminated argument in generator command %q", command)
	}
	if command == "" {
		return nil, Fail(pkg.ErrRequired, "", "", "empty generator command")
	}
	if err := end(); err != nil {
		return nil, err
	}
	return steps, nil
}

// Steps parses a generator command whose programs generators maps from command names to package paths.
func Steps(command string, generators map[string]string) ([]Step, error) {
	argvs, err := ParseCommand(command)
	if err != nil {
		return nil, err
	}
	steps := make([]Step, len(argvs))
	for i, argv := range argvs {
		name, ok := generators[argv[0]]
		if !ok {
			return nil, Fail(pkg.ErrUnknown, "", argv[0], "generator %s not found", argv[0])
		}
		steps[i] = Step{Generator: name, Args: argv[1:]}
	}
	return steps, nil
}

// FormatCommand quotes the steps' argv so that ParseCommand returns them unchanged.
func FormatCommand(steps [][]string) string {
	formatted := make([]string, len(steps))
	for i, argv := range steps {
		quoted := make([]string, len(argv))
		for j, arg := range argv {
			if arg != "" && !strings.ContainsFunc(arg, func(r rune) bool { return !isPlain(r) }) {
				quoted[j] = arg
			} else {
				quoted[j] = "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
			}
		}
		formatted[i] = strings.Join(quoted, " ")
	}
	return strings.Join(formatted, " | ")
}

func isPlain(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_.,:=+/@%", r)
}

func IsSourceFile(path string) bool {
	switch strings.ToLower(extension(path)) {
	case ".cpp", ".cc", ".cxx", ".c++", ".c", ".py", ".go", ".java", ".kt", ".pas", ".dpr", ".rs", ".cs", ".js", ".d", ".hs", ".ml", ".rb", ".php", ".pl", ".scala":
		return true
	}
	return false
}

func IsHeaderFile(path string) bool {
	switch strings.ToLower(extension(path)) {
	case ".h", ".hpp", ".hh", ".hxx":
		return true
	}
	return false
}

func Stem(path string) string {
	base := path[strings.LastIndex(path, "/")+1:]
	return strings.TrimSuffix(base, extension(base))
}

func extension(path string) string {
	base := path[strings.LastIndex(path, "/")+1:]
	if i := strings.LastIndex(base, "."); i > 0 {
		return base[i:]
	}
	return ""
}

// TimeRule ties the time limit to run times as ICPC does: the slowest accepted solution times AcceptedFactor fits
// within the limit, and the limit times TLEFactor within the fastest solution that must exceed it.
type TimeRule struct {
	AcceptedFactor float64 `yaml:"accepted_factor" json:"accepted_factor"`
	TLEFactor      float64 `yaml:"tle_factor" json:"tle_factor"`
	// A derived limit is a multiple of ResolutionMs.
	ResolutionMs int `yaml:"resolution_ms" json:"resolution_ms"`
}

// Derive gives the smallest limit in milliseconds that the slowest accepted run fits within.
func (r TimeRule) Derive(slowest time.Duration) int {
	res := int64(r.ResolutionMs)
	need := int64(math.Ceil(float64(slowest) / float64(time.Millisecond) * r.AcceptedFactor))
	return int(max(res, (need+res-1)/res*res))
}
