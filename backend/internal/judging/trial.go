package judging

import (
	"context"
	"fmt"
	"time"

	"github.com/brawler2011/gate/backend/pkg/points"
	"github.com/brawler2011/gate/backend/pkg/sandbox"
)

// Trial runs a solution on a test and judges it. In a multi-pass problem, a pass the jury accepts with nextpass.in goes on
// with that file as the input of both the solution and the jury.
type Trial struct {
	Sandbox   *sandbox.Sandbox
	Release   func(id string)
	Solution  sandbox.Executable
	Language  string
	Streams   sandbox.Streams
	Processes int
	// Passes is the most passes a multi-pass problem runs; 0 runs one and ignores nextpass.in.
	Passes int
	// Interactor and Checker carry the group's arguments; the checker judges what the interactor accepts.
	Interactor, Checker *sandbox.Jury
	Input, Answer       sandbox.File
	// AnswerFromOutput takes the answer from the first pass's output, the interactor's in an interactive problem.
	AnswerFromOutput bool
	Limits, Aux      sandbox.FileRunLimits
	Points           points.Value
	Grading          string
}

type TrialResult struct {
	TestResult
	// By is who gave a verdict other than OK: solution, interactor or checker.
	By         string
	ExitStatus int
	Stderr     []byte
	// Pass is the last pass run, counted from 1.
	Pass int
	// OutputID is what the last pass gave the checker; AnswerID is the answer AnswerFromOutput took.
	OutputID, AnswerID string
}

// Run leaves OutputID and AnswerID to the caller even when it fails.
func (t Trial) Run(ctx context.Context) (*TrialResult, error) {
	r := &TrialResult{}
	input, answer := t.Input, t.Answer
	var pass *sandbox.Pass
	if t.Passes > 0 {
		pass = &sandbox.Pass{}
	}
	var inputID, stateID string
	defer func() { t.Release(inputID); t.Release(stateID) }()
	var took, excess time.Duration
	for r.Pass = 1; ; r.Pass++ {
		next, err := t.pass(ctx, r, input, &answer, pass, &took, &excess)
		if err != nil {
			return r, err
		}
		if next == nil {
			break
		}
		if r.Pass == t.Passes {
			t.Release(next.InputID)
			t.Release(next.StateID)
			r.Verdict, r.Score, r.Points, r.Message, r.By = "FAIL", nil, 0, fmt.Sprintf("the jury asked for more than %d passes", t.Passes), t.jury()
			break
		}
		t.Release(inputID)
		t.Release(stateID)
		inputID, stateID = next.InputID, next.StateID
		input, pass.State = sandbox.FileID(inputID), sandbox.File{}
		if stateID != "" {
			pass.State = sandbox.FileID(stateID)
		}
		if r.OutputID != r.AnswerID {
			t.Release(r.OutputID)
		}
		r.OutputID = ""
	}
	r.Time, r.Excess = took.Nanoseconds(), excess.Nanoseconds()
	if r.Pass > 1 && r.Verdict != "OK" {
		r.Message = fmt.Sprintf("pass %d: %s", r.Pass, r.Message)
	}
	return r, nil
}

// slowest keeps the time of the slowest pass and what its correction took off.
func slowest(took, excess *time.Duration, t, e time.Duration) {
	if t >= *took {
		*took, *excess = t, e
	}
}

func (t Trial) jury() string {
	if t.Interactor != nil {
		return "interactor"
	}
	return "checker"
}

// pass returns what the jury left for the next pass, if it asked for one and the pass succeeded.
func (t Trial) pass(ctx context.Context, r *TrialResult, input sandbox.File, answer *sandbox.File, pass *sandbox.Pass, took, excess *time.Duration) (*sandbox.NextPass, error) {
	var next *sandbox.NextPass
	var checkerPass *sandbox.Pass
	r.Score, r.By = nil, ""
	if t.Interactor != nil {
		res, err := t.Sandbox.InteractFiles(ctx, t.Solution, t.Language, *t.Interactor, t.Processes, input, *answer, pass, t.Limits, t.Aux)
		if err != nil {
			return nil, err //nolint:wrapcheck // the sandbox names the step
		}
		r.OutputID, next = res.OutputID, res.Next
		r.Verdict, r.Score, r.Message = string(res.Status), res.Score, res.Message
		r.ExitStatus, r.Stderr = res.SolutionResult.ExitStatus, res.SolutionResult.Stderr
		slowest(took, excess, res.SolutionResult.Time, res.SolutionResult.Excess)
		r.Memory = max(r.Memory, res.SolutionResult.Memory)
		r.By = "interactor"
	} else {
		res, err := t.Sandbox.RunSolution(ctx, t.Solution, t.Language, input, t.Streams, t.Limits)
		if err != nil {
			return nil, err //nolint:wrapcheck // the sandbox names the step
		}
		r.OutputID = res.OutputID
		r.Verdict, r.Message, r.ExitStatus, r.Stderr = string(res.Status), string(res.Stderr), res.ExitStatus, res.Stderr
		slowest(took, excess, res.Time, res.Excess)
		r.Memory = max(r.Memory, res.Memory)
		r.By, checkerPass = "solution", pass
	}
	if t.AnswerFromOutput && r.Pass == 1 && r.OutputID != "" {
		r.AnswerID, *answer = r.OutputID, sandbox.FileID(r.OutputID)
	}
	r.Award(t.Points, t.Grading)
	if t.Checker != nil && r.Verdict == "OK" {
		res, err := t.Sandbox.CheckFiles(ctx, *t.Checker, input, sandbox.FileID(r.OutputID), *answer, checkerPass, t.Aux)
		if err != nil {
			t.release(next)
			return nil, err //nolint:wrapcheck // the sandbox names the step
		}
		if checkerPass != nil {
			next = res.Next
		}
		r.Verdict, r.Score, r.Message, r.CheckerOutput, r.By = string(res.Status), res.Score, res.Message, res.Message, "checker"
		r.Award(t.Points, t.Grading)
	}
	if r.Verdict != "OK" {
		t.release(next)
		return nil, nil
	}
	r.By = ""
	return next, nil
}

func (t Trial) release(next *sandbox.NextPass) {
	if next != nil {
		t.Release(next.InputID)
		t.Release(next.StateID)
	}
}
