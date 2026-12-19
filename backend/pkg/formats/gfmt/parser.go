package gfmt

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/brawler2011/gate/backend/pkg"
	"github.com/brawler2011/gate/backend/pkg/formats/spec"
	"gopkg.in/yaml.v3"
)

func Read(fsys fs.FS) (*spec.Problem, error) {
	data, err := spec.ReadFile(fsys, "problem.yaml")
	if err != nil {
		return nil, err
	}
	var manifest *Problem
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&manifest); err != nil && !errors.Is(err, io.EOF) {
		return nil, spec.Syntax("problem.yaml", err)
	}
	if manifest == nil {
		return nil, spec.Fail(pkg.ErrPackageSyntax, "problem.yaml", "", "problem.yaml must contain a mapping")
	}
	if manifest.FormatVersion != FormatVersion {
		return nil, spec.Fail(pkg.ErrUnsupported, "problem.yaml", manifest.FormatVersion, "unsupported gfmt format_version %q (expected %q)", manifest.FormatVersion, FormatVersion)
	}
	if err := manifest.Validate(); err != nil {
		return nil, spec.Syntax("problem.yaml", err)
	}
	p := &spec.Problem{Metadata: manifest.Metadata, Title: manifest.Title, Type: manifest.Type, Grading: manifest.Grading, TimeLimitMs: manifest.Limits.TimeMs, MemoryLimitMb: manifest.Limits.MemoryMb, TimeRule: manifest.Limits.TimeRule,
		InputFile: manifest.InputFile, OutputFile: manifest.OutputFile, EitherStreams: manifest.AllowStdio, Processes: manifest.Processes, Passes: manifest.Passes, SolutionName: manifest.SolutionName}
	programs := map[string][]spec.Program{}
	// owned holds files under a role folder's subfolders by the folder.
	owned := map[string][]spec.File{}
	statements := map[string]*spec.Statement{}
	files := map[string]bool{}
	err = fs.WalkDir(fsys, ".", func(rel string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		files[rel] = true
		folder, name, _ := strings.Cut(rel, "/")
		switch {
		// Imports take adapters from the system, as they do standard checkers.
		case rel == "problem.yaml" || folder == TestFolder || folder == AdapterFolder:
		case folderRole(folder) != "" && name != "" && !strings.Contains(name, "/"):
			source := manifest.Sources[rel]
			programs[folder] = append(programs[folder], spec.Program{File: spec.File{Name: name, Path: rel}, Language: source.Language, Adapter: source.Adapter, Args: source.Args, Groups: source.Groups})
		case folderRole(folder) != "" && strings.Count(name, "/") == 1:
			auto := manifest.Sources[rel].AutoUpdate
			owned[path.Dir(rel)] = append(owned[path.Dir(rel)], spec.File{Name: path.Base(rel), Path: rel, System: auto != nil && *auto, Pinned: auto != nil && !*auto, Kept: true})
		case folder == LibraryFolder && name != "" && !strings.Contains(name, "/"):
			auto := manifest.Sources[rel].AutoUpdate
			p.Library = append(p.Library, spec.File{Name: name, Path: rel, System: auto != nil && *auto, Pinned: auto != nil && !*auto})
		case folder == GraderFolder && name != "" && !strings.Contains(name, "/"):
			p.Graders = append(p.Graders, spec.File{Name: name, Path: rel})
		case folder == AttachmentFolder && name != "" && !strings.Contains(name, "/"):
			p.Attachments = append(p.Attachments, spec.File{Name: name, Path: rel})
		case folder == AssetFolder && name != "" && !strings.Contains(name, "/"):
			p.Assets = append(p.Assets, spec.File{Name: name, Path: rel})
		case folder == StatementFolder && strings.Count(name, "/") == 1 && path.Ext(name) == ".tex":
			language, file, _ := strings.Cut(name, "/")
			s := statements[language]
			if s == nil {
				s = &spec.Statement{Language: language, Sections: map[string]string{}}
				statements[language] = s
			}
			s.Sections[strings.TrimSuffix(file, ".tex")] = rel
		default:
			return spec.Fail(pkg.ErrPackageLayout, rel, "", "unexpected file %s", rel)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read package: %w", err)
	}
	for folder, list := range programs {
		for i := range list {
			dir := ProgramFiles(list[i].Path)
			if folder != RoleFolder("checker") || manifest.Checker == "" {
				list[i].Files = owned[dir]
			}
			delete(owned, dir)
		}
	}
	for _, folder := range slices.Sorted(maps.Keys(owned)) {
		return nil, spec.Fail(pkg.ErrPackageLayout, folder, "", "%s/ holds files of no program", folder)
	}
	for _, name := range manifest.SystemLibrary {
		rel := LibraryFolder + "/" + name
		if name == "" || strings.Contains(name, "/") || files[rel] {
			return nil, spec.Fail(pkg.ErrDuplicate, rel, name, "system library file %q is invalid or also in %s/", name, LibraryFolder)
		}
		p.Library = append(p.Library, spec.File{Name: name, Path: rel, System: true})
	}
	for language, meta := range manifest.Statements {
		if meta.PDF != "" {
			s := statements[language]
			if s == nil {
				s = &spec.Statement{Language: language}
				statements[language] = s
			}
			s.PDF = meta.PDF
		}
		if meta.Title != "" {
			if statements[language] == nil {
				return nil, spec.Fail(pkg.ErrUnknown, "problem.yaml", language, "title in %s has no statement", language)
			}
			statements[language].Title = meta.Title
		}
	}
	for _, language := range slices.Sorted(maps.Keys(statements)) {
		p.Statements = append(p.Statements, *statements[language])
	}
	singleton := func(folder, role string) (*spec.Program, error) {
		switch list := programs[folder]; len(list) {
		case 0:
			return nil, nil
		case 1:
			return &list[0], nil
		default:
			return nil, spec.Fail(pkg.ErrPackageLayout, folder, "", "more than one %s in %s/", role, folder)
		}
	}
	if p.Checker, err = singleton(RoleFolder("checker"), "checker"); err != nil {
		return nil, err
	}
	if manifest.Checker != "" {
		if p.Checker == nil {
			rel := RoleFolder("checker") + "/" + manifest.Checker + ".cpp"
			source := manifest.Sources[rel]
			p.Checker = &spec.Program{
				File:     spec.File{Name: manifest.Checker + ".cpp", Path: rel},
				Language: source.Language,
				Standard: manifest.Checker,
				Args:     source.Args,
			}
			if err := programTests(p.Checker, RoleFolder("checker"), source.Tests); err != nil {
				return nil, err
			}
		} else {
			p.Checker.Standard = manifest.Checker
		}
	}
	if p.Interactor, err = singleton(RoleFolder("interactor"), "interactor"); err != nil {
		return nil, err
	}
	p.Validators, p.Generators, p.Solutions = programs[RoleFolder("validator")], programs[RoleFolder("generator")], programs[RoleFolder("solution")]
	for folder, list := range programs {
		for i := range list {
			if err := programTests(&list[i], folder, manifest.Sources[list[i].Path].Tests); err != nil {
				return nil, err
			}
		}
	}
	for i := range p.Solutions {
		expected := manifest.Solutions[p.Solutions[i].Name]
		p.Solutions[i].Verdicts, p.Solutions[i].Points = expected.Verdicts, expected.Points
	}
	p.MainSolution = mainSolution(manifest.MainSolution, p.Solutions)
	// Generator stems must be unique because tests refer to them without extensions.
	generators := map[string]string{}
	for _, g := range p.Generators {
		stem := spec.Stem(g.Name)
		if _, ok := generators[stem]; ok {
			return nil, spec.Fail(pkg.ErrDuplicate, g.Path, stem, "several generators named %s", stem)
		}
		generators[stem] = g.Path
	}
	if p.Testset, err = convertGroup(manifest.Testset, generators, files); err != nil {
		return nil, err
	}
	return p, nil
}

func programTests(program *spec.Program, folder string, tests []ProgramTest) error {
	for i, t := range tests {
		input := TestFolder + "/" + t.Input
		switch {
		case t.Input == "":
			return spec.Fail(pkg.ErrRequired, program.Path, "", "%s: test %d has no input", program.Path, i+1)
		case folder == RoleFolder("checker") && t.Output != "" && t.Answer != "" && t.Group == "":
			program.CheckerTests = append(program.CheckerTests, spec.CheckerTest{Input: input, Output: TestFolder + "/" + t.Output, Answer: TestFolder + "/" + t.Answer, Verdict: t.Verdict, Points: t.Points})
		case folder == RoleFolder("validator") && (t.Verdict == "valid" || t.Verdict == "invalid") && t.Output == "" && t.Answer == "" && t.Points == nil:
			program.ValidatorTests = append(program.ValidatorTests, spec.ValidatorTest{Input: input, Valid: t.Verdict == "valid", Group: t.Group})
		default:
			return spec.Fail(pkg.ErrPackageSyntax, program.Path, "", "%s: test %d is no checker test with output and answer or validator test with a valid or invalid verdict", program.Path, i+1)
		}
	}
	return nil
}

// Use main_solution, falling back to the first solution expected to pass.
func mainSolution(main string, solutions []spec.Program) string {
	if main != "" {
		return RoleFolder("solution") + "/" + main
	}
	for _, s := range solutions {
		if slices.Equal(s.Verdicts, []string{"OK"}) {
			return s.Path
		}
	}
	return ""
}

func convertGroup(g Group, generators map[string]string, files map[string]bool) (spec.Group, error) {
	group := spec.Group{Name: g.Name, Aggregate: g.Aggregate, StopOnFailure: g.StopOnFailure, Requires: g.Requires, Feedback: g.Feedback,
		CheckerArgs: g.CheckerArgs, ValidatorArgs: g.ValidatorArgs}
	for _, t := range g.Tests {
		test, err := convertTest(t, generators, files)
		if err != nil {
			return group, err
		}
		test.Sample, test.Pretest = t.Sample, t.Pretest
		group.Tests = append(group.Tests, test)
	}
	for _, child := range g.Groups {
		converted, err := convertGroup(child, generators, files)
		if err != nil {
			return group, err
		}
		group.Groups = append(group.Groups, converted)
	}
	return group, nil
}

func convertTest(t Test, generators map[string]string, files map[string]bool) (spec.Test, error) {
	test := spec.Test{Points: t.Points, Ordinal: t.Ordinal}
	if t.Input != "" {
		test.Input = TestFolder + "/" + t.Input
	}
	if t.Generate != "" {
		steps, err := spec.Steps(t.Generate, generators)
		if err != nil {
			return test, err
		}
		test.Steps, test.File = steps, t.GenerateFile
	}
	if t.StatementInput != "" {
		test.StatementInput = TestFolder + "/" + t.StatementInput
	}
	if t.StatementOutput != "" {
		test.StatementOutput = TestFolder + "/" + t.StatementOutput
	}
	switch {
	case t.AnswerSolution != "":
		test.AnswerSolution = RoleFolder("solution") + "/" + t.AnswerSolution
	case t.Answer != "":
		test.Answer = TestFolder + "/" + t.Answer
	case t.Generate == "":
		for _, candidate := range TestOutputNames(t.Input) {
			if files[TestFolder+"/"+candidate] {
				test.Answer = TestFolder + "/" + candidate
				break
			}
		}
	}
	return test, nil
}
