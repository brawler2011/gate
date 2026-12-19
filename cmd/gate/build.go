package main

import (
	"encoding/json"
	"fmt"
	"time"

	api "github.com/brawler2011/gate/backend/contracts/core/v1"
	"github.com/spf13/cobra"
)

func (o *options) build(cmd *cobra.Command, args []string) error {
	r, err := o.connect(directory(args))
	if err != nil {
		return err
	}
	ctx := cmd.Context()
	if r.Revision == 0 {
		r.Revision, err = r.revision(ctx)
		if err != nil {
			return err
		}
	}
	accepted, err := r.BuildProblemPackage(ctx, &api.BuildProblemPackageReq{ExpectedRevision: r.Revision}, api.BuildProblemPackageParams{ID: r.ID})
	if err != nil {
		return fmt.Errorf("queue build: %w", err)
	}
	fmt.Fprintln(cmd.OutOrStdout(), accepted.BuildID)
	if !o.watch {
		return nil
	}
	params := api.GetProblemBuildParams{ID: r.ID, BuildId: accepted.BuildID}
	var previous api.ProblemBuildState
	var programs, solutions int
	delay := 250 * time.Millisecond
	for {
		b, err := r.GetProblemBuild(ctx, params)
		if err != nil {
			return fmt.Errorf("watch build: %w", err)
		}
		if b.State != previous {
			fmt.Fprintln(cmd.ErrOrStderr(), b.State)
			previous = b.State
		}
		if n := len(b.ProgramTests); n > programs {
			fmt.Fprintf(cmd.ErrOrStderr(), "Program tests completed: %d\n", n)
			programs = n
		}
		if n := len(b.Solutions); n > solutions {
			fmt.Fprintf(cmd.ErrOrStderr(), "Solutions checked: %d\n", n)
			solutions = n
		}
		switch b.State {
		case api.ProblemBuildStateQueued, api.ProblemBuildStateRunning:
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(delay):
			}
			delay = min(2*delay, 2*time.Second)
		default:
			for _, w := range b.Warnings {
				fmt.Fprintln(cmd.ErrOrStderr(), "warning:", w)
			}
			if b.State == api.ProblemBuildStateSucceeded {
				return nil
			}
			return buildError(b)
		}
	}
}

func buildError(b *api.ProblemBuild) error {
	diag := b.Diagnostic.Value
	if len(diag) == 0 {
		return fmt.Errorf("build %s", b.State)
	}
	data, err := diag.MarshalJSON()
	if err != nil {
		return fmt.Errorf("build %s: read diagnostic: %w", b.State, err)
	}
	var failure struct {
		Stage, Kind, Message string
		Test                 int
		Truncated            bool
	}
	if json.Unmarshal(data, &failure) != nil || failure.Message == "" {
		return fmt.Errorf("build %s: %s", b.State, data)
	}
	at := failure.Stage
	if failure.Test > 0 {
		at += fmt.Sprintf(" test %d", failure.Test)
	}
	if failure.Kind != "" {
		at += " (" + failure.Kind + ")"
	}
	if failure.Truncated {
		failure.Message += " [truncated]"
	}
	return fmt.Errorf("build %s at %s: %s", b.State, at, failure.Message)
}
