package formats

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/brawler2011/gate/backend/pkg/formats/spec"
	"github.com/brawler2011/gate/backend/pkg/points"
	"github.com/stretchr/testify/require"
	"golang.org/x/tools/txtar"
)

type summary struct {
	Type, Checker, Interactor, Main             string
	Validators, Generators, Library, Statements []string
	// Groups lists "name/aggregate/tests/samples/points" for the testset and its subgroups.
	Groups []string
}

func summarize(p *spec.Problem) summary {
	s := summary{Type: p.Type + "/" + p.Grading, Main: p.MainSolution}
	name := func(program *spec.Program) string {
		if program == nil {
			return ""
		}
		return program.Name
	}
	s.Checker, s.Interactor = name(p.Checker), name(p.Interactor)
	for _, v := range p.Validators {
		s.Validators = append(s.Validators, v.Name)
	}
	for _, g := range p.Generators {
		s.Generators = append(s.Generators, g.Name)
	}
	for _, f := range p.Library {
		s.Library = append(s.Library, f.Name)
	}
	for _, st := range p.Statements {
		s.Statements = append(s.Statements, st.Language)
	}
	for g := range p.Testset.All() {
		samples, total := 0, points.Value(0)
		for _, t := range g.Tests {
			if t.Sample {
				samples++
			}
			total += t.Points
		}
		s.Groups = append(s.Groups, g.Name+"/"+cmp.Or(g.Aggregate, "sum")+"/"+itoa(len(g.Tests))+"/"+itoa(samples)+"/"+total.String())
	}
	return s
}

// tests lists the tests of the testset, parents' first.
func tests(p *spec.Problem) []spec.Test {
	var result []spec.Test
	for g := range p.Testset.All() {
		result = append(result, g.Tests...)
	}
	return result
}

func itoa(n int) string { return points.Value(n * int(points.Unit)).String() }

func TestReadTestdataPackages(t *testing.T) {
	testlib := []string{"testlib.h"}
	icpcLib := []string{"testlib.h", "testlib.h", "testlib.h"}
	cases := map[string]summary{
		"gfmt/a-plus-b": {Type: "standard/pass-fail", Checker: "checker.cpp", Validators: []string{"validator.cpp"}, Main: "solutions/ok.cpp", Generators: []string{"echo.cpp"}, Library: testlib, Statements: []string{"en", "ru"},
			Groups: []string{"/sum/0.00/0.00/0.00", "samples/sum/3.00/3.00/0.00", "secret/sum/6.00/0.00/0.00"}},
		"gfmt/interactive-guess": {Type: "interactive/pass-fail", Checker: "checker.cpp", Interactor: "interactor.cpp", Main: "solutions/ok.cpp", Library: testlib, Statements: []string{"en"},
			Groups: []string{"/sum/0.00/0.00/0.00", "samples/sum/1.00/1.00/0.00", "secret/sum/1.00/0.00/0.00"}},
		"polygon/a-plus-b": {Type: "standard/pass-fail", Checker: "check.cpp", Validators: []string{"v.cpp"}, Main: "solutions/solution_mm.cpp", Generators: []string{"echo.cpp"}, Library: testlib, Statements: []string{"en", "ru"},
			Groups: []string{"/sum/12.00/3.00/0.00"}},
		"polygon/interactive-guess": {Type: "interactive/pass-fail", Checker: "check.cpp", Validators: []string{"validator.cpp"}, Interactor: "interactor.cpp", Main: "solutions/accepted.cpp", Library: testlib, Statements: []string{"en"},
			Groups: []string{"/sum/2.00/1.00/0.00"}},
		"polygon/max-subarray": {Type: "standard/pass-fail", Checker: "check.cpp", Validators: []string{"validator.cpp"}, Main: "solutions/accepted.cpp", Generators: []string{"generator.cpp"}, Library: testlib, Statements: []string{"en"},
			Groups: []string{"/sum/4.00/2.00/0.00"}},
		"polygon/subtasks-groups": {Type: "standard/points", Checker: "check.cpp", Validators: []string{"validator.cpp"}, Main: "solutions/accepted.cpp", Library: testlib, Statements: []string{"en"},
			Groups: []string{"/sum/0.00/0.00/0.00", "1/min/1.00/1.00/40.00", "2/min/1.00/0.00/60.00"}},
		"icpc/a-plus-b": {Type: "standard/pass-fail", Checker: "check.cpp", Validators: []string{"v.cpp"}, Main: "submissions/accepted/accepted.cpp", Generators: []string{"echo.cpp"}, Library: icpcLib, Statements: []string{"en", "ru"},
			Groups: []string{"/sum/0.00/0.00/0.00", "sample/sum/3.00/3.00/0.00", "secret/sum/9.00/0.00/0.00"}},
		// An interactive input is what the interactor reads, so none is published.
		"icpc/interactive-guess": {Type: "interactive/pass-fail", Validators: []string{"validator.cpp"}, Interactor: "interactor.cpp", Main: "submissions/accepted/accepted.cpp", Library: []string{"testlib.h", "testlib.h"}, Statements: []string{"en"},
			Groups: []string{"/sum/0.00/0.00/0.00", "sample/sum/1.00/1.00/0.00", "secret/sum/1.00/0.00/0.00"}},
		// Kattis packages of version 2025-09; the .ctd input validator is not a program Gate runs.
		"icpc/different": {Type: "standard/pass-fail", Checker: "validate.cc", Validators: []string{"validate.py"}, Main: "submissions/accepted/different.c", Statements: []string{"en"},
			Groups: []string{"/sum/0.00/0.00/0.00", "sample/sum/1.00/1.00/0.00", "secret/sum/2.00/0.00/0.00"}},
		"icpc/guess": {Type: "interactive/pass-fail", Validators: []string{"validate.py"}, Interactor: "validate.cc", Main: "submissions/accepted/guess.cc", Statements: []string{"en"},
			Groups: []string{"/sum/0.00/0.00/0.00", "secret/sum/10.00/0.00/0.00"}},
		"ejudge/a-plus-b": {Type: "standard/pass-fail", Checker: "check.cpp", Main: "solution.cpp", Library: testlib, Statements: []string{"ru"},
			Groups: []string{"/sum/3.00/1.00/0.00"}},
		"pcms2/a-plus-b": {Type: "standard/pass-fail", Checker: "check.cpp", Library: testlib, Statements: []string{"en", "ru"},
			Groups: []string{"/sum/12.00/3.00/0.00"}},
		"pcms2/classic-a-plus-b": {Type: "standard/pass-fail", Checker: "check.cpp", Library: testlib, Statements: []string{"en"},
			Groups: []string{"/sum/4.00/1.00/0.00"}},
		"pcms2/interactive-guess": {Type: "interactive/pass-fail", Checker: "check.cpp", Interactor: "interactor.cpp", Library: testlib, Statements: []string{"en"},
			Groups: []string{"/sum/2.00/1.00/0.00"}},
		"pcms2/max-subarray": {Type: "standard/pass-fail", Checker: "check.cpp", Library: testlib, Statements: []string{"en"},
			Groups: []string{"/sum/4.00/2.00/0.00"}},
		"pcms2/subtasks-groups": {Type: "standard/points", Checker: "check.cpp", Library: testlib, Statements: []string{"en"},
			Groups: []string{"/sum/0.00/0.00/0.00", "1/min/1.00/1.00/40.00", "2/min/1.00/0.00/60.00"}},
	}
	for name, want := range cases {
		t.Run(name, func(t *testing.T) {
			p, err := Read(filepath.Join("..", "testdata", name))
			require.NoError(t, err)
			require.Equal(t, want, summarize(p))
		})
	}
}

func TestPolygonGroups(t *testing.T) {
	p, err := Read(unpack(t, "polygon-groups"))
	require.NoError(t, err)
	require.Equal(t, [2]string{"standard", "points"}, [2]string{p.Type, p.Grading})
	require.Equal(t, [2]string{"input.txt", "output.txt"}, [2]string{p.InputFile, p.OutputFile})
	require.Equal(t, "gen.cpp", p.Generators[0].Path)
	require.Equal(t, spec.Group{Groups: []spec.Group{
		{Name: "samples", Aggregate: "sum", Feedback: "complete", Tests: []spec.Test{{Input: "tests/01", Sample: true, Ordinal: 1}}},
		{Name: "main", Aggregate: "min", Feedback: "points", Requires: []string{"samples"}, Tests: []spec.Test{
			{Steps: []spec.Step{{Generator: "gen.cpp", Args: []string{"a b", "2"}}}, Points: 100 * points.Unit, Ordinal: 2},
			{Steps: []spec.Step{{Generator: "gen.cpp", Args: []string{"3"}}}, Points: 100 * points.Unit, Ordinal: 3},
		}},
	}}, p.Testset)
}

func TestPolygonPretests(t *testing.T) {
	p, err := Read(filepath.Join("..", "testdata", "polygon", "subtasks-groups"))
	require.NoError(t, err)
	var marks []bool
	for _, test := range tests(p) {
		marks = append(marks, test.Pretest)
	}
	require.Equal(t, []bool{true, false}, marks, "the pretest repeats test 1's input")
}

func TestPolygonPretestMatching(t *testing.T) {
	dir := unpack(t, "polygon-pretests")
	p, err := Read(dir)
	require.NoError(t, err)
	var marks []bool
	for _, test := range tests(p) {
		marks = append(marks, test.Pretest)
	}
	require.Equal(t, []bool{true, false, true, true}, marks)

	write(t, dir, "pretests/03", "5\n")
	_, err = Read(dir)
	require.ErrorContains(t, err, "pretest 3 is not one of the tests")
}

func TestPolygonTutorialKeepsProblemTeX(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "p")
	require.NoError(t, os.CopyFS(dir, os.DirFS(filepath.Join("..", "testdata", "polygon", "interactive-guess"))))
	for _, name := range []string{"legend", "input", "output", "notes"} {
		require.NoError(t, os.Remove(filepath.Join(dir, "statement-sections", "english", name+".tex")))
	}
	p, err := Read(dir)
	require.NoError(t, err)
	require.Equal(t, "statements/english/problem.tex", p.Statements[0].TeX)
	require.Equal(t, "statement-sections/english/tutorial.tex", p.Statements[0].Sections["tutorial"])
}

// A tutorial in a language without a statement still reaches the site.
func TestICPCTutorialWithoutItsStatement(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "p")
	require.NoError(t, os.CopyFS(dir, os.DirFS(filepath.Join("..", "testdata", "icpc", "a-plus-b"))))
	write(t, dir, "problem_statement/solution.de.tex", "Lösung\n")
	p, err := Read(dir)
	require.NoError(t, err)
	var tutorials []string
	for _, s := range p.Statements {
		tutorials = append(tutorials, s.Tutorial)
	}
	require.Contains(t, tutorials, "problem_statement/solution.de.tex")
}

func TestPolygonResources(t *testing.T) {
	p, err := Read(unpack(t, "polygon-resources"))
	require.NoError(t, err)
	require.Equal(t, []spec.File{{Name: "testlib.h", Path: "files/testlib.h"}, {Name: "helper.inc", Path: "files/helper.inc"}}, p.Library)
}

// Graders come from include/<language>; Python 2 is left out, Kattis's main.py becomes the grader.py entry, and copies beside a submission are dropped.
func TestICPCGraders(t *testing.T) {
	p, err := Read(filepath.Join("..", "testdata", "icpc", "grader-sum"))
	require.NoError(t, err)
	require.Equal(t, []spec.File{{Name: "Main.java", Path: "include/java/Main.java"}, {Name: "adder.h", Path: "include/cpp/adder.h"}, {Name: "grader.cpp", Path: "include/cpp/grader.cpp"},
		{Name: "grader.py", Path: "include/python3/main.py"}, {Name: "main.rs", Path: "include/rust/main.rs"}}, p.Graders)
	require.Equal(t, "adder", p.SolutionName)
	require.Contains(t, p.Solutions, spec.Program{File: spec.File{Name: "adder.cc", Path: "submissions/accepted/copied/adder.cc"}, Dependencies: map[string]string{}, Verdicts: []string{"OK"}})
	require.Empty(t, p.Library)
}

// A grader in a subfolder, such as a Java package, leaves its language out; clashing names leave out the later language.
func TestICPCGradersLeftOut(t *testing.T) {
	dir := unpack(t, "icpc-groups")
	write(t, dir, "include/cpp/grader.h", "int f();\n")
	write(t, dir, "include/cpp/grader.cpp", "int main() {}\n")
	write(t, dir, "include/c/grader.h", "int g();\n")
	write(t, dir, "include/c/grader.c", "int main() {}\n")
	write(t, dir, "include/java/Main.java", "public class Main {}\n")
	write(t, dir, "include/java/util/Helper.java", "package util;\n")
	p, err := Read(dir)
	require.NoError(t, err)
	require.Equal(t, []spec.File{{Name: "grader.cpp", Path: "include/cpp/grader.cpp"}, {Name: "grader.h", Path: "include/cpp/grader.h"}}, p.Graders)
	require.Equal(t, "grader", p.SolutionName)
}

// generators/ of BAPCtools packages also holds test data and folders of several generators.
func TestICPCGeneratorFolders(t *testing.T) {
	dir := unpack(t, "icpc-groups")
	write(t, dir, "generators/manual/edge.in", "1\n")
	write(t, dir, "generators/gens/a.cpp", "int main() {}\n")
	write(t, dir, "generators/gens/b.cpp", "int main() {}\n")
	write(t, dir, "generators/gens/util.h", "\n")
	p, err := Read(dir)
	require.NoError(t, err)
	var names []string
	for _, g := range p.Generators {
		names = append(names, g.Path)
		require.Equal(t, []spec.File{{Name: "util.h", Path: "generators/gens/util.h"}}, g.Files)
	}
	require.Equal(t, []string{"generators/gens/a.cpp", "generators/gens/b.cpp"}, names)
}

func TestPolygonGraders(t *testing.T) {
	p, err := Read(unpack(t, "polygon-graders"))
	require.NoError(t, err)
	require.Equal(t, []spec.File{{Name: "grader.cpp", Path: "files/grader.cpp"}, {Name: "adder.h", Path: "files/adder.h"}}, p.Graders)
	require.Equal(t, []spec.File{{Name: "adder.h", Path: "files/adder.h"}, {Name: "testlib.h", Path: "files/testlib.h"}}, p.Library)
}

// Subtasks become groups of the tests they list first; one that lists another's tests requires it. The checker runs behind the CMS adapter.
func TestTPS(t *testing.T) {
	p, err := Read(filepath.Join("..", "testdata", "tps", "sum"))
	require.NoError(t, err)
	require.Equal(t, summary{Type: "standard/points", Checker: "checker.cpp", Main: "solution/sum.cpp", Validators: []string{"validator.cpp"}, Generators: []string{"gen.cpp"}, Statements: []string{"en"},
		Groups: []string{"/sum/0.00/0.00/0.00", "samples/min/1.00/1.00/0.00", "small/min/2.00/0.00/80.00", "full/min/1.00/0.00/60.00"}}, summarize(p))
	require.Equal(t, "cms-checker", p.Checker.Adapter)
	require.Equal(t, "tps-validator", p.Validators[0].Adapter, "the validator takes the subtask as its first argument")
	require.Equal(t, []string{"small"}, p.Testset.Groups[2].Requires)
	require.Equal(t, "gen/manual/sample-1.in", p.Testset.Groups[0].Tests[0].Input)
	require.Equal(t, []spec.Step{{Generator: "gen/gen.cpp", Args: []string{"1000000000", "2000000000"}}}, p.Testset.Groups[2].Tests[0].Steps)
	verdicts := map[string][]string{}
	for _, s := range p.Solutions {
		verdicts[s.Name] = s.Verdicts
	}
	require.Equal(t, map[string][]string{"sum.cpp": {"OK"}, "off.cpp": nil, "wrong.cpp": {"WA", "PE", "OLE"}}, verdicts)

	p, err = Read(unpack(t, "tps-shipped"))
	require.NoError(t, err)
	require.Equal(t, 1500, p.TimeLimitMs)
	require.Equal(t, spec.Test{Input: "tests/1-01.in", Answer: "tests/1-01.out", Points: 30 * points.Unit}, p.Testset.Groups[1].Tests[0])
	require.Equal(t, []string{"a"}, p.Testset.Groups[2].Requires)

	partial := unpack(t, "tps-shipped")
	write(t, partial, "tests/mapping", "samples 0-01\nsamples 0-02\na 1-01\na 0-01\nb 1-01\nb 2-01\n")
	q, err := Read(partial)
	require.NoError(t, err)
	require.Equal(t, []string{"samples/min/2.00/2.00/0.00", "a/min/2.00/0.00/60.00", "b/min/2.00/0.00/140.00"}, summarize(q).Groups[1:], "a copies the one sample it lists, b the test of a")
	require.Empty(t, q.Testset.Groups[1].Requires)

	only := unpack(t, "tps-shipped")
	write(t, only, "tests/mapping", "samples 0-01\na 1-01\nb 1-01\nb 0-01\nb 1-01\n")
	q, err = Read(only)
	require.NoError(t, err)
	require.Equal(t, []string{"samples/min/1.00/1.00/0.00", "a/min/1.00/0.00/30.00", "b/min/2.00/0.00/140.00"}, summarize(q).Groups[1:], "b, made only of other subtasks' tests, copies them once each")
	require.Empty(t, q.Testset.Groups[2].Requires)

	sum := unpack(t, "tps-shipped")
	write(t, sum, "problem.json", `{"name": "cup", "type": "Batch", "score_type": "Sum"}`)
	q, err = Read(sum)
	require.NoError(t, err)
	require.Equal(t, []string{"samples/sum/1.00/1.00/0.00", "a/sum/1.00/0.00/30.00", "b/sum/2.00/0.00/70.00"}, summarize(q).Groups[1:], "a sum splits its points over every test it lists")
	require.Empty(t, q.Testset.Groups[2].Requires)
	var validators []string
	for _, v := range p.Validators {
		validators = append(validators, v.Name+strings.Join(v.Groups, ","))
	}
	require.Equal(t, []string{"validator.cpp", "sensitive.cpp", "a.cppa"}, validators)
	require.Equal(t, []spec.File{{Name: "testlib.h", Path: "checker/testlib.h", Pinned: true}}, p.Library, "one testlib.h, the checker's")
	require.Equal(t, "checker/testlib.h", p.Validators[0].Dependencies["testlib.h"])
	upstream := unpack(t, "tps-shipped")
	write(t, upstream, "checker/testlib.h", "#define VERSION \"0.9.41\"\n")
	q, err = Read(upstream)
	require.NoError(t, err)
	require.Empty(t, q.Checker.Adapter, "a checker on upstream testlib speaks its protocol")
	require.Equal(t, []spec.File{{Name: "testlib.h", Path: "checker/testlib.h"}}, q.Library, "Gate's testlib.h replaces an upstream copy")
	var graders, attachments []string
	for _, g := range p.Graders {
		graders = append(graders, g.Path)
	}
	for _, a := range p.Attachments {
		attachments = append(attachments, a.Path)
	}
	require.Equal(t, []string{"grader/cpp/cup.h", "grader/cpp/grader.cpp", "grader/java/grader.java"}, graders)
	require.Equal(t, "cup", p.SolutionName)
	require.Equal(t, []string{"public/cpp/cup.cpp", "public/examples/01.in"}, attachments)

	communication := unpack(t, "tps-shipped")
	write(t, communication, "problem.json", `{"name": "cup", "type": "Communication", "num_processes": 2}`)
	write(t, communication, "grader/manager.cpp", "int main() {}\n")
	q, err = Read(communication)
	require.NoError(t, err)
	require.Equal(t, "communication", q.Type)
	require.Equal(t, 2, q.Processes)
	require.Equal(t, spec.Program{File: spec.File{Name: "manager.cpp", Path: "grader/manager.cpp"}, Dependencies: map[string]string{}, Adapter: "tps-interactor", Args: []string{"scores"}}, *q.Interactor)
	require.Nil(t, q.Checker, "without has_checker the manager scores the test")
	write(t, communication, "problem.json", `{"name": "cup", "type": "Communication", "has_checker": true}`)
	q, err = Read(communication)
	require.NoError(t, err)
	require.Empty(t, q.Interactor.Args)
	require.Equal(t, "cms-checker", q.Checker.Adapter)
}

func TestTPSRejectsWhatGateLacks(t *testing.T) {
	for name, c := range map[string]struct{ file, text, want string }{
		"two steps":      {"problem.json", `{"name": "x", "type": "TwoSteps"}`, "TPS task type TwoSteps is not supported"},
		"no manager":     {"problem.json", `{"name": "x", "type": "Communication"}`, "a communication task needs grader/manager.cpp"},
		"score type":     {"problem.json", `{"name": "x", "type": "Batch", "score_type": "GroupMul"}`, "score type GroupMul is not supported"},
		"validator args": {"subtasks.json", `{"global_validators": ["validator.cpp 5"], "subtasks": {"a": {"index": 0, "score": 100}}}`, "validator command"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := unpack(t, "tps-shipped")
			write(t, dir, c.file, c.text)
			_, err := Read(dir)
			require.ErrorContains(t, err, c.want)
		})
	}
	dir := t.TempDir()
	write(t, dir, "task.yaml", "name: x\n")
	_, err := Read(dir)
	require.ErrorContains(t, err, "Italian format (task.yaml)")

	dir = filepath.Join(t.TempDir(), "sum")
	require.NoError(t, os.CopyFS(dir, os.DirFS(filepath.Join("..", "testdata", "tps", "sum"))))
	write(t, dir, "gen/input.header", "secret\n")
	_, err = Read(dir)
	require.ErrorContains(t, err, "gen/input.header, which TPS adds to every generated input, is not supported")
}

func TestICPCGroups(t *testing.T) {
	p, err := Read(unpack(t, "icpc-groups"))
	require.NoError(t, err)
	require.Equal(t, summary{Type: "standard/pass-fail", Checker: "checker.cpp",
		Groups: []string{"/sum/0.00/0.00/0.00", "sample/sum/1.00/1.00/0.00", "secret/sum/0.00/0.00/0.00", "secret/group1/sum/1.00/0.00/0.00", "secret/group2/sum/0.00/0.00/0.00", "secret/group2/nested/sum/1.00/0.00/0.00"}}, summarize(p))
	require.Equal(t, "output_validators/checker/checker.cpp", p.Checker.Path)
	require.Equal(t, []spec.File{{Name: "testlib.h", Path: "output_validators/checker/testlib.h"}}, p.Checker.Files)
	require.Empty(t, tests(p)[2].Answer)
}

// Programs that include testlib.h speak it; others run behind the ICPC adapter for their role, which takes the flags per group.
func TestICPCAdapters(t *testing.T) {
	adapters := func(p *spec.Problem) []string {
		result := []string{p.Checker.Adapter}
		for _, v := range p.Validators {
			result = append(result, v.Adapter)
		}
		return result
	}
	p, err := Read(filepath.Join("..", "testdata", "icpc", "a-plus-b"))
	require.NoError(t, err)
	require.Equal(t, []string{"", ""}, adapters(p))
	p, err = Read(filepath.Join("..", "testdata", "icpc", "icpc-protocol"))
	require.NoError(t, err)
	require.Equal(t, []string{"icpc-checker", "icpc-validator"}, adapters(p))

	dir := filepath.Join(t.TempDir(), "float-default")
	require.NoError(t, os.CopyFS(dir, os.DirFS(filepath.Join("..", "testdata", "icpc", "float-default"))))
	p, err = Read(dir)
	require.NoError(t, err)
	require.Equal(t, "default_validator.cpp", p.Checker.Name)
	require.Equal(t, []string{"icpc-checker"}, adapters(p))
	require.Empty(t, p.Checker.Args)
	for g := range p.Testset.All() {
		if len(g.Tests) > 0 {
			require.Equal(t, []string{"0.00", "float_tolerance", "1e-6"}, g.CheckerArgs, g.Name)
		}
	}
	write(t, dir, "data/secret/testdata.yaml", "output_validator_flags: float_tolerance 1e-3\n")
	p, err = Read(dir)
	require.NoError(t, err)
	require.Equal(t, []string{"0.00", "float_tolerance", "1e-6", "float_tolerance", "1e-3"}, p.Testset.Groups[1].CheckerArgs, "group flags follow validator_flags")
	write(t, dir, "data/secret/testdata.yaml", "output_validator_flags: {name: v, flags: x}\n")
	_, err = Read(dir)
	require.ErrorContains(t, err, "output_validator_flags per validator is not supported")
}

// The ICPC default grader settings are inherited down data/ and resolved per group.
func TestICPCScoring(t *testing.T) {
	dir := unpack(t, "icpc-scoring")
	p, err := Read(dir)
	require.NoError(t, err)
	require.Equal(t, [2]string{"standard", "points"}, [2]string{p.Type, p.Grading})
	test := func(input string, ordinal int, score points.Value, sample bool) spec.Test {
		return spec.Test{Input: input, Answer: strings.TrimSuffix(input, ".in") + ".ans", Points: score * points.Unit, Ordinal: ordinal, Sample: sample}
	}
	require.Equal(t, spec.Group{Aggregate: "sum", Groups: []spec.Group{
		{Name: "sample", Aggregate: "sum", Tests: []spec.Test{test("data/sample/1.in", 1, 0, true)}},
		{Name: "secret", Aggregate: "sum", Tests: []spec.Test{test("data/secret/z.in", 5, 1, false)}, Groups: []spec.Group{
			{Name: "secret/group1", Aggregate: "min", StopOnFailure: true, ValidatorArgs: []string{"--max", "10"},
				Tests: []spec.Test{test("data/secret/group1/a.in", 2, 30, false), test("data/secret/group1/b.in", 3, 30, false)}},
			{Name: "secret/group2", Aggregate: "min", Tests: []spec.Test{test("data/secret/group2/c.in", 4, 70, false)}},
		}},
	}}, p.Testset)
	write(t, dir, "problem.yaml", "name: Scoring\ntype: scoring submit-answer\nvalidation: custom\n")
	p, err = Read(dir)
	require.NoError(t, err)
	require.Equal(t, [2]string{"output-only", "points"}, [2]string{p.Type, p.Grading})
	require.Equal(t, 30*points.Unit, p.Testset.Groups[1].Groups[0].Tests[0].Points, "submit-answer keeps the scoring testset")
	write(t, dir, "problem.yaml", "name: Scoring\ntype: scoring\nvalidation: custom interactive\n")
	p, err = Read(dir)
	require.NoError(t, err)
	require.Equal(t, [2]string{"interactive", "points"}, [2]string{p.Type, p.Grading})
	require.NotNil(t, p.Interactor)
	require.Equal(t, 30*points.Unit, p.Testset.Groups[1].Groups[0].Tests[0].Points, "an interactive problem keeps the scoring testset")
	write(t, dir, "problem.yaml", "name: Scoring\ntype: scoring\nvalidation: custom interactive multi-pass\n")
	p, err = Read(dir)
	require.NoError(t, err)
	require.Equal(t, [2]any{"interactive", 2}, [2]any{p.Type, p.Passes}, "multi-pass problems run two passes unless limits say otherwise")
	write(t, dir, "problem.yaml", "name: Scoring\ntype: scoring\nvalidation: custom multi-pass\nlimits:\n  validation_passes: 40\n")
	_, err = Read(dir)
	require.ErrorContains(t, err, "validation_passes must be from 2 to 32")
	write(t, dir, "problem.yaml", "name: Scoring\ntype: scoring\nvalidation: custom\ngrading:\n  on_reject: first_error\n")
	p, err = Read(dir)
	require.NoError(t, err)
	for g := range p.Testset.All() {
		require.True(t, g.StopOnFailure, "problem.yaml grading overrides every group as on_reject: break")
	}
	write(t, dir, "problem.yaml", "name: Scoring\ntype: scoring\nvalidation: custom\n")
	write(t, dir, "data/secret/group2/testdata.yaml", "grader_flags: min accept_if_any_accepted\naccept_score: 70\n")
	p, err = Read(dir)
	require.NoError(t, err, "the flag only decides acceptance, which a continuing parent ignores")
	require.Equal(t, "min", p.Testset.Groups[1].Groups[1].Aggregate)
	write(t, dir, "data/secret/testdata.yaml", "on_reject: break\n")
	_, err = Read(dir)
	require.ErrorContains(t, err, "grader flag \"accept_if_any_accepted\" under on_reject: break is not supported")
	require.NoError(t, os.Remove(filepath.Join(dir, "data/secret/testdata.yaml")))
	for config, feature := range map[string]string{
		"grading: custom\n": "grading \"custom\" is not supported",
		"grader_flags: .\n": "grader flag \".\" is not supported",
		"reject_score: 1\n": "reject_score other than 0 is not supported",
	} {
		write(t, dir, "data/secret/group2/testdata.yaml", config)
		_, err := Read(dir)
		require.ErrorContains(t, err, feature)
	}
}

// Legacy packages name problems per language and list authors, as Kattis accepts.
// icpcAPlusB copies the ICPC A+B package with files changed; an empty text removes a file.
func icpcAPlusB(t *testing.T, files map[string]string) string {
	dir := t.TempDir()
	require.NoError(t, os.CopyFS(dir, os.DirFS(filepath.Join("..", "testdata", "icpc", "a-plus-b"))))
	for name, text := range files {
		if text == "" {
			require.NoError(t, os.Remove(filepath.Join(dir, name)))
			continue
		}
		write(t, dir, name, text)
	}
	return dir
}

// Without a limit in problem.yaml, the one problemtools and BAPCtools settled on in .timelimit applies.
func TestICPCTimelimitFile(t *testing.T) {
	p, err := Read(icpcAPlusB(t, map[string]string{"problem.yaml": "name: A+B\nvalidation: custom\n", ".timelimit": "2.5\n"}))
	require.NoError(t, err)
	require.Equal(t, 2500, p.TimeLimitMs)
}

// ICPC packages label Norwegian Bokmål statements "no".
func TestICPCNorwegianStatement(t *testing.T) {
	p, err := Read(icpcAPlusB(t, map[string]string{"problem_statement/problem.no.tex": "\\problemname{A+B}\nLegg sammen.\n"}))
	require.NoError(t, err)
	require.True(t, slices.ContainsFunc(p.Statements, func(s spec.Statement) bool { return s.Language == "nb" }))
}

// A checker that includes testlib.h without one beside it compiles with the package's copy from another folder, else with Gate's.
func TestCheckerWithoutTestlibBesideIt(t *testing.T) {
	p, err := Read(icpcAPlusB(t, map[string]string{"output_validators/testlib.h": ""}))
	require.NoError(t, err)
	require.Equal(t, "input_validators/testlib.h", p.Checker.Dependencies["testlib.h"])

	p, err = Read(icpcAPlusB(t, map[string]string{"output_validators/testlib.h": "", "input_validators/testlib.h": "", "generators/testlib.h": ""}))
	require.NoError(t, err)
	require.Equal(t, "testlib.h", p.Checker.Dependencies["testlib.h"])
	require.Contains(t, p.Library, spec.File{Name: "testlib.h", Path: "testlib.h", System: true})
}

func TestICPCLegacyMetadata(t *testing.T) {
	dir := unpack(t, "icpc-scoring")
	write(t, dir, "problem.yaml", "name:\n  sv: Multationer\n  en: Multations\nauthor:\n  - A\n  - B\ntype: scoring\nvalidation: custom\n")
	p, err := Read(dir)
	require.NoError(t, err)
	require.Equal(t, "Multations", p.Title)
}

// A legacy validator's score.txt is bounded by the top of the group's range.
func TestICPCCustomScore(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "icpc-score")
	require.NoError(t, os.CopyFS(dir, os.DirFS(filepath.Join("..", "testdata", "icpc", "icpc-score"))))
	p, err := Read(dir)
	require.NoError(t, err)
	var got []points.Value
	for _, test := range tests(p) {
		got = append(got, test.Points)
	}
	require.Equal(t, []points.Value{0, 0, 40 * points.Unit, 40 * points.Unit, 60 * points.Unit}, got, "ignore_sample still zeroes the samples")
	require.False(t, p.Testset.Groups[1].Groups[0].StopOnFailure, "a partial score must not stop a min group")
	write(t, dir, "data/secret/group1/testdata.yaml", "on_reject: break\nrange: 0 40\ngrader_flags: max\n")
	_, err = Read(dir)
	require.ErrorContains(t, err, "on_reject: break over several parts")
	write(t, dir, "data/secret/group1/testdata.yaml", "range: 0 40\n")
	_, err = Read(dir)
	require.ErrorContains(t, err, "cannot be summed over several parts")
	write(t, dir, "data/secret/group1/testdata.yaml", "range: 0 inf\ngrader_flags: min\n")
	_, err = Read(dir)
	require.ErrorContains(t, err, "needs a finite range")
}

// 2025-09 scores map onto the group tree: all-or-nothing and min groups give each test the group's score, sum groups average it.
func TestICPCCurrentScoring(t *testing.T) {
	dir := unpack(t, "icpc-current-scoring")
	p, err := Read(dir)
	require.NoError(t, err)
	require.Equal(t, [3]string{"standard", "points", "default_validator.cpp"}, [3]string{p.Type, p.Grading, p.Checker.Name})
	test := func(stem string, ordinal int, score points.Value) spec.Test {
		return spec.Test{Input: "data/" + stem + ".in", Answer: "data/" + stem + ".ans", Points: score * points.Unit, Ordinal: ordinal}
	}
	sample := test("sample/1", 1, 0)
	sample.Sample, sample.StatementOutput = true, "data/sample/1.out"
	require.Equal(t, spec.Group{Aggregate: "sum", Groups: []spec.Group{
		{Name: "sample", Aggregate: "sum", Tests: []spec.Test{sample}},
		{Name: "secret", Aggregate: "sum", CheckerArgs: []string{"case_sensitive"}, Groups: []spec.Group{
			{Name: "secret/1-easy", Aggregate: "min", StopOnFailure: true, Requires: []string{"sample"}, CheckerArgs: []string{"0.00", "case_sensitive"},
				Tests: []spec.Test{test("secret/1-easy/a", 2, 30), test("secret/1-easy/nested/b", 3, 30)}},
			{Name: "secret/2-sum", Aggregate: "avg", Requires: []string{"secret/1-easy"}, CheckerArgs: []string{"0.00", "float_tolerance", "1e-6"},
				Tests: []spec.Test{test("secret/2-sum/c", 4, 70), test("secret/2-sum/d", 5, 70)}},
		}},
	}}, p.Testset)
	half := 65 * points.Unit
	var solutions []string
	for _, s := range p.Solutions {
		solutions = append(solutions, s.Path+" "+strings.Join(s.Verdicts, ","))
	}
	require.Equal(t, []string{"submissions/accepted/first.cpp OK", "submissions/accepted/ok.cpp OK", "submissions/partial/half.py WA,PE,OLE",
		"submissions/scored/third.cpp OK,WA,PE,OLE,TLE,RE,MLE,POINTS"}, solutions, "a rule with only a score runs the submission too")
	require.Equal(t, &half, p.Solutions[2].Points)
	require.Equal(t, "submissions/accepted/first.cpp", p.MainSolution)
	require.Equal(t, "Scoring", p.Title)
	require.Equal(t, []spec.Statement{{Language: "en", Markdown: "statement/problem.en.md"}, {Language: "ru", Title: "Баллы", PDF: "problem.ru.pdf"}}, p.Statements)
	require.Equal(t, []spec.File{{Name: "tool.py", Path: "attachments/tool.py"}}, p.Attachments)

	write(t, dir, "data/secret/test_group.yaml", "score_aggregation: pass-fail\n")
	p, err = Read(dir)
	require.NoError(t, err)
	secret := p.Testset.Groups[1]
	require.Equal(t, [2]string{"min", "min"}, [2]string{secret.Aggregate, secret.Groups[1].Aggregate}, "all-or-nothing secret makes every group so")
	require.Equal(t, 100*points.Unit, secret.Groups[1].Tests[0].Points)
	write(t, dir, "data/secret/test_group.yaml", "")

	write(t, dir, "data/test_group.yaml", "input_validator_args: [--n, 5]\noutput_validator_args: [float_tolerance, \"1E-6\"]\n")
	p, err = Read(dir)
	require.NoError(t, err)
	args := map[string][2][]string{}
	for g := range p.Testset.All() {
		args[g.Name] = [2][]string{g.ValidatorArgs, g.CheckerArgs}
	}
	root := []string{"float_tolerance", "1E-6"}
	withWorth := append([]string{"0.00"}, root...)
	require.Equal(t, map[string][2][]string{"": {}, "sample": {{"--n", "5"}, withWorth}, "secret": {{"--n", "5"}, root},
		"secret/1-easy": {{"--n", "5"}, withWorth}, "secret/2-sum": {{"--n", "5"}, {"0.00", "float_tolerance", "1e-6"}}}, args, "data/test_group.yaml applies to every group that sets nothing else")
	write(t, dir, "data/test_group.yaml", "")

	for file, change := range map[string][2]string{
		"problem.yaml":                              {"problem_format_version: 2025-09\nname: X\ntype: [pass-fail, multi-pass]\n", "multi-pass problem needs an output validator"},
		"data/secret/2-sum/test_group.yaml":         {"max_score: 70\nscore_aggregation: sum\nscore_mode: absolute\n", "score_mode absolute is not supported"},
		"data/secret/1-easy/test_group.yaml":        {"score_aggregation: min\n", "unbounded max_score"},
		"data/secret/2-sum/c.yaml":                  {"args: [x]\n", "args of a single test case are not supported"},
		"data/secret/2-sum/c.files/f.txt":           {"x", "input files are not supported"},
		"data/secret/1-easy/nested/test_group.yaml": {"", "test data groups cannot nest"},
		"data/sample/test_group.yaml":               {"scoring: {score: 1}\n", "field scoring not found"},
	} {
		t.Run(change[1], func(t *testing.T) {
			dir := unpack(t, "icpc-current-scoring")
			write(t, dir, file, change[0])
			_, err := Read(dir)
			require.ErrorContains(t, err, change[1])
		})
	}
	write(t, dir, "output_validator/validate.py", "import sys\nsys.exit(42)\n")
	write(t, dir, "problem.yaml", "problem_format_version: 2025-09\nname: X\ntype: [scoring, multi-pass]\nlimits:\n  validation_passes: 3\n")
	p, err = Read(dir)
	require.NoError(t, err)
	require.Equal(t, [2]string{"standard", "validate.py"}, [2]string{p.Type, p.Checker.Name})
	require.Equal(t, 3, p.Passes)
	write(t, dir, "problem.yaml", "problem_format_version: 2026-01\nname: X\n")
	_, err = Read(dir)
	require.ErrorContains(t, err, "problem format version 2026-01 is not supported")
}

// Without a time limit the build derives one by the format's rule; an explicit limit keeps the rule for its checks.
func TestICPCTimeLimits(t *testing.T) {
	for _, c := range []struct {
		name, fixture, yaml string
		timeMs, memoryMb    int
		rule                spec.TimeRule
	}{
		{"legacy defaults", "icpc-scoring", "type: scoring\nvalidation: custom\n", 0, 2048, spec.TimeRule{AcceptedFactor: 5, TLEFactor: 2, ResolutionMs: 1000}},
		{"legacy limits", "icpc-scoring", "type: scoring\nvalidation: custom\nlimits:\n  time: 2.5\n  memory: 512\n  time_multiplier: 3\n  time_safety_margin: 1.5\n", 2500, 512, spec.TimeRule{AcceptedFactor: 3, TLEFactor: 1.5, ResolutionMs: 1000}},
		{"current defaults", "icpc-current-scoring", "problem_format_version: 2025-09\ntype: scoring\nname: Scoring\n", 0, 2048, spec.TimeRule{AcceptedFactor: 2, TLEFactor: 1.5, ResolutionMs: 1000}},
		{"current limits", "icpc-current-scoring", "problem_format_version: 2025-09\ntype: scoring\nname: Scoring\nlimits:\n  time_limit: 3\n  time_resolution: 0.1\n  time_multipliers:\n    ac_to_time_limit: 1.5\n    time_limit_to_tle: 4\n", 3000, 2048, spec.TimeRule{AcceptedFactor: 1.5, TLEFactor: 4, ResolutionMs: 100}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := unpack(t, c.fixture)
			write(t, dir, "problem.yaml", c.yaml)
			p, err := Read(dir)
			require.NoError(t, err)
			require.Equal(t, c.timeMs, p.TimeLimitMs)
			require.Equal(t, c.memoryMb, p.MemoryLimitMb)
			require.Equal(t, &c.rule, p.TimeRule)
		})
	}
}

// A sample's .interaction is its statement example in both ICPC versions; the spec forbids other statement files beside it.
func TestICPCSampleInteraction(t *testing.T) {
	read := func(source string, extra map[string]string) (*spec.Problem, error) {
		dir := filepath.Join(t.TempDir(), source)
		require.NoError(t, os.CopyFS(dir, os.DirFS(filepath.Join("..", "testdata", "icpc", source))))
		for name, text := range extra {
			require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600))
		}
		return Read(dir)
	}
	sample := func(p *spec.Problem) spec.Test {
		for g := range p.Testset.All() {
			for _, test := range g.Tests {
				if test.Sample {
					return test
				}
			}
		}
		t.Fatal("no sample")
		return spec.Test{}
	}
	p, err := read("guess", map[string]string{"data/sample/1.in": "995\n"})
	require.NoError(t, err)
	require.Equal(t, "data/sample/1.interaction", sample(p).Interaction)
	p, err = read("interactive-guess", map[string]string{"data/sample/01.interaction": "<1\n>1\n"})
	require.NoError(t, err)
	require.Equal(t, "data/sample/01.interaction", sample(p).Interaction)
	_, err = read("guess", map[string]string{"data/sample/1.in": "995\n", "data/sample/1.in.statement": "995\n"})
	require.ErrorContains(t, err, "cannot have data/sample/1.in.statement")
}

func TestICPCRejectsSeveralOutputValidators(t *testing.T) {
	_, err := Read(unpack(t, "icpc-two-output-validators"))
	require.ErrorContains(t, err, "2 output validators")
}

// Packages Gate cannot build are rejected at import, saying why.
func TestReadExplainsUnsupportedPackages(t *testing.T) {
	for want, files := range map[string]map[string]string{
		"not an ICPC package: there is no data/ directory": {"problem.yaml": "name: X\n", "tests/1.in": "1\n"},
		"data/generator.sh makes them":                     {"problem.yaml": "name: X\n", "data/generator.sh": "", "data/sample/testdata.yaml": ""},
		"generators/generators.yaml makes them":            {"problem.yaml": "problem_format_version: 2025-09\nname: X\n", "generators/generators.yaml": "", "data/sample/.gitkeep": ""},
		"data/ has no test cases: add .in files":           {"problem.yaml": "name: X\n", "data/secret/1.ans": "1\n"},
		"asks for a custom output validator":               {"problem.yaml": "name: X\nvalidation: custom\n", "data/secret/1.in": "1\n"},
		"has only problem.properties":                      {"problem.properties": "name = X\n", "Check.java": ""},
	} {
		t.Run(want, func(t *testing.T) {
			dir := t.TempDir()
			for name, content := range files {
				write(t, dir, name, content)
			}
			_, err := Read(dir)
			require.ErrorContains(t, err, want)
		})
	}
}

// Classic PCMS2 judges through a %icpc script and keeps jury files in the root.
func TestClassicPCMS2(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "problem.xml", `<problem
    id      = "neerc.2017.main.sum"
    version = "1.0"
>
    <judging>
        <script type = "%icpc">
            <testset test-count = "2" input-href = "tests/##" answer-href = "tests/##.a"
                input-name = "sum.in" output-name = "*" time-limit = "2.5s" memory-limit = "268435456"/>
            <verifier type = "%testlib"><binary executable-id = "java.check" file = "Check.jar"/></verifier>
        </script>
        <script type = "%ioi"><testset name = "main" input-href = "tests/##" answer-href = "tests/##.a"/></script>
    </judging>
</problem>`)
	write(t, dir, "Check.java", "class Check {}\n")
	write(t, dir, "Tests.java", "class Tests {}\n")
	write(t, dir, "sum_ok.c++", "int main() {}\n")
	write(t, dir, "sum_wa.dpr", "begin end.\n")
	write(t, dir, "sum.tex", "\\begin{problem}{Sum}{sum.in}{standard output}{2.5 seconds}\n\\exmp{1}{1}\n")
	write(t, dir, "tests/01", "1\n")
	write(t, dir, "tests/01.a", "1\n")
	write(t, dir, "tests/02", "2\n")
	p, err := Read(dir)
	require.NoError(t, err)
	require.Equal(t, "Sum", p.Title)
	require.Equal(t, [4]any{2500, 256, "sum.in", ""}, [4]any{p.TimeLimitMs, p.MemoryLimitMb, p.InputFile, p.OutputFile})
	require.Equal(t, "Check.java", p.Checker.Path)
	var solutions []string
	for _, s := range p.Solutions {
		solutions = append(solutions, s.Path)
	}
	require.Equal(t, []string{"sum_ok.c++", "sum_wa.dpr"}, solutions)
	require.Equal(t, []spec.Test{{Input: "tests/01", Answer: "tests/01.a", Sample: true, Ordinal: 1}, {Input: "tests/02", Ordinal: 2}}, tests(p))
	require.Equal(t, "en", p.Statements[0].Language)

	// Old statements are windows-1251.
	write(t, dir, "sum.tex", "\\begin{problem}{\xd1\xf3\xec\xec\xe0}{sum.in}{}{}\n")
	p, err = Read(dir)
	require.NoError(t, err)
	require.Equal(t, [2]string{"Сумма", "ru"}, [2]string{p.Title, p.Statements[0].Language})

	require.NoError(t, os.Remove(filepath.Join(dir, "tests", "02")))
	_, err = Read(dir)
	require.ErrorContains(t, err, "test 2 input tests/02 is missing")

	write(t, dir, "tests/02", "2\n")
	xml, err := os.ReadFile(filepath.Join(dir, "problem.xml"))
	require.NoError(t, err)
	write(t, dir, "problem.xml", strings.Replace(string(xml), "</verifier>", `</verifier><interactor type = "%simple"><binary file = "Interact.jar"/></interactor>`, 1))
	write(t, dir, "Interact.java", "class Interact {}\n")
	_, err = Read(dir)
	require.ErrorContains(t, err, "interactor type %simple is not supported")

	// A Polygon export keeps its full descriptor beside the classic one.
	polygonDir := t.TempDir()
	require.NoError(t, os.CopyFS(polygonDir, os.DirFS("../testdata/polygon/a-plus-b")))
	require.NoError(t, os.Rename(filepath.Join(polygonDir, "problem.xml"), filepath.Join(polygonDir, "problem.xml.polygon")))
	write(t, polygonDir, "problem.xml", "<problem id=\"x\"><judging><script type=\"%icpc\"/></judging></problem>")
	p, err = Read(polygonDir)
	require.NoError(t, err)
	want, err := Read("../testdata/polygon/a-plus-b")
	require.NoError(t, err)
	require.Equal(t, want.Title, p.Title)
	require.Len(t, p.Solutions, len(want.Solutions))
}

// A contest imports each judged problem with what it inherits from its abstract problem; quizzes stay out.
func TestEjudgeContest(t *testing.T) {
	dir := filepath.Join("..", "testdata", "ejudge", "contest")
	problems, err := ReadAll(dir)
	require.NoError(t, err)
	require.Len(t, problems, 3)
	sum, maximum, half := problems[0], problems[1], problems[2]
	require.Equal(t, [4]any{"Sum", 2000, 128, "points"}, [4]any{sum.Title, sum.TimeLimitMs, sum.MemoryLimitMb, sum.Grading})
	require.Equal(t, [2]string{"", ""}, [2]string{sum.InputFile, sum.OutputFile})
	require.Equal(t, "problems/sum/check.cpp", sum.Checker.Path)
	require.Equal(t, "problems/sum/sum.cpp", sum.MainSolution)
	test := func(n int, worth points.Value) spec.Test {
		name := fmt.Sprintf("problems/sum/tests/%02d", n)
		return spec.Test{Input: name, Answer: name + ".a", Ordinal: n, Points: worth * points.Unit}
	}
	sample := test(1, 0)
	sample.Sample = true
	require.Equal(t, spec.Group{Groups: []spec.Group{
		{Name: "0", Aggregate: "sum", Tests: []spec.Test{sample}},
		{Name: "1", Aggregate: "min", StopOnFailure: true, Requires: []string{"0"}, Tests: []spec.Test{test(2, 40), test(3, 40)}},
		{Name: "2", Aggregate: "min", StopOnFailure: true, Requires: []string{"1"}, Feedback: "none", Tests: []spec.Test{test(4, 60)}},
	}}, sum.Testset)

	require.Equal(t, [3]any{"Maximum", 3000, "ncmp"}, [3]any{maximum.Title, maximum.TimeLimitMs, maximum.Checker.Standard})
	var worth []string
	for _, t := range maximum.Testset.Tests {
		worth = append(worth, t.Points.String())
	}
	require.Equal(t, []string{"0.00", "50.00", "50.00"}, worth)
	require.Contains(t, maximum.Statements[0].Fragments["legend"], "наибольшее")
	require.Equal(t, []spec.File{{Name: "max.png", Path: "statements/max.png"}}, maximum.Assets)

	require.Equal(t, [2]string{"Half", "cmp_double.cpp"}, [2]string{half.Title, half.Checker.Name})
	require.Contains(t, half.Checker.Text, "#define EJUDGE_EPS 1e-06\n")

	_, err = Read(dir)
	require.ErrorContains(t, err, "conf/serve.cfg describes 3 problems")
}

// A checker for a server with testlib.h installed compiles with Gate's.
func TestEjudgeCheckerWithoutTestlib(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "problem.cfg", "[problem]\nshort_name = \"A\"\nuse_stdin\nuse_stdout\nuse_corr\ntime_limit = 1\nmax_vm_size = 64M\ncheck_cmd = \"check\"\n")
	write(t, dir, "check.cpp", "#include \"testlib.h\"\n")
	write(t, dir, "tests/001.dat", "1\n")
	write(t, dir, "tests/001.ans", "1\n")
	p, err := Read(dir)
	require.NoError(t, err)
	require.Equal(t, map[string]string{"testlib.h": "testlib.h"}, p.Checker.Dependencies)
	require.Equal(t, []spec.File{{Name: "testlib.h", Path: "testlib.h", System: true}}, p.Library)
}

// use_stdin with input_file writes the file too, so solutions may read either.
func TestEjudgeStreamsOrFiles(t *testing.T) {
	for cfg, want := range map[string][3]any{
		"use_stdin\nuse_stdout\n":                             {"", "", false},
		"use_stdin\ninput_file = \"input.txt\"\nuse_stdout\n": {"input.txt", "", true},
		"output_file = \"out.txt\"\n":                         {"input", "out.txt", false},
	} {
		dir := t.TempDir()
		write(t, dir, "problem.cfg", "[problem]\nshort_name = \"A\"\nuse_corr\ntime_limit = 1\nmax_vm_size = 64M\nstandard_checker = \"cmp_file\"\n"+cfg)
		write(t, dir, "tests/001.dat", "1\n")
		write(t, dir, "tests/001.ans", "1\n")
		p, err := Read(dir)
		require.NoError(t, err)
		require.Equal(t, want, [3]any{p.InputFile, p.OutputFile, p.EitherStreams}, cfg)
	}
	// An interactive problem drops the file settings it inherits, as its solution talks over pipes.
	dir := t.TempDir()
	write(t, dir, "problem.cfg", "[problem]\nshort_name = \"A\"\nuse_corr\ntime_limit = 1\nmax_vm_size = 64M\nstandard_checker = \"cmp_file\"\nuse_stdin\ninput_file = \"input.txt\"\ninteractor_cmd = \"interactor\"\n")
	write(t, dir, "interactor.cpp", "#include \"testlib.h\"\n")
	write(t, dir, "tests/001.dat", "1\n")
	write(t, dir, "tests/001.ans", "1\n")
	p, err := Read(dir)
	require.NoError(t, err)
	require.Equal(t, [4]any{"interactive", "", "", false}, [4]any{p.Type, p.InputFile, p.OutputFile, p.EitherStreams})
}

// What ejudge does only through programs or settings Gate lacks fails the import, naming it.
func TestEjudgeRejectsWhatGateLacks(t *testing.T) {
	for want, files := range map[string]map[string]string{
		"valuer_cmd valuer scores by a program": {"problem.cfg": "valuer_cmd = \"valuer\"\n"},
		"pass_if_count has no Gate counterpart": {"problem.cfg": "valuer_cmd = \"../gvaluer\"\n", "valuer.cfg": "group 0 {\n tests 1;\n score 100;\n pass_if_count 1;\n}\n"},
		"checker.c does not use testlib":        {"problem.cfg": "check_cmd = \"checker\"\n", "checker.c": "#include \"checker.h\"\n"},
		"no memory limit":                       {"problem.cfg": "max_vm_size = \n"},
		"no answers: without use_corr":          {"problem.cfg": "use_corr = 0\n"},
		"cmp_double needs checker_env EPS":      {"problem.cfg": "standard_checker = \"cmp_double\"\n"},
		"ejudge awards full_score 100": {
			"conf/serve.cfg":           "score_system = kirov\nadvanced_layout\n[problem]\nshort_name = \"A\"\nuse_corr\ntime_limit = 1\nmax_vm_size = 64M\nstandard_checker = \"cmp_int\"\ntest_score = 10\n",
			"problems/A/tests/001.dat": "1\n", "problems/A/tests/001.ans": "1\n",
		},
		"answer tests/002.ans of test 2 is missing": {"tests/002.dat": "2\n"},
	} {
		t.Run(want, func(t *testing.T) {
			dir := t.TempDir()
			write(t, dir, "check.cpp", "#include \"testlib.h\"\n")
			write(t, dir, "tests/001.dat", "1\n")
			write(t, dir, "tests/001.ans", "1\n")
			for name, content := range files {
				if name == "problem.cfg" {
					content = "[problem]\nshort_name = \"A\"\nuse_stdin\nuse_stdout\nuse_corr\ntime_limit = 1\nmax_vm_size = 64M\ncheck_cmd = \"check\"\n" + content
				}
				write(t, dir, name, content)
			}
			if _, ok := files["problem.cfg"]; !ok && files["conf/serve.cfg"] == "" {
				write(t, dir, "problem.cfg", "[problem]\nshort_name = \"A\"\nuse_corr\ntime_limit = 1\nmax_vm_size = 64M\ncheck_cmd = \"check\"\n")
			}
			_, err := ReadAll(dir)
			require.ErrorContains(t, err, want)
		})
	}
}

func TestPCMS2ProgramHeaders(t *testing.T) {
	p, err := Read(unpack(t, "pcms2-program-headers"))
	require.NoError(t, err)
	require.Equal(t, map[string]string{"testlib.h": "testlib.h"}, p.Checker.Dependencies)
	require.Equal(t, [2]string{"", "output.txt"}, [2]string{p.InputFile, p.OutputFile})
}

// Package paths cannot escape os.Root through traversal or symlinks.
func TestReadersStayInsidePackage(t *testing.T) {
	parent := t.TempDir()
	write(t, parent, "01.a", "outside\n")
	dir := filepath.Join(parent, "package")
	write(t, dir, "tests/01", "1\n")
	require.NoError(t, os.Symlink(filepath.Join(parent, "01.a"), filepath.Join(dir, "tests", "01.a")))
	for _, pattern := range []string{"../%02d.a", "tests/%02d.a"} {
		write(t, dir, "problem.xml", `<problem short-name="escape"><judging><testset name="tests">
  <time-limit>1000</time-limit><memory-limit>268435456</memory-limit>
  <input-path-pattern>tests/%02d</input-path-pattern><answer-path-pattern>`+pattern+`</answer-path-pattern>
  <tests><test method="manual"/></tests></testset></judging></problem>`)
		p, err := Read(dir)
		require.NoError(t, err)
		require.Empty(t, tests(p)[0].Answer, pattern)
	}
}

// Readers parse metadata of bounded size only.
func TestReadersBoundMetadata(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "problem.xml", `<!DOCTYPE problem PUBLIC "-//PCMS2//DTD Problem Description 1.0//EN" "http://pcms2.ru/dtd/problem-0.2.dtd">
<problem id="big"><judging><testset name="tests"><time-limit>1000</time-limit><memory-limit>268435456</memory-limit>
  <input-path-pattern>tests/%02d</input-path-pattern><tests><test/></tests></testset></judging></problem>`)
	write(t, dir, "tests/01", "1\n")
	write(t, dir, "statements/english/problem.tex", "\\exmp{1}{1}"+strings.Repeat(" ", spec.MaxMetadataBytes))
	p, err := Read(dir)
	require.NoError(t, err)
	require.False(t, tests(p)[0].Sample, "an oversized statement is not inspected")
	write(t, dir, "problem.xml", "<problem>"+strings.Repeat(" ", spec.MaxMetadataBytes)+"</problem>")
	_, err = Read(dir)
	require.ErrorContains(t, err, "larger than")
}

func TestYAMLFormatsRejectNullAndNonMappingConfiguration(t *testing.T) {
	for _, content := range []string{"null\n", "", "[]\n", "subtasks: ["} {
		t.Run(content, func(t *testing.T) {
			dir := t.TempDir()
			write(t, dir, "problem.yaml", content)
			_, err := Read(dir)
			require.Error(t, err)
		})
	}
}

func TestParseCommand(t *testing.T) {
	steps, err := spec.ParseCommand(`gen "a b" c\ d 'e"f' > $`)
	require.NoError(t, err)
	require.Equal(t, [][]string{{"gen", "a b", "c d", `e"f`}}, steps)
	steps, err = spec.ParseCommand(`gen 1000 '|' | make_impossible "x|y"`)
	require.NoError(t, err)
	require.Equal(t, [][]string{{"gen", "1000", "|"}, {"make_impossible", "x|y"}}, steps)
	formatted, err := spec.ParseCommand(spec.FormatCommand(steps))
	require.NoError(t, err)
	require.Equal(t, steps, formatted)
	for _, bad := range []string{"", "gen |", "| gen", "gen || cat", "gen > out", "gen 'open", "gen; rm"} {
		_, err := spec.ParseCommand(bad)
		require.Error(t, err, bad)
	}
}

func unpack(t *testing.T, name string) string {
	t.Helper()
	archive, err := txtar.ParseFile(filepath.Join("testdata", name+".txtar"))
	require.NoError(t, err)
	fsys, err := txtar.FS(archive)
	require.NoError(t, err)
	dir := t.TempDir()
	require.NoError(t, os.CopyFS(dir, fsys))
	return dir
}

func write(t *testing.T, dir, rel, content string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}
