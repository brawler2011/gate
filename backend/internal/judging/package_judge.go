package judging

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"time"

	eventdata "github.com/brawler2011/gate/backend/internal/events"

	model "github.com/brawler2011/gate/backend/internal/problems/model"
	submissionsmodel "github.com/brawler2011/gate/backend/internal/submissions/model"
	"github.com/brawler2011/gate/backend/pkg/bytesize"
	"github.com/brawler2011/gate/backend/pkg/formats/gfmt"
	"github.com/brawler2011/gate/backend/pkg/formats/spec"
	"github.com/brawler2011/gate/backend/pkg/sandbox"
	"github.com/google/uuid"
)

type PackageJudge struct {
	Client    *sandbox.Client
	Files     *sandbox.FileTransport
	Languages *sandbox.Config
	Programs  *sandbox.ProgramCache
	// System limits apply to every package, whenever it was built.
	Limits model.BuildLimits
	// Packages are read by go-judge from the worker's disk cache.
	WorkDir sandbox.SharedDir
	// Verify is set in strict mode once calibration has run.
	Verify func() *sandbox.Verify
	Logger *slog.Logger
}

func (j *PackageJudge) release(id string) {
	if id == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := j.Files.Delete(ctx, id); err != nil {
		j.Logger.WarnContext(ctx, "release judge sandbox file", "error", err)
	}
}

func (j *PackageJudge) program(ctx context.Context, pkg *LoadedPackage, path, language string) (sandbox.Executable, error) {
	read := func(path string) ([]byte, error) {
		data, err := os.ReadFile(filepath.Join(pkg.Format.Path, path))
		if err != nil {
			return nil, fmt.Errorf("read: %w", err)
		}
		return data, nil
	}
	text, err := read(path)
	if err != nil {
		return sandbox.Executable{}, err
	}
	deps := map[string][]byte{}
	library, err := os.ReadDir(filepath.Join(pkg.Format.Path, gfmt.LibraryFolder))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return sandbox.Executable{}, fmt.Errorf("readdir: %w", err)
	}
	for _, f := range library {
		if deps[f.Name()], err = read(gfmt.LibraryFolder + "/" + f.Name()); err != nil {
			return sandbox.Executable{}, err
		}
	}
	own, err := os.ReadDir(filepath.Join(pkg.Format.Path, gfmt.ProgramFiles(path)))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return sandbox.Executable{}, fmt.Errorf("readdir: %w", err)
	}
	for _, f := range own {
		if deps[f.Name()], err = read(gfmt.ProgramFiles(path) + "/" + f.Name()); err != nil {
			return sandbox.Executable{}, err
		}
	}
	limits := j.Limits.Compile
	compiled, err := j.Programs.Get(ctx, sandbox.Program{Source: text, Language: language, Deps: deps}, limits)
	if err != nil {
		return sandbox.Executable{}, fmt.Errorf("compile %s: %w", path, err)
	}
	defer compiled.Release()
	return j.Files.UploadCompiled(ctx, compiled.Dir(), int64(limits.Output)) //nolint:wrapcheck // already describes the upload
}

func (j *PackageJudge) roleProgram(ctx context.Context, pkg *LoadedPackage, role string) (*sandbox.Jury, error) {
	path, source, ok := pkg.Format.Problem.Program(role)
	if !ok {
		return nil, nil
	}
	executable, err := j.program(ctx, pkg, path, source.Language)
	if err != nil {
		return nil, err
	}
	if source.Adapter == "" {
		return &sandbox.Jury{Executable: executable, Language: source.Language, Args: source.Args}, nil
	}
	adapterPath := gfmt.AdapterPath(source.Adapter)
	language := pkg.Format.Problem.Sources[adapterPath].Language
	adapter, err := j.program(ctx, pkg, adapterPath, language)
	if err != nil {
		j.releaseExecutable(executable)
		return nil, err
	}
	return &sandbox.Jury{Executable: adapter, Language: language, Args: source.Args, Wraps: &sandbox.Wrapped{Executable: executable, Language: source.Language}}, nil
}
func (j *PackageJudge) releaseRoleProgram(p *sandbox.Jury) {
	if p != nil {
		j.releaseExecutable(p.Executable)
		if p.Wraps != nil {
			j.releaseExecutable(p.Wraps.Executable)
		}
	}
}

func (j *PackageJudge) releaseExecutable(executable sandbox.Executable) {
	j.release(executable.PrimaryFileID)
	for _, id := range executable.Dependencies {
		j.release(id)
	}
}

// Judge runs only pretests when asked and the package has a proper subset of them.
func (j *PackageJudge) Judge(ctx context.Context, pkg *LoadedPackage, submissionID uuid.UUID, source string, lang string, pretests bool, progress Progress) (*FinalVerdict, error) {
	p := pkg.Format.Problem
	if pretests {
		p, pretests = p.Pretests()
	}
	sb := sandbox.NewSandbox(j.Client, j.Languages)
	if j.Verify != nil {
		sb = sb.WithVerify(j.Verify())
	}
	graders, err := pkg.Graders()
	if err != nil {
		return nil, err
	}
	var sol sandbox.Executable
	if graders != nil {
		sol, err = sb.CompileWithGraders(ctx, []byte(source), lang, *graders, j.Limits.Compile)
	} else {
		sol, err = sb.CompileWithLimits(ctx, []byte(source), lang, nil, j.Limits.Compile)
	}
	if err != nil {
		// A missing worker language is a system configuration error, not a contestant compilation error.
		if IsTemporary(err) || errors.Is(err, sandbox.ErrUnknownLanguage) {
			return nil, err
		}
		output := err.Error()
		if len(output) > maxTestDetailSize {
			output = output[:maxTestDetailSize]
		}
		return &FinalVerdict{State: submissionsmodel.GotCE, Message: output, TestDetails: &submissionsmodel.SubmissionTestDetails{CompilerOutput: &output}}, nil
	}
	defer j.releaseExecutable(sol)
	// An optional checker decides the verdict after the interactor accepts.
	checker, err := j.roleProgram(ctx, pkg, "checker")
	defer j.releaseRoleProgram(checker)
	if err != nil {
		return nil, err
	}
	var interactor *sandbox.Jury
	if spec.Interactive(p.Type) {
		interactor, err = j.roleProgram(ctx, pkg, "interactor")
		defer j.releaseRoleProgram(interactor)
		if err != nil {
			return nil, err
		}
		if interactor == nil {
			return nil, errors.New("package has no interactor")
		}
	} else if checker == nil {
		return nil, errors.New("package has no checker")
	}
	if err := progress.Notify(ctx, eventdata.Notice{Type: submissionsmodel.SubmissionEventTestingStarted, ID: submissionID}); err != nil {
		return nil, err
	}
	tests := p.Tests()
	results := make([]TestResult, 0, len(tests))
	hasFailureDetails := false
	var subtasks *subtaskTracker
	if p.Grading == spec.GradingPoints {
		subtasks = newSubtaskTracker(p)
	}
	for _, test := range tests {
		if subtasks != nil && subtasks.Skip(test.Group, test.Test.Ordinal) {
			continue
		}
		if err := progress.Notify(ctx, eventdata.Notice{Type: submissionsmodel.SubmissionEventTestStarted, ID: submissionID, Number: safeInt32(test.Test.Ordinal)}); err != nil {
			return nil, err
		}
		result, err := j.test(ctx, sb, pkg, sol, lang, checker, interactor, test, !hasFailureDetails)
		if err != nil {
			return nil, err
		}
		if result.Verdict != "OK" && !hasFailureDetails {
			hasFailureDetails = true
		}
		results = append(results, result)
		if subtasks != nil {
			subtasks.Record(test.Group, result)
		} else if result.Verdict != "OK" {
			break
		}
	}
	verdict := NewVerdictCalculator(p).Calculate(results)
	verdict.Pretests = pretests
	return verdict, nil
}
func (j *PackageJudge) test(ctx context.Context, sb *sandbox.Sandbox, pkg *LoadedPackage, sol sandbox.Executable, lang string, checker, interactor *sandbox.Jury, test gfmt.GroupTest, details bool) (TestResult, error) {
	p := pkg.Format.Problem
	limits := j.Limits.Solution(time.Duration(p.Limits.TimeMs)*time.Millisecond, bytesize.Size(p.Limits.MemoryMb)*bytesize.MiB)
	inputPath, answerPath := gfmt.TestFolder+"/"+test.Test.Input, gfmt.TestFolder+"/"+test.Test.Answer
	input, err := j.WorkDir.File(filepath.Join(pkg.Format.Path, inputPath))
	if err != nil {
		return TestResult{}, err //nolint:wrapcheck // names the path
	}
	answer, err := j.WorkDir.File(filepath.Join(pkg.Format.Path, answerPath))
	if err != nil {
		return TestResult{}, err //nolint:wrapcheck // names the path
	}
	trial := Trial{
		Sandbox: sb, Release: j.release, Solution: sol, Language: lang, Streams: sandbox.Streams{Input: p.InputFile, Output: p.OutputFile, Either: p.EitherStreams},
		Processes: p.Processes, Passes: p.Passes, Interactor: with(interactor, test.Group.CheckerArgs), Checker: with(checker, test.Group.CheckerArgs),
		Input: input, Answer: answer, Limits: limits, Aux: j.Limits.Auxiliary, Points: test.Test.Points, Grading: p.Grading,
	}
	r, err := trial.Run(ctx)
	defer j.release(r.OutputID)
	if err != nil {
		return TestResult{}, err
	}
	result := r.TestResult
	result.TestNumber, result.Sample, result.Public, result.Group = test.Test.Ordinal, test.Test.Sample, p.ShowsInput(test.Test), test.Group.Name
	output := r.OutputID
	if details && result.Verdict != "OK" {
		if interactor == nil {
			preview, truncated, err := j.Files.Preview(ctx, output, maxTestDetailSize)
			if err != nil && output != "" {
				return result, err
			}
			result.Output = string(preview)
			result.IsTruncated = truncated
			result.Answer, err = packagePreview(pkg.Format.Path, answerPath)
			if err != nil {
				return result, err
			}
		}
		result.Input, err = packagePreview(pkg.Format.Path, inputPath)
		if err != nil {
			return result, err
		}
	}
	return result, nil
}

// with is nil for a missing jury program.
func with(j *sandbox.Jury, args []string) *sandbox.Jury {
	if j == nil {
		return nil
	}
	w := j.With(args)
	return &w
}

// JudgeOutputs checks the outputs an output-only submission gave, files named by test ordinal in dir; a missing one is WA.
func (j *PackageJudge) JudgeOutputs(ctx context.Context, pkg *LoadedPackage, submissionID uuid.UUID, dir string, pretests bool, progress Progress) (*FinalVerdict, error) {
	p := pkg.Format.Problem
	if pretests {
		p, pretests = p.Pretests()
	}
	checker, err := j.roleProgram(ctx, pkg, "checker")
	defer j.releaseRoleProgram(checker)
	if err != nil {
		return nil, err
	}
	if checker == nil {
		return nil, errors.New("package has no checker")
	}
	if err := progress.Notify(ctx, eventdata.Notice{Type: submissionsmodel.SubmissionEventTestingStarted, ID: submissionID}); err != nil {
		return nil, err
	}
	sb := sandbox.NewSandbox(j.Client, j.Languages)
	tests := p.Tests()
	results := make([]TestResult, 0, len(tests))
	details := true
	var subtasks *subtaskTracker
	if p.Grading == spec.GradingPoints {
		subtasks = newSubtaskTracker(p)
	}
	for _, test := range tests {
		if subtasks != nil && subtasks.Skip(test.Group, test.Test.Ordinal) {
			continue
		}
		if err := progress.Notify(ctx, eventdata.Notice{Type: submissionsmodel.SubmissionEventTestStarted, ID: submissionID, Number: safeInt32(test.Test.Ordinal)}); err != nil {
			return nil, err
		}
		result, err := j.checkOutput(ctx, sb, pkg, checker, test, dir, details)
		if err != nil {
			return nil, err
		}
		details = details && result.Verdict == "OK"
		results = append(results, result)
		if subtasks != nil {
			subtasks.Record(test.Group, result)
		} else if result.Verdict != "OK" {
			break
		}
	}
	verdict := NewVerdictCalculator(p).Calculate(results)
	verdict.Pretests = pretests
	return verdict, nil
}

func (j *PackageJudge) checkOutput(ctx context.Context, sb *sandbox.Sandbox, pkg *LoadedPackage, checker *sandbox.Jury, test gfmt.GroupTest, dir string, details bool) (TestResult, error) {
	p := pkg.Format.Problem
	result := TestResult{TestNumber: test.Test.Ordinal, Sample: test.Test.Sample, Public: p.ShowsInput(test.Test), Group: test.Group.Name}
	inputPath, answerPath := gfmt.TestFolder+"/"+test.Test.Input, gfmt.TestFolder+"/"+test.Test.Answer
	name := strconv.Itoa(test.Test.Ordinal)
	if _, err := os.Stat(filepath.Join(dir, name)); errors.Is(err, fs.ErrNotExist) {
		result.Verdict, result.Message = string(sandbox.StatusWA), "no output submitted for this test"
	} else {
		files := make([]sandbox.File, 3)
		for i, path := range []string{filepath.Join(pkg.Format.Path, inputPath), filepath.Join(dir, name), filepath.Join(pkg.Format.Path, answerPath)} {
			if files[i], err = j.WorkDir.File(path); err != nil {
				return result, err //nolint:wrapcheck // names the path
			}
		}
		check, err := sb.CheckFiles(ctx, checker.With(test.Group.CheckerArgs), files[0], files[1], files[2], nil, j.Limits.Auxiliary)
		if err != nil {
			return result, err
		}
		result.Verdict, result.Message, result.CheckerOutput, result.Score = string(check.Status), check.Message, check.Message, check.Score
		result.Award(test.Test.Points, p.Grading)
	}
	if !details || result.Verdict == "OK" {
		return result, nil
	}
	var err error
	if result.Output, err = packagePreview(dir, name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return result, err
	}
	if result.Input, err = packagePreview(pkg.Format.Path, inputPath); err != nil {
		return result, err
	}
	result.Answer, err = packagePreview(pkg.Format.Path, answerPath)
	return result, err
}

func packagePreview(root, path string) (string, error) {
	if path == "" {
		return "", nil
	}
	f, err := os.Open(filepath.Join(root, path))
	if err != nil {
		return "", fmt.Errorf("open: %w", err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxTestDetailSize+1))
	return string(data), err
}
