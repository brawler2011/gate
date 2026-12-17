// Package ejudge reads a contest directory with conf/serve.cfg, or a problem directory with problem.cfg, as in
// github.com/blackav/zaoch-final-2015: tests by test_pat and corr_pat, scores by gvaluer's valuer.cfg or test_score_list,
// statements from the XML of xml_file.
package ejudge

import (
	"embed"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/brawler2011/gate/backend/pkg"
	"github.com/brawler2011/gate/backend/pkg/formats/spec"
	"github.com/brawler2011/gate/backend/pkg/points"
)

// ContestConfig and ProblemConfig mark the two ejudge layouts: a contest directory and a lone problem directory.
const (
	ContestConfig = "conf/serve.cfg"
	ProblemConfig = "problem.cfg"
)

// MaxTests bounds the test files a pattern enumerates.
const MaxTests = 10000

// Read reads a problem directory, or a contest of exactly one problem.
func Read(fsys fs.FS) (*spec.Problem, error) {
	problems, err := ReadAll(fsys)
	if err != nil {
		return nil, err
	}
	if len(problems) != 1 {
		return nil, spec.Fail(pkg.ErrPackageLayout, ContestConfig, strconv.Itoa(len(problems)), "%s describes %d problems: import the archive from the problem list to create one problem each", ContestConfig, len(problems))
	}
	return problems[0], nil
}

// ReadAll reads every problem a contest judges by program, or the one problem of a problem directory.
// Quiz problems (short answers, choices) have no Gate counterpart and are left out of contests.
func ReadAll(fsys fs.FS) ([]*spec.Problem, error) {
	if _, err := fs.Stat(fsys, ContestConfig); err != nil {
		sections, err := readConfig(fsys, ProblemConfig)
		if err != nil {
			return nil, err
		}
		i := slices.IndexFunc(sections, func(s section) bool { return s.name == "problem" })
		if i < 0 {
			return nil, spec.Fail(pkg.ErrPackageLayout, ProblemConfig, "", "%s has no [problem] section", ProblemConfig)
		}
		c := &contest{fsys: fsys, config: ProblemConfig, global: section{values: map[string][]string{}}, advanced: true, lone: true}
		p, err := c.problem(sections[i], nil).read()
		if err != nil {
			return nil, err
		}
		return []*spec.Problem{p}, nil
	}
	sections, err := readConfig(fsys, ContestConfig)
	if err != nil {
		return nil, err
	}
	c := &contest{fsys: fsys, config: ContestConfig, global: sections[0]}
	for _, s := range sections[1:] {
		if s.name == "global" {
			for k, v := range s.values {
				c.global.values[k] = append(c.global.values[k], v...)
			}
		}
	}
	if v, ok := c.global.get("advanced_layout"); ok {
		c.advanced = flag(v)
	}
	abstract := map[string]*section{}
	var result []*spec.Problem
	for i := range sections {
		s := &sections[i]
		if s.name != "problem" {
			continue
		}
		short, _ := s.get("short_name")
		if v, ok := s.get("abstract"); ok && flag(v) {
			abstract[short] = s
			continue
		}
		var super *section
		if name, ok := s.get("super"); ok && name != "" {
			if super, ok = abstract[name]; !ok {
				return nil, spec.Fail(pkg.ErrUnknown, ContestConfig, name, "problem %s inherits unknown abstract problem %s", short, name)
			}
		}
		p := c.problem(*s, super)
		if kind := p.str("type"); kind != "" && !slices.Contains(judgedTypes, kind) {
			continue
		}
		problem, err := p.read()
		if err != nil {
			return nil, err
		}
		result = append(result, problem)
	}
	if len(result) == 0 {
		return nil, spec.Fail(pkg.ErrPackageLayout, ContestConfig, "", "%s has no problems judged by programs", ContestConfig)
	}
	return result, nil
}

var judgedTypes = []string{"standard", "output-only"}

type contest struct {
	fsys     fs.FS
	config   string
	global   section
	advanced bool
	// lone is a problem directory read through its problem.cfg.
	lone bool
}

type problem struct {
	c          *contest
	own, super section
	short      string
}

func (c *contest) problem(own section, super *section) *problem {
	p := &problem{c: c, own: own, super: section{values: map[string][]string{}}}
	if super != nil {
		p.super = *super
	}
	p.short, _ = own.get("short_name")
	if p.short == "" {
		p.short, _ = own.get("internal_name")
	}
	return p
}

// value reads a key of the problem, else of its abstract problem, substituting %Ps and the like.
func (p *problem) value(key string) (string, bool) {
	v, ok := p.own.get(key)
	if !ok {
		v, ok = p.super.get(key)
	}
	if !ok {
		return "", false
	}
	return problemSubst.ReplaceAllStringFunc(v, func(m string) string {
		parts := problemSubst.FindStringSubmatch(m)
		var s string
		switch parts[2] {
		case "i":
			s, _ = p.own.get("id")
		case "s":
			s = p.short
		case "l":
			s, _ = p.own.get("long_name")
		case "S":
			s, _ = p.own.get("stand_name")
		case "L":
			s, _ = p.own.get("internal_name")
		}
		switch parts[1] {
		case "l":
			return strings.ToLower(s)
		case "u":
			return strings.ToUpper(s)
		}
		return s
	}), true
}

func (p *problem) str(key string) string {
	v, _ := p.value(key)
	return v
}

func (p *problem) on(key string) bool {
	v, ok := p.value(key)
	return ok && flag(v)
}

func (p *problem) fail(code *pkg.Error, file, value, format string, args ...any) error {
	return spec.Fail(code, file, value, "problem %s: %s", p.short, fmt.Sprintf(format, args...))
}

// join resolves rel against dir, refusing paths outside the package.
func (p *problem) join(dir, rel string) (string, error) {
	if path.IsAbs(rel) {
		return "", p.fail(pkg.ErrUnsupported, p.c.config, rel, "absolute path %s points outside the archive", rel)
	}
	joined := path.Join(dir, rel)
	if joined == ".." || strings.HasPrefix(joined, "../") {
		return "", p.fail(pkg.ErrPackageLayout, p.c.config, rel, "path %s leaves the archive", rel)
	}
	return joined, nil
}

// globalDir resolves a contest directory setting, given relative to conf/.
func (p *problem) globalDir(key, fallback string) (string, error) {
	dir, ok := p.c.global.get(key)
	if !ok || dir == "" {
		dir = fallback
	}
	return p.join("conf", dir)
}

// dir is the problem directory of the advanced layout.
func (p *problem) dir() (string, error) {
	if p.c.lone {
		return ".", nil
	}
	problems, ok := p.c.global.get("problems_dir")
	if !ok || problems == "" {
		problems = "problems"
	}
	name := p.short
	if internal := p.str("internal_name"); internal != "" {
		name = internal
	}
	if dir := p.str("problem_dir"); dir != "" {
		name = dir
	}
	base, err := p.join(".", problems)
	if err != nil {
		return "", err
	}
	return p.join(base, name)
}

// command resolves a program setting such as check_cmd: beside the problem in the advanced layout, else in checker_dir.
func (p *problem) command(cmd string) (string, error) {
	if p.c.advanced {
		dir, err := p.dir()
		if err != nil {
			return "", err
		}
		return p.join(dir, cmd)
	}
	dir, err := p.globalDir("checker_dir", "../checkers")
	if err != nil {
		return "", err
	}
	return p.join(dir, cmd)
}

func (p *problem) read() (*spec.Problem, error) {
	if p.short == "" {
		return nil, spec.Fail(pkg.ErrRequired, p.c.config, "", "a problem of %s has no short_name", p.c.config)
	}
	for _, key := range []string{"use_info", "use_tgz"} {
		if p.on(key) {
			return nil, p.fail(pkg.ErrUnsupported, p.c.config, key, "%s test files are not supported", key)
		}
	}
	result := &spec.Problem{Title: p.str("long_name"), Type: "standard", Grading: "pass-fail"}
	if p.str("type") == "output-only" {
		result.Type = "output-only"
	}
	var err error
	if result.TimeLimitMs, err = p.timeLimit(); err != nil {
		return nil, err
	}
	if result.MemoryLimitMb, err = p.memoryLimit(); err != nil {
		return nil, err
	}
	// ejudge writes input_file even with use_stdin and sends use_stdout's output to output_file, so solutions may use either.
	file := func(stream, name, combined, fallback string) string {
		switch {
		case p.on(combined) || p.on(stream) && p.str(name) != "":
			result.EitherStreams = true
		case p.on(stream):
			return ""
		}
		return cmpOr(p.str(name), fallback)
	}
	result.InputFile = file("use_stdin", "input_file", "combined_stdin", "input")
	result.OutputFile = file("use_stdout", "output_file", "combined_stdout", "output")
	if result.Checker, err = p.checker(); err != nil {
		return nil, err
	}
	if cmd := p.str("interactor_cmd"); cmd != "" {
		if result.Interactor, err = p.judgeProgram("interactor_cmd", cmd); err != nil {
			return nil, err
		}
		// The solution talks to the interactor over pipes, whatever file settings it inherits.
		result.Type, result.InputFile, result.OutputFile, result.EitherStreams = "interactive", "", "", false
	}
	for _, program := range []*spec.Program{result.Checker, result.Interactor} {
		if program == nil {
			continue
		}
		for name, rel := range program.Dependencies {
			if !slices.ContainsFunc(result.Library, func(f spec.File) bool { return f.Path == rel }) {
				// A dependency missing from the archive is Gate's own testlib.h.
				result.Library = append(result.Library, spec.File{Name: name, Path: rel, System: !regular(p.c.fsys, rel)})
			}
		}
	}
	slices.SortFunc(result.Library, func(a, b spec.File) int { return strings.Compare(a.Path, b.Path) })
	if cmd := p.str("solution_cmd"); cmd != "" {
		full, err := p.command(cmd)
		if err != nil {
			return nil, err
		}
		if source := p.source(full); source != nil {
			source.Verdicts = []string{"OK"}
			result.Solutions = append(result.Solutions, *source)
			result.MainSolution = source.Path
		}
	}
	if result.Testset, err = p.tests(); err != nil {
		return nil, err
	}
	if !p.on("use_corr") && result.MainSolution == "" && result.Type != "interactive" {
		return nil, p.fail(pkg.ErrRequired, p.c.config, "solution_cmd", "no answers: without use_corr Gate makes the answers with the main solution, so set solution_cmd to its source")
	}
	if err := p.scoring(result); err != nil {
		return nil, err
	}
	if err := p.statements(result); err != nil {
		return nil, err
	}
	if result.Title == "" {
		result.Title = p.short
	}
	return result, nil
}

func cmpOr(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func (p *problem) number(key string) (int, bool, error) {
	v, ok := p.value(key)
	if !ok || v == "" {
		return 0, false, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return 0, false, p.fail(pkg.ErrFormat, p.c.config, v, "%s = %s is not a number", key, v)
	}
	return n, true, nil
}

// ejudge reads 0 as no limit, which Gate has no counterpart for.
func (p *problem) timeLimit() (int, error) {
	if ms, ok, err := p.number("time_limit_millis"); err != nil || ok && ms > 0 {
		return ms, err
	}
	s, _, err := p.number("time_limit")
	if err != nil {
		return 0, err
	}
	if s == 0 {
		return 0, p.fail(pkg.ErrRequired, p.c.config, "time_limit", "no time limit: set time_limit or time_limit_millis")
	}
	return s * 1000, nil
}

var sizePattern = regexp.MustCompile("^([0-9]+)([KkMmGg]?)$")

func (p *problem) memoryLimit() (int, error) {
	v := p.str("max_vm_size")
	if v == "" {
		return 0, p.fail(pkg.ErrRequired, p.c.config, "max_vm_size", "no memory limit: ejudge leaves memory unlimited without max_vm_size, Gate needs one")
	}
	m := sizePattern.FindStringSubmatch(v)
	if m == nil {
		return 0, p.fail(pkg.ErrFormat, p.c.config, v, "max_vm_size = %s is not a size", v)
	}
	n, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		return 0, p.fail(pkg.ErrFormat, p.c.config, v, "max_vm_size = %s is not a size", v)
	}
	switch strings.ToUpper(m[2]) {
	case "":
		n >>= 20
	case "K":
		n >>= 10
	case "G":
		n <<= 10
	}
	if n <= 0 {
		return 0, p.fail(pkg.ErrRange, p.c.config, v, "max_vm_size = %s is less than a megabyte", v)
	}
	return int(n), nil
}

// sourceOrder prefers C++ when a program has sources in several languages.
var sourceOrder = []string{".cpp", ".cc", ".cxx", ".c", ".java", ".py", ".pas", ".dpr"}

// source finds the source a program command was built from, with the headers of its folder.
func (p *problem) source(command string) *spec.Program {
	dir, stem := path.Dir(command), path.Base(command)
	entries, err := fs.ReadDir(p.c.fsys, dir)
	if err != nil {
		return nil
	}
	var found []string
	deps := map[string]string{}
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		if spec.IsHeaderFile(e.Name()) {
			deps[e.Name()] = path.Join(dir, e.Name())
		}
		if spec.Stem(e.Name()) == stem && spec.IsSourceFile(e.Name()) {
			found = append(found, e.Name())
		}
	}
	if len(found) == 0 {
		return nil
	}
	rank := func(name string) int {
		i := slices.Index(sourceOrder, strings.ToLower(path.Ext(name)))
		if i < 0 {
			return len(sourceOrder)
		}
		return i
	}
	slices.SortFunc(found, func(a, b string) int { return rank(a) - rank(b) })
	return &spec.Program{File: spec.File{Name: found[0], Path: path.Join(dir, found[0])}, Dependencies: deps}
}

// judgeProgram finds the testlib source of a checker or interactor; ejudge's own checker library and exit codes have no Gate counterpart.
func (p *problem) judgeProgram(key, cmd string) (*spec.Program, error) {
	full, err := p.command(cmd)
	if err != nil {
		return nil, err
	}
	program := p.source(full)
	if program == nil {
		return nil, p.fail(pkg.ErrPackageLayout, full, cmd, "%s %s has no source file beside it", key, cmd)
	}
	text, err := spec.ReadFile(p.c.fsys, program.Path)
	if err != nil {
		return nil, err
	}
	source := string(text)
	hasTestlibHeader := spec.IncludesHeader(source, "testlib.h")
	if !hasTestlibHeader && !usesNonCTestlib(program.Path, source) {
		return nil, p.fail(pkg.ErrUnsupported, program.Path, cmd, "%s does not use testlib: Gate cannot run programs written for ejudge's checker library or exit codes", program.Path)
	}
	// ejudge servers often have testlib.h installed instead of beside the checker.
	if _, ok := program.Dependencies["testlib.h"]; !ok && hasTestlibHeader {
		program.Dependencies["testlib.h"] = "testlib.h"
	}
	return program, nil
}

func usesNonCTestlib(filePath, source string) bool {
	switch strings.ToLower(path.Ext(filePath)) {
	case ".java":
		return strings.Contains(source, "ru.ifmo.testlib")
	case ".py":
		return strings.Contains(source, "import testlib") || strings.Contains(source, "from testlib")
	default:
		return false
	}
}

// standardCheckers maps ejudge's checkers to testlib ones that give the same verdicts.
var standardCheckers = map[string]string{
	"cmp_bytes":            "fcmp",
	"cmp_int":              "ncmp",
	"cmp_int_seq":          "ncmp",
	"cmp_long_long":        "ncmp",
	"cmp_long_long_seq":    "ncmp",
	"cmp_unsigned_int":     "ncmp",
	"cmp_unsigned_int_seq": "ncmp",
}

//go:embed checkers
var checkerSources embed.FS

// portedCheckers are testlib ports of ejudge checkers that no testlib checker matches, with their defines.
var portedCheckers = map[string]struct {
	source  string
	defines []string
}{
	"cmp_file":            {"lines.cpp", nil},
	"cmp_file_nospace":    {"lines.cpp", []string{"EJUDGE_NOSPACE"}},
	"cmp_huge_int":        {"huge_int.cpp", nil},
	"cmp_yesno":           {"yesno.cpp", nil},
	"cmp_double":          {"double.cpp", nil},
	"cmp_double_seq":      {"double.cpp", []string{"EJUDGE_SEQ"}},
	"cmp_long_double":     {"double.cpp", []string{"EJUDGE_LONG"}},
	"cmp_long_double_seq": {"double.cpp", []string{"EJUDGE_SEQ", "EJUDGE_LONG"}},
}

func (p *problem) checker() (*spec.Program, error) {
	name := p.str("standard_checker")
	if name == "" {
		cmd := p.str("check_cmd")
		if cmd == "" {
			return nil, p.fail(pkg.ErrRequired, p.c.config, "check_cmd", "no checker: set standard_checker or check_cmd")
		}
		return p.judgeProgram("check_cmd", cmd)
	}
	env := map[string]string{}
	for _, values := range [][]string{p.super.values["checker_env"], p.own.values["checker_env"]} {
		for _, v := range values {
			key, value, _ := strings.Cut(v, "=")
			env[key] = value
		}
	}
	for _, key := range []string{"EJ_BASE", "EJ_REQUIRE_NL"} {
		if _, ok := env[key]; ok {
			return nil, p.fail(pkg.ErrUnsupported, p.c.config, key, "standard_checker %s with %s has no testlib counterpart", name, key)
		}
	}
	if testlib, ok := standardCheckers[name]; ok {
		return &spec.Program{File: spec.File{Name: testlib + ".cpp"}, Standard: testlib}, nil
	}
	ported, ok := portedCheckers[name]
	if !ok {
		return nil, p.fail(pkg.ErrUnsupported, p.c.config, name, "standard_checker %s has no testlib counterpart", name)
	}
	defines := slices.Clone(ported.defines)
	// ejudge checkers test only whether these variables are set.
	for key, define := range map[string]string{"EJUDGE_NOCASE": "EJUDGE_NOCASE", "CASE_INSENSITIVE": "EJUDGE_CASE_INSENSITIVE", "ABSOLUTE": "EJUDGE_ABSOLUTE"} {
		if _, ok := env[key]; ok {
			defines = append(defines, define)
		}
	}
	slices.Sort(defines)
	var text strings.Builder
	for _, d := range defines {
		fmt.Fprintf(&text, "#define %s\n", d)
	}
	if ported.source == "double.cpp" {
		eps, err := strconv.ParseFloat(env["EPS"], 64)
		if err != nil || eps <= 0 || eps >= 1 {
			return nil, p.fail(pkg.ErrFormat, p.c.config, "EPS", "standard_checker %s needs checker_env EPS between 0 and 1, not %q", name, env["EPS"])
		}
		fmt.Fprintf(&text, "#define EJUDGE_EPS %s\n", strconv.FormatFloat(eps, 'g', -1, 64))
	}
	source, err := checkerSources.ReadFile("checkers/" + ported.source)
	if err != nil {
		return nil, fmt.Errorf("ported checker: %w", err)
	}
	text.Write(source)
	return &spec.Program{File: spec.File{Name: name + ".cpp"}, Dependencies: map[string]string{"testlib.h": "testlib.h"}, Text: text.String()}, nil
}

var testPattern = regexp.MustCompile("^[^%]*%0?[0-9]*d[^%]*$")

// pattern names a test's files: the problem's or the contest's _pat, else %03d with its _sfx.
func (p *problem) pattern(kind, suffix string) (string, error) {
	pattern := p.str(kind + "_pat")
	if pattern == "" {
		pattern, _ = p.c.global.get(kind + "_pat")
	}
	if pattern == "" {
		sfx, ok := p.value(kind + "_sfx")
		if !ok {
			if sfx, ok = p.c.global.get(kind + "_sfx"); !ok {
				sfx = suffix
			}
		}
		pattern = "%03d" + sfx
	}
	if !testPattern.MatchString(pattern) {
		return "", p.fail(pkg.ErrFormat, p.c.config, pattern, "%s_pat %s is not a pattern of one test number", kind, pattern)
	}
	return pattern, nil
}

// testDirs are the folders of inputs and answers.
func (p *problem) testDirs() (string, string, error) {
	if p.c.advanced {
		dir, err := p.dir()
		if err != nil {
			return "", "", err
		}
		tests, err := p.join(dir, "tests")
		return tests, tests, err
	}
	base, err := p.globalDir("test_dir", "../tests")
	if err != nil {
		return "", "", err
	}
	tests, err := p.join(base, cmpOr(p.str("test_dir"), p.short))
	if err != nil {
		return "", "", err
	}
	corrBase, err := p.globalDir("corr_dir", "../tests")
	if err != nil {
		return "", "", err
	}
	corr := tests
	if dir := p.str("corr_dir"); dir != "" {
		if corr, err = p.join(corrBase, dir); err != nil {
			return "", "", err
		}
	}
	return tests, corr, nil
}

func (p *problem) tests() (spec.Group, error) {
	root := spec.Group{}
	testDir, corrDir, err := p.testDirs()
	if err != nil {
		return root, err
	}
	inputs, err := p.pattern("test", ".dat")
	if err != nil {
		return root, err
	}
	answers, err := p.pattern("corr", ".ans")
	if err != nil {
		return root, err
	}
	for n := 1; n <= MaxTests; n++ {
		input := path.Join(testDir, fmt.Sprintf(inputs, n))
		if !regular(p.c.fsys, input) {
			break
		}
		test := spec.Test{Input: input, Ordinal: n}
		if p.on("use_corr") {
			test.Answer = path.Join(corrDir, fmt.Sprintf(answers, n))
			if !regular(p.c.fsys, test.Answer) {
				return root, p.fail(pkg.ErrPackageLayout, test.Answer, "", "answer %s of test %d is missing", test.Answer, n)
			}
		}
		root.Tests = append(root.Tests, test)
	}
	if len(root.Tests) == 0 {
		return root, p.fail(pkg.ErrPackageLayout, testDir, inputs, "no tests: %s has no file %s", testDir, fmt.Sprintf(inputs, 1))
	}
	return root, nil
}

func regular(fsys fs.FS, name string) bool {
	info, err := fs.Stat(fsys, name)
	return err == nil && info.Mode().IsRegular()
}

// scoring gives tests points that add up to what ejudge awards; a valuer's score replaces ejudge's own.
func (p *problem) scoring(result *spec.Problem) error {
	if err := p.points(result); err != nil || result.Grading != spec.GradingPoints || p.str("valuer_cmd") != "" {
		return err
	}
	system, _ := p.c.global.get("score_system")
	if system != "kirov" && system != "olympiad" {
		return nil
	}
	full, ok, err := p.number("full_score")
	if err != nil {
		return err
	}
	if !ok {
		full = 100
	}
	// ejudge gives full_score to a run that passes every test and caps other runs at it, or only caps them with variable_full_score.
	total, want := maxScore(&result.Testset), points.Value(full)*points.Unit
	if total == want || p.on("variable_full_score") && total < want {
		return nil
	}
	return p.fail(pkg.ErrUnsupported, p.c.config, "full_score", "tests are worth %s, but ejudge awards full_score %d for passing all of them: Gate scores only by tests", total, full)
}

func maxScore(g *spec.Group) points.Value {
	var scores []points.Value
	for _, t := range g.Tests {
		scores = append(scores, t.Points)
	}
	for i := range g.Groups {
		scores = append(scores, maxScore(&g.Groups[i]))
	}
	if g.Aggregate == "min" {
		if len(scores) == 0 {
			return 0
		}
		return slices.Min(scores)
	}
	var sum points.Value
	for _, s := range scores {
		sum += s
	}
	return sum
}

// points scores tests by the groups of gvaluer's valuer.cfg, by test_score_list in the kirov and olympiad systems, or not at all.
func (p *problem) points(result *spec.Problem) error {
	if cmd := p.str("valuer_cmd"); cmd != "" {
		return p.valuer(result, cmd)
	}
	system, _ := p.c.global.get("score_system")
	switch system {
	case "", "acm", "moscow":
		return nil
	case "kirov", "olympiad":
	default:
		return p.fail(pkg.ErrUnsupported, p.c.config, system, "score_system %s is not supported", system)
	}
	score, ok, err := p.number("test_score")
	if err != nil {
		return err
	}
	if !ok {
		score = 1
	}
	list := strings.Fields(p.str("test_score_list"))
	for i := range result.Testset.Tests {
		value := score
		if i < len(list) {
			if value, err = strconv.Atoi(list[i]); err != nil || value < 0 {
				return p.fail(pkg.ErrUnsupported, p.c.config, list[i], "test_score_list entry %s is not a score: only plain scores are supported", list[i])
			}
		}
		result.Testset.Tests[i].Points = points.Value(value) * points.Unit
	}
	result.Grading = spec.GradingPoints
	return nil
}

// statements reads the ejudge XML statement of xml_file, marking tests that its examples show as samples, or else the HTML of statement_file.
func (p *problem) statements(result *spec.Problem) error {
	file, html := p.str("xml_file"), false
	if file == "" {
		file, html = p.str("statement_file"), true
	}
	if file == "" {
		return nil
	}
	// xml_file is in the problem directory of the advanced layout; statement_file is always in statement_dir.
	var dir string
	var err error
	switch {
	case p.c.lone:
		dir = "."
	case p.c.advanced && !html:
		dir, err = p.dir()
	default:
		dir, err = p.globalDir("statement_dir", "../statements")
	}
	if err != nil {
		return err
	}
	full, err := p.join(dir, file)
	if err != nil {
		return err
	}
	if !regular(p.c.fsys, full) {
		return nil
	}
	if html {
		data, err := spec.ReadFile(p.c.fsys, full)
		if err != nil {
			return err
		}
		text, _, err := spec.DecodeText(data, "")
		if err != nil {
			return p.fail(pkg.ErrPackageSyntax, full, "", "%s: %v", full, err)
		}
		result.Statements = append(result.Statements, spec.Statement{Language: "ru", Fragments: map[string]string{"legend": text}})
		for _, src := range images(text) {
			result.AddStatementFile(p.c.fsys, path.Base(src), path.Join(path.Dir(full), src))
		}
		return nil
	}
	statements, examples, err := readStatement(p.c.fsys, full)
	if err != nil {
		return err
	}
	for _, s := range statements {
		if result.Title == "" {
			result.Title = s.Title
		}
		if s.Title == result.Title {
			s.Title = ""
		}
		result.Statements = append(result.Statements, s.Statement)
		for _, src := range s.images {
			result.AddStatementFile(p.c.fsys, path.Base(src), path.Join(path.Dir(full), src))
		}
	}
	for g := range result.Testset.All() {
		for i := range g.Tests {
			t := &g.Tests[i]
			data, err := spec.ReadFile(p.c.fsys, t.Input)
			if err != nil {
				continue
			}
			t.Sample = slices.Contains(examples, normalize(string(data)))
		}
	}
	return nil
}

func normalize(text string) string {
	return strings.TrimRightFunc(strings.ReplaceAll(text, "\r\n", "\n"), unicode.IsSpace)
}
