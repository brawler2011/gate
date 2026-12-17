// Package tps reads tasks in the Task Preparation System format of IOI since 2017.
package tps

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/brawler2011/gate/backend/pkg"
	"github.com/brawler2011/gate/backend/pkg/formats/icpc"
	"github.com/brawler2011/gate/backend/pkg/formats/spec"
	"github.com/brawler2011/gate/backend/pkg/points"
	"github.com/brawler2011/gate/backend/pkg/sandbox"
	"github.com/brawler2011/gate/backend/pkg/syslib"
)

type problemJSON struct {
	Name        string  `json:"name"`
	Title       string  `json:"title"`
	Type        string  `json:"type"`
	TimeLimit   float64 `json:"time_limit"`
	MemoryLimit float64 `json:"memory_limit"`
	HasChecker  *bool   `json:"has_checker"`
	HasGrader   *bool   `json:"has_grader"`
	Processes   *int    `json:"num_processes"`
	ScoreType   string  `json:"score_type"`
}

type subtasksJSON struct {
	GlobalValidators []string           `json:"global_validators"`
	SubtaskSensitive []string           `json:"subtask_sensitive_validators"`
	Subtasks         map[string]subtask `json:"subtasks"`
}

type subtask struct {
	Index      int      `json:"index"`
	Score      float64  `json:"score"`
	Validators []string `json:"validators"`
}

func Read(fsys fs.FS) (*spec.Problem, error) {
	var prob problemJSON
	if err := readJSON(fsys, "problem.json", &prob); err != nil {
		return nil, err
	}
	var subs subtasksJSON
	if err := readJSON(fsys, "subtasks.json", &subs); err != nil {
		return nil, err
	}
	p := &spec.Problem{Title: prob.Title, TimeLimitMs: int(math.Round(prob.TimeLimit * 1000)), MemoryLimitMb: int(prob.MemoryLimit), Grading: spec.GradingPoints}
	switch prob.Type {
	case "", "Batch":
		p.Type = "standard"
	case "OutputOnly":
		p.Type = "output-only"
	case "Communication":
		p.Type = "communication"
		p.Processes = 1
		if prob.Processes != nil {
			p.Processes = *prob.Processes
		}
		if p.Processes < 1 || p.Processes > spec.MaxProcesses {
			return nil, spec.Fail(pkg.ErrRange, "problem.json", strconv.Itoa(p.Processes), "num_processes must be from 1 to %d", spec.MaxProcesses)
		}
		if !regular(fsys, "grader/manager.cpp") {
			return nil, spec.Fail(pkg.ErrPackageLayout, "grader/manager.cpp", "", "a communication task needs grader/manager.cpp")
		}
		p.Interactor = &spec.Program{File: spec.File{Name: "manager.cpp", Path: "grader/manager.cpp"}, Dependencies: headers(fsys, "grader"), Adapter: "tps-interactor", Args: []string{}}
	default:
		return nil, spec.Fail(pkg.ErrUnsupported, "problem.json", prob.Type, "TPS task type %s is not supported", prob.Type)
	}
	aggregate := "min"
	switch prob.ScoreType {
	case "", "GroupMin":
	case "Sum":
		aggregate = "sum"
	default:
		return nil, spec.Fail(pkg.ErrUnsupported, "problem.json", prob.ScoreType, "score type %s is not supported", prob.ScoreType)
	}
	if p.Title == "" {
		p.Title = prob.Name
	}
	names, err := subtaskNames(subs)
	if err != nil {
		return nil, err
	}
	if p.Generators, err = sources(fsys, "gen"); err != nil {
		return nil, err
	}
	sets, err := testSets(fsys, p.Generators)
	if err != nil {
		return nil, err
	}
	if p.Testset, err = groups(names, subs.Subtasks, sets, aggregate); err != nil {
		return nil, err
	}
	// A TPS manager scores the test itself unless has_checker asks for a checker.
	hasChecker := p.Interactor == nil
	if prob.HasChecker != nil {
		hasChecker = *prob.HasChecker
	}
	if hasChecker {
		p.Checker = checker(fsys)
	}
	if p.Interactor != nil && !hasChecker {
		p.Interactor.Args = []string{"--scores"}
	} else if p.Checker == nil {
		// CMS compares outputs token by token with case; the adapter takes the test's worth first, and 0 ignores score.txt.
		p.Checker = &spec.Program{File: spec.File{Name: "default_validator.cpp"}, Dependencies: map[string]string{}, Text: icpc.DefaultValidator, Adapter: "icpc-checker", Args: []string{"0", "case_sensitive"}}
	}
	if p.Validators, err = validators(fsys, subs, names); err != nil {
		return nil, err
	}
	if p.Solutions, p.MainSolution, err = solutions(fsys); err != nil {
		return nil, err
	}
	if prob.HasGrader == nil || *prob.HasGrader {
		if p.Graders, err = graders(fsys); err != nil {
			return nil, err
		}
		if len(p.Graders) > 0 && sandbox.ValidSolutionName(prob.Name) {
			p.SolutionName = prob.Name
		}
	}
	unify(p, !upstreamTestlib(fsys))
	p.Statements = statements(fsys, p)
	p.Attachments, err = attachments(fsys, p.Type == "output-only")
	return p, err
}

// unify points every program at one copy of each header, the checker's first: a draft has one library file of each name.
func unify(p *spec.Problem, fork bool) {
	var programs []*spec.Program
	for _, program := range []*spec.Program{p.Checker, p.Interactor} {
		if program != nil {
			programs = append(programs, program)
		}
	}
	for i := range p.Validators {
		programs = append(programs, &p.Validators[i])
	}
	for i := range p.Generators {
		programs = append(programs, &p.Generators[i])
	}
	chosen := map[string]string{}
	for _, program := range programs {
		for _, name := range slices.Sorted(maps.Keys(program.Dependencies)) {
			if rel, ok := chosen[name]; ok {
				program.Dependencies[name] = rel
				continue
			}
			chosen[name] = program.Dependencies[name]
			// TPS's own fork of testlib.h has an API that differs from Gate's copy, so it is never swapped.
			p.Library = append(p.Library, spec.File{Name: name, Path: program.Dependencies[name], Pinned: fork && name == "testlib.h"})
		}
	}
}

// testSets lists the tests of each subtask and test set; one that includes another shares its tests.
func testSets(fsys fs.FS, generators []spec.Program) (map[string][]*spec.Test, error) {
	if _, err := fs.Stat(fsys, "tests/mapping"); err == nil {
		return shipped(fsys)
	}
	if _, err := fs.Stat(fsys, "gen/data"); err == nil {
		for _, frame := range []string{"gen/input.header", "gen/input.footer"} {
			if regular(fsys, frame) {
				return nil, spec.Fail(pkg.ErrUnsupported, frame, "", "%s, which TPS adds to every generated input, is not supported; ship the generated tests with tests/mapping instead", frame)
			}
		}
		return generated(fsys, generators)
	}
	return nil, spec.Fail(pkg.ErrPackageLayout, "tests", "", "the task has neither generated tests with tests/mapping nor gen/data to generate them")
}

// shipped reads tests/mapping, whose lines name a subtask and a test of it.
func shipped(fsys fs.FS) (map[string][]*spec.Test, error) {
	data, err := spec.ReadFile(fsys, "tests/mapping")
	if err != nil {
		return nil, err
	}
	sets, tests := map[string][]*spec.Test{}, map[string]*spec.Test{}
	for line := range strings.Lines(string(data)) {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if len(fields) != 2 {
			return nil, spec.Fail(pkg.ErrPackageSyntax, "tests/mapping", strings.TrimSpace(line), "tests/mapping line %q must name a subtask and a test", strings.TrimSpace(line))
		}
		t, ok := tests[fields[1]]
		if !ok {
			t = &spec.Test{Input: "tests/" + fields[1] + ".in", Answer: "tests/" + fields[1] + ".out"}
			tests[fields[1]] = t
		}
		if !slices.Contains(sets[fields[0]], t) {
			sets[fields[0]] = append(sets[fields[0]], t)
		}
	}
	return sets, nil
}

// generated reads gen/data: @subtask and @testset start a set, @include adds the tests of earlier sets, and other lines make a test.
func generated(fsys fs.FS, generators []spec.Program) (map[string][]*spec.Test, error) {
	data, err := spec.ReadFile(fsys, "gen/data")
	if err != nil {
		return nil, err
	}
	stems := map[string]string{}
	for _, g := range generators {
		stems[spec.Stem(g.Path)] = g.Path
	}
	sets, current := map[string][]*spec.Test{}, ""
	for line := range strings.Lines(string(data)) {
		line = strings.TrimSpace(line)
		fields := strings.Fields(line)
		if len(fields) == 0 || strings.HasPrefix(line, "#") {
			continue
		}
		fail := func(format string, args ...any) error {
			return spec.Fail(pkg.ErrPackageSyntax, "gen/data", line, "gen/data line %q: %s", line, fmt.Sprintf(format, args...))
		}
		if fields[0] == "@subtask" || fields[0] == "@testset" {
			if len(fields) != 2 {
				return nil, fail("names one set")
			}
			current = fields[1]
			sets[current] = sets[current][:len(sets[current]):len(sets[current])]
			continue
		}
		if current == "" {
			return nil, fail("comes before any @subtask or @testset")
		}
		test := &spec.Test{}
		switch fields[0] {
		case "@include":
			for _, name := range fields[1:] {
				included, ok := sets[name]
				if !ok {
					return nil, fail("includes %s before it is defined", name)
				}
				// Inclusion is a set union, so tests that several included sets share count once.
				for _, t := range included {
					if !slices.Contains(sets[current], t) {
						sets[current] = append(sets[current], t)
					}
				}
			}
			continue
		case "manual", "copy":
			base := "gen"
			if fields[0] == "manual" {
				base = "gen/manual"
			}
			if len(fields) != 2 || !fs.ValidPath(path.Join(base, fields[1])) {
				return nil, fail("names one file in the package")
			}
			test.Input = path.Join(base, fields[1])
		default:
			if test.Steps, err = spec.Steps(line, stems); err != nil {
				return nil, fmt.Errorf("gen/data: %w", err)
			}
		}
		sets[current] = append(sets[current], test)
	}
	return sets, nil
}

func readJSON(fsys fs.FS, name string, v any) error {
	data, err := spec.ReadFile(fsys, name)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return spec.Syntax(name, err)
	}
	return nil
}

// subtaskNames orders subtasks by index.
func subtaskNames(subs subtasksJSON) ([]string, error) {
	if len(subs.Subtasks) == 0 {
		return nil, spec.Fail(pkg.ErrPackageLayout, "subtasks.json", "", "subtasks.json has no subtasks")
	}
	var names []string
	for name := range subs.Subtasks {
		names = append(names, name)
	}
	slices.SortFunc(names, func(a, b string) int { return subs.Subtasks[a].Index - subs.Subtasks[b].Index })
	return names, nil
}

// sources lists the programs of a folder; headers there are their library.
func sources(fsys fs.FS, dir string) ([]spec.Program, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", dir, err)
	}
	var result []spec.Program
	for _, e := range entries {
		if e.Type().IsRegular() && spec.IsSourceFile(e.Name()) {
			result = append(result, spec.Program{File: spec.File{Name: e.Name(), Path: path.Join(dir, e.Name())}, Dependencies: headers(fsys, dir)})
		}
	}
	return result, nil
}

func headers(fsys fs.FS, dir string) map[string]string {
	deps := map[string]string{}
	entries, _ := fs.ReadDir(fsys, dir)
	for _, e := range entries {
		if e.Type().IsRegular() && spec.IsHeaderFile(e.Name()) {
			deps[e.Name()] = path.Join(dir, e.Name())
		}
	}
	return deps
}

// checker is nil for a task without checker/checker.cpp or checker.py, which compares outputs.
func checker(fsys fs.FS) *spec.Program {
	for _, name := range []string{"checker.cpp", "checker.py"} {
		if rel := path.Join("checker", name); regular(fsys, rel) {
			program := &spec.Program{File: spec.File{Name: name, Path: rel}, Dependencies: headers(fsys, "checker"), Adapter: "cms-checker"}
			if upstreamTestlib(fsys) {
				program.Adapter = ""
			}
			return program
		}
	}
	return nil
}

// upstreamTestlib reports a checker beside upstream testlib.h rather than TPS's CMS fork; it speaks testlib's protocol.
func upstreamTestlib(fsys fs.FS) bool {
	text, err := fs.ReadFile(fsys, "checker/testlib.h")
	if err != nil {
		return false
	}
	if f, ok := syslib.Lookup("testlib.h"); ok && f.IsUpstream(string(text)) {
		return true
	}
	return !strings.Contains(string(text), "compatible with CMS")
}

// validators keeps global and subtask validators. A subtask-sensitive one takes the subtask as --group, as Gate passes it, or
// as its first argument behind the TPS adapter.
func validators(fsys fs.FS, subs subtasksJSON, names []string) ([]spec.Program, error) {
	var result []spec.Program
	add := func(command string, groups []string, sensitive bool) error {
		fields := strings.Fields(command)
		if len(fields) == 0 {
			return nil
		}
		adapter := ""
		if sensitive {
			if i := slices.Index(fields, "{subtask}"); i > 0 && fields[i-1] != "--group" {
				adapter = "tps-validator"
			}
			fields = slices.DeleteFunc(fields, func(f string) bool { return f == "--group" || f == "{subtask}" })
		}
		rel := path.Join("validator", fields[0])
		if len(fields) > 1 || !spec.IsSourceFile(rel) {
			return spec.Fail(pkg.ErrUnsupported, "subtasks.json", command, "validator command %q is not supported: Gate runs a validator source without arguments", command)
		}
		if _, err := fs.Stat(fsys, rel); err != nil {
			return spec.Fail(pkg.ErrPackageLayout, rel, "", "validator %s is missing", rel)
		}
		result = append(result, spec.Program{File: spec.File{Name: fields[0], Path: rel}, Dependencies: headers(fsys, "validator"), Groups: groups, Adapter: adapter})
		return nil
	}
	for _, v := range subs.GlobalValidators {
		if err := add(v, nil, false); err != nil {
			return nil, err
		}
	}
	for _, v := range subs.SubtaskSensitive {
		if err := add(v, nil, true); err != nil {
			return nil, err
		}
	}
	for _, name := range names {
		for _, v := range subs.Subtasks[name].Validators {
			if err := add(v, []string{name}, false); err != nil {
				return nil, err
			}
		}
	}
	return result, nil
}

var verdicts = map[string][]string{
	"model_solution":               {"OK"},
	"correct":                      {"OK"},
	"incorrect":                    {"WA", "PE", "OLE"},
	"time_limit":                   {"TLE"},
	"memory_limit":                 {"MLE"},
	"runtime_error":                {"RE"},
	"time_limit_and_runtime_error": {"TLE", "RE"},
	"failed":                       {"WA", "PE", "OLE", "TLE", "ILE", "MLE", "RE"},
	// A partial solution would need its expected score, which TPS does not record.
	"partially_correct": nil,
}

func solutions(fsys fs.FS) ([]spec.Program, string, error) {
	var list map[string]struct {
		Verdict string `json:"verdict"`
	}
	if _, err := fs.Stat(fsys, "solutions.json"); err == nil {
		if err := readJSON(fsys, "solutions.json", &list); err != nil {
			return nil, "", err
		}
	}
	programs, err := sources(fsys, "solution")
	if err != nil {
		return nil, "", err
	}
	main := ""
	for i := range programs {
		verdict := list[programs[i].Name].Verdict
		expected, ok := verdicts[verdict]
		if !ok && verdict != "" {
			return nil, "", spec.Fail(pkg.ErrUnknown, "solutions.json", verdict, "solution %s has unknown verdict %q", programs[i].Name, verdict)
		}
		programs[i].Verdicts = expected
		if verdict == "model_solution" && main == "" {
			main = programs[i].Path
		}
	}
	return programs, main, nil
}

// graderLanguages maps grader/ folders to those of Gate languages that link graders.
var graderLanguages = map[string]bool{"c": true, "cpp": true, "java": true, "py": true}

func graders(fsys fs.FS) ([]spec.File, error) {
	languages, err := fs.ReadDir(fsys, "grader")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read grader: %w", err)
	}
	var result []spec.File
	for _, l := range languages {
		if !l.IsDir() || !graderLanguages[l.Name()] {
			continue
		}
		dir := path.Join("grader", l.Name())
		files, err := fs.ReadDir(fsys, dir)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", dir, err)
		}
		for _, f := range files {
			if f.Type().IsRegular() && (spec.IsSourceFile(f.Name()) || spec.IsHeaderFile(f.Name())) && !slices.ContainsFunc(result, func(g spec.File) bool { return g.Name == f.Name() }) {
				result = append(result, spec.File{Name: f.Name(), Path: path.Join(dir, f.Name())})
			}
		}
	}
	return result, nil
}

// stategen fills a LaTeX template, which only inputs what it generates, from these Markdown sections.
var stategen = map[string]string{"description.md": "legend", "input.md": "input", "output.md": "output", "hints.md": "notes"}

// statements reads index.md, which TPS renders like ICPC 2025-09 Markdown, stategen's sections, or else a LaTeX file,
// with the images beside it.
func statements(fsys fs.FS, p *spec.Problem) []spec.Statement {
	entries, _ := fs.ReadDir(fsys, "statement")
	var st spec.Statement
	sections := map[string]string{}
	for _, e := range entries {
		rel := path.Join("statement", e.Name())
		switch {
		case !e.Type().IsRegular():
		case e.Name() == "index.md":
			st = spec.Statement{Language: "en", Markdown: rel}
		case stategen[e.Name()] != "":
			sections[stategen[e.Name()]] = rel
		case path.Ext(e.Name()) == ".tex" && st.Markdown == "" && st.TeX == "":
			st = spec.Statement{Language: "en", TeX: rel}
		default:
			p.AddStatementFile(fsys, e.Name(), rel)
		}
	}
	if st.Markdown == "" && sections["legend"] != "" {
		st = spec.Statement{Language: "en", Sections: sections}
	}
	if st.Markdown == "" && st.TeX == "" && st.Sections == nil {
		return nil
	}
	// The TPS site puts its subtask table and sample files there; Gate shows subtask points and samples itself.
	st.Drop = []string{"subtasks", "testfile"}
	return []spec.Statement{st}
}

// attachments flattens public/, the files TPS gives contestants; an output-only problem publishes its inputs itself.
func attachments(fsys fs.FS, outputOnly bool) ([]spec.File, error) {
	var result []spec.File
	err := fs.WalkDir(fsys, "public", func(rel string, d fs.DirEntry, err error) error {
		switch {
		case errors.Is(err, fs.ErrNotExist) && rel == "public":
			return fs.SkipDir
		case err != nil:
			return err
		case !d.Type().IsRegular() || rel == "public/files" || strings.HasPrefix(d.Name(), "."):
		case outputOnly && strings.HasSuffix(d.Name(), ".in"):
		case !slices.ContainsFunc(result, func(f spec.File) bool { return f.Name == d.Name() }):
			result = append(result, spec.File{Name: d.Name(), Path: rel})
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read public: %w", err)
	}
	return result, nil
}

// groups makes each subtask a group of the tests it lists first. Under GroupMin, a subtask with tests of its own that lists all
// of another's requires it; otherwise it gets copies of the tests it lists, as Gate groups do not share tests.
func groups(names []string, subtasks map[string]subtask, sets map[string][]*spec.Test, aggregate string) (spec.Group, error) {
	owner := map[*spec.Test]string{}
	for _, name := range names {
		for _, t := range sets[name] {
			if _, ok := owner[t]; !ok {
				owner[t] = name
			}
		}
	}
	root := spec.Group{}
	for _, name := range names {
		s := subtasks[name]
		score, ok := points.FromFloat(s.Score)
		if !ok {
			return root, spec.Fail(pkg.ErrFormat, "subtasks.json", name, "subtask %s has invalid score %g", name, s.Score)
		}
		g := spec.Group{Name: name, Aggregate: aggregate}
		included := map[string]bool{}
		for _, t := range sets[name] {
			if owner[t] != name {
				included[owner[t]] = true
				continue
			}
			g.Tests = append(g.Tests, *t)
		}
		// A sum counts every test it lists, and a group needs tests of its own to hold the subtask's points.
		requires := aggregate == "min" && len(g.Tests) > 0
		for _, other := range names {
			if !included[other] {
				continue
			}
			if requires && !slices.ContainsFunc(sets[other], func(t *spec.Test) bool { return !slices.Contains(sets[name], t) }) {
				g.Requires = append(g.Requires, other)
				continue
			}
			for _, t := range sets[name] {
				if owner[t] == other {
					g.Tests = append(g.Tests, *t)
				}
			}
		}
		share(g.Tests, score, aggregate, s.Index == 0 && s.Score == 0)
		root.Groups = append(root.Groups, g)
	}
	return root, nil
}

// share gives a min group's points to each test, as a group passes whole, and splits a sum group's points.
func share(tests []spec.Test, score points.Value, aggregate string, samples bool) {
	for i := range tests {
		tests[i].Sample = samples
		switch aggregate {
		case "min":
			tests[i].Points = score
		default:
			tests[i].Points = score / points.Value(len(tests))
			if i == len(tests)-1 {
				tests[i].Points = score - tests[i].Points*points.Value(len(tests)-1)
			}
		}
	}
}

func regular(fsys fs.FS, name string) bool {
	info, err := fs.Stat(fsys, name)
	return err == nil && info.Mode().IsRegular()
}
