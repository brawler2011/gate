package sandbox

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/brawler2011/gate/backend/pkg/bytesize"
)

// wrappedDir holds the program a jury program wraps, with its command line in wrappedDir/cmd.
const wrappedDir = "wrapped"

// Jury is a compiled testlib checker, interactor or validator; Args follow testlib's own arguments.
type Jury struct {
	Executable Executable
	Language   string
	Args       []string
	// Wraps is a program the jury program runs, such as a program of another format behind a system adapter.
	Wraps *Wrapped
}

type Wrapped struct {
	Executable Executable
	Language   string
}

// With appends arguments, such as those of a test group, after the jury's own.
func (j Jury) With(args []string) Jury {
	j.Args = append(slices.Clone(j.Args), args...)
	return j
}

// juryCommand runs j with testlib's arguments, then its own.
func (s *Sandbox) juryCommand(j Jury, input File, args []string, extras []File, limits FileRunLimits) (*cmd, error) {
	c, err := s.fileCommand(j.Executable, j.Language, input, append(args, j.Args...), extras, limits)
	if err != nil || j.Wraps == nil {
		return c, err
	}
	argv, files, err := s.program(j.Wraps.Executable, j.Wraps.Language, wrappedDir, limits.Memory)
	if err != nil {
		return nil, err
	}
	cmdFile := path.Join(wrappedDir, "cmd")
	for name, f := range files {
		if _, taken := c.CopyIn[name]; taken || name == cmdFile {
			return nil, fmt.Errorf("wrapped file %q clashes with the jury program", name)
		}
		c.CopyIn[name] = f
	}
	c.CopyIn[cmdFile] = *memoryFile(strings.Join(argv, "\x00") + "\x00")
	return c, nil
}

// verdict reads a testlib checker or interactor result; a program that did not exit on its own failed.
func (j Jury) verdict(r result, stdout string) (Status, *float64, string) {
	message := r.Files["stderr"]
	if r.Status != resultAccepted && r.Status != resultNonzeroExit {
		return StatusFail, nil, strings.TrimSpace(fmt.Sprintf("%s: %s", r.Status, message))
	}
	status, score := parseTestlibVerdict(r.ExitStatus, stdout, message)
	return status, score, message
}

// Pass carries a multi-pass test from one run of its jury program to the next; nil runs a single pass.
type Pass struct {
	// State is the file the jury left on the pass before; zero on the first pass.
	State File
}

// NextPass is what a jury that accepted a pass left for another: the solution's next input and the jury's state. The caller
// owns both IDs.
type NextPass struct{ InputID, StateID string }

const (
	nextPassFile = "nextpass.in"
	stateFile    = "state"
)

// passFiles gives c the state of the pass before and keeps the files it writes to ask for another pass, each up to size.
func (p *Pass) files(c *cmd, size bytesize.Size) error {
	if p == nil {
		return nil
	}
	for _, name := range []string{nextPassFile, stateFile} {
		if _, taken := c.CopyIn[name]; taken {
			return fmt.Errorf("jury file %q clashes with a pass file", name)
		}
	}
	if p.State != (File{}) {
		r, err := p.State.request()
		if err != nil {
			return err
		}
		c.CopyIn[stateFile] = *r
	}
	c.CopyOutCached = append(c.CopyOutCached, nextPassFile+"?", stateFile+"?")
	c.CopyOutMax = max(c.CopyOutMax, size.Uint64())
	return nil
}

// next takes the files r left for another pass; only an accepting jury may ask for one.
func (s *Sandbox) next(p *Pass, r result, status *Status, message *string) *NextPass {
	if p == nil {
		return nil
	}
	n := &NextPass{InputID: r.FileIDs[nextPassFile], StateID: r.FileIDs[stateFile]}
	switch {
	case slices.ContainsFunc(r.FileError, func(e fileError) bool { return e.Name == nextPassFile || e.Name == stateFile }):
		*status, *message = StatusFail, "the jury's nextpass.in or state is unreadable or too large"
	case n.InputID == "":
	case *status != StatusOK:
		*status, *message = StatusFail, "the jury asked for another pass without accepting this one"
	default:
		return n
	}
	s.client.release(n.InputID, n.StateID)
	return nil
}

type ValidatorResult struct {
	// OK accepts and WA rejects the input; other statuses mean the validator gave no answer.
	Status  Status
	Message string
}

// ValidateFiles passes a validator --group when group is set.
func (s *Sandbox) ValidateFiles(ctx context.Context, v Jury, input File, group string, limits FileRunLimits) (*ValidatorResult, error) {
	limits.Output = limits.Diagnostic
	var args []string
	if group != "" {
		args = []string{"--group", group}
	}
	c, err := s.juryCommand(v, input, args, nil, limits)
	if err != nil {
		return nil, err
	}
	c.CopyOutCached = nil
	results, err := s.client.run(ctx, request{Cmd: []cmd{*c}})
	if err != nil {
		return nil, fmt.Errorf("validator file execution: %w", err)
	}
	r := results[0]
	result := &ValidatorResult{Status: statusToString(r.Status), Message: r.Files["stderr"]}
	switch {
	case r.Status != resultAccepted && r.Status != resultNonzeroExit && r.Status != resultSignalled:
	case r.ExitStatus == 0 && r.Status == resultAccepted:
		result.Status = StatusOK
	default:
		result.Status = StatusWA
	}
	return result, nil
}
