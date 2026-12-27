package pcms2

import (
	"fmt"
	"io/fs"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/brawler2011/gate/backend/pkg"
	"github.com/brawler2011/gate/backend/pkg/formats/spec"
	"github.com/brawler2011/gate/backend/pkg/statement"
)

var (
	hrefDigits   = regexp.MustCompile(`#+`)
	problemTitle = regexp.MustCompile(`\\begin\{problem\}\{([^}]*)\}`)
	texLangPkg   = regexp.MustCompile(`\\usepackage\[([^\]]+)\]\{(?:babel|olymp)\}`)
)

// readClassic reads the NEERC jury layout: judging in a %icpc script, jury files in the root or in solutions/ and
// statements/, and no verdicts.
func readClassic(fsys fs.FS, prob Problem) (*spec.Problem, error) {
	var script *Script
	for i := range prob.Judging.Scripts {
		if prob.Judging.Scripts[i].Type == "%icpc" {
			script = &prob.Judging.Scripts[i]
			break
		}
	}
	if script == nil {
		return nil, spec.Fail(pkg.ErrUnsupported, "problem.xml", "", "problem.xml has no %%icpc script; Gate imports classic PCMS2 packages judged as ICPC only")
	}
	ts := script.Testset
	timeLimit, err := seconds(ts.TimeLimit)
	if err != nil {
		return nil, spec.Fail(pkg.ErrFormat, "problem.xml", ts.TimeLimit, "invalid time-limit %q", ts.TimeLimit)
	}
	p := &spec.Problem{
		TimeLimitMs:   timeLimit,
		MemoryLimitMb: int(ts.MemoryLimit / (1 << 20)),
		InputFile:     stream(ts.InputName),
		OutputFile:    stream(ts.OutputName),
		Type:          "standard",
	}
	if p.Checker, err = findProgram(fsys, script.Verifier.Binary.File); err != nil {
		return nil, err
	}
	if script.Interactor != nil {
		// %simple interactors leave the verdict to the checker through their own exit codes.
		if script.Interactor.Type != "%testlib" {
			return nil, spec.Fail(pkg.ErrUnsupported, "problem.xml", script.Interactor.Type, "interactor type %s is not supported: Gate runs testlib interactors", script.Interactor.Type)
		}
		// The file names belong to the interactor; the solution talks over standard streams.
		p.Type, p.InputFile, p.OutputFile = "interactive", "", ""
		if p.Interactor, err = findProgram(fsys, script.Interactor.Binary.File); err != nil {
			return nil, err
		}
	}
	p.Library = headers(fsys)
	short := prob.ID[strings.LastIndex(prob.ID, ".")+1:]
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("read package root: %w", err)
	}
	if p.Solutions, err = solutions(fsys); err != nil {
		return nil, err
	}
	// Jury solutions in the root are named <id>_<author>[_<variant>].
	for _, e := range entries {
		if e.Type().IsRegular() && short != "" && strings.HasPrefix(e.Name(), short+"_") && spec.IsSourceFile(e.Name()) {
			p.Solutions = append(p.Solutions, *program(".", e.Name(), entries))
		}
	}
	tex := short + ".tex"
	text, err := statementText(fsys, tex)
	if err != nil {
		tex = ""
	}
	examples := samples(fsys)
	if tex != "" {
		examples = examplesIn(text)
	}
	input, answer := hrefPattern(ts.InputHref), hrefPattern(ts.AnswerHref)
	for i := 1; i <= ts.TestCount; i++ {
		test := spec.Test{Input: fmt.Sprintf(input, i), Answer: fmt.Sprintf(answer, i), Sample: i <= examples, Ordinal: i}
		if !spec.IsRegularFile(fsys, test.Input) {
			return nil, spec.Fail(pkg.ErrPackageLayout, test.Input, "", "test %d input %s is missing: the archive does not ship the generated tests", i, test.Input)
		}
		if !spec.IsRegularFile(fsys, test.Answer) {
			test.Answer = ""
		}
		p.Testset.Tests = append(p.Testset.Tests, test)
	}
	p.Grading = spec.TestGrading(&p.Testset)
	p.Title = short
	var list []Statement
	if tex != "" {
		list = []Statement{{Language: detectTeXLanguage(text), Type: "application/x-tex", File: tex}}
	}
	p.Statements = statements(fsys, p, list)
	// The English title, else any, names the problem.
	for _, s := range p.Statements {
		text, err := statementText(fsys, s.TeX)
		if s.TeX == "" || err != nil {
			continue
		}
		if m := problemTitle.FindStringSubmatch(text); m != nil && strings.TrimSpace(m[1]) != "" {
			title := strings.TrimSpace(m[1])
			p.SetStatementTitle(s.Language, title)
			if s.Language == "en" || p.Title == short {
				p.Title = title
			}
		}
	}
	p.SetExamples(fsys, spec.ExampleDir(fsys, "statements"), func(t spec.Test) (string, string) { return t.Input, t.Answer })
	return p, nil
}

func detectTeXLanguage(text string) string {
	clean := statement.Uncommented(text)
	for _, m := range texLangPkg.FindAllStringSubmatch(clean, -1) {
		opts := strings.Split(m[1], ",")
		for i := len(opts) - 1; i >= 0; i-- {
			opt := strings.TrimSpace(opts[i])
			if opt == "" || strings.Contains(opt, "=") {
				continue
			}
			if code := spec.LanguageCode(opt); len(code) == 2 {
				return code
			}
		}
	}
	if strings.ContainsFunc(clean, func(r rune) bool { return unicode.Is(unicode.Cyrillic, r) }) {
		return "ru"
	}
	return "en"
}

// statementText decodes like the importer, so old windows-1251 statements give readable titles.
func statementText(fsys fs.FS, name string) (string, error) {
	data, err := spec.ReadFile(fsys, name)
	if err != nil {
		return "", err //nolint:wrapcheck // spec errors describe the file
	}
	text, _, err := spec.DecodeText(data, "")
	return text, err //nolint:wrapcheck // spec errors describe the file
}

// "*" names the standard stream.
func stream(name string) string {
	if name = strings.TrimSpace(name); name == "*" {
		return ""
	}
	return name
}

func seconds(limit string) (int, error) {
	v, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(limit), "s"), 64)
	if err != nil || v <= 0 {
		return 0, fmt.Errorf("invalid time limit %q", limit)
	}
	return int(math.Round(v * 1000)), nil
}

// hrefPattern turns tests/## into tests/%02d.
func hrefPattern(href string) string {
	return hrefDigits.ReplaceAllStringFunc(strings.ReplaceAll(href, "%", "%%"), func(s string) string { return fmt.Sprintf("%%0%dd", len(s)) })
}
