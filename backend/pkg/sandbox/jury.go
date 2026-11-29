package sandbox

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"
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
	argv, files, err := s.program(j.Wraps.Executable, j.Wraps.Language, wrappedDir)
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
	c.CopyIn[cmdFile] = *memoryFile(strings.Join(argv, "\n") + "\n")
	return c, nil
}

// verdict reads a testlib checker or interactor result; a program that did not exit on its own failed.
func (j Jury) verdict(r result, stdout string) (Status, *float64, string) {
	message := r.Files["stderr"]
	if r.Status != resultAccepted && r.Status != resultNonzeroExit {
		return StatusFail, nil, message
	}
	status, score := parseTestlibVerdict(r.ExitStatus, stdout, message)
	return status, score, message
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
