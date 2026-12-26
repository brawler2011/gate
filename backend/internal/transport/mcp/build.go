package mcp

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"time"
	"uuid"

	model "github.com/brawler2011/gate/backend/internal/problems/model"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type progressKey struct{}
type buildID struct {
	Problem uuid.UUID `json:"problem_id"`
	Build   uuid.UUID `json:"build_id"`
}

func (s Services) builds(server *sdk.Server) {
	tool(server, problemsWrite, "build_problem", "Build a revision and wait by default. A wait timeout leaves the build running.", s.build)
	tool(server, problemsWrite, "get_build_status", "Read the current state and result counts.", func(ctx context.Context, in buildID) (result, error) {
		b, err := s.Drafts.GetBuild(ctx, in.Problem, in.Build)
		return status(b), err
	})
	tool(server, problemsWrite, "get_build_diagnostics", "Get bounded failure details and expectation mismatches.", func(ctx context.Context, in buildID) (result, error) {
		b, err := s.Drafts.GetBuild(ctx, in.Problem, in.Build)
		if err != nil {
			return nil, err
		}
		return diagnostics(b), nil
	})
	tool(server, problemsWrite, "cancel_build", "Cancel an active build.", func(ctx context.Context, in buildID) (result, error) {
		err := s.Drafts.CancelBuild(ctx, in.Problem, in.Build)
		return result{"build_id": in.Build, "cancel_requested": true}, err
	})
}

func (s Services) build(ctx context.Context, in struct {
	target
	Wait    *bool `json:"wait,omitempty"`
	Timeout int   `json:"timeout_seconds,omitempty" jsonschema:"Default 300 seconds, capped at 600"`
}) (result, error) {
	if in.Timeout < 0 {
		return nil, invalid("timeout_seconds must be positive")
	}
	d, err := in.load(ctx, s)
	if err != nil {
		return nil, err
	}
	id, err := s.Drafts.RequestBuild(ctx, d.ProblemID, d.Revision)
	if err != nil {
		return nil, err
	}
	out := result{"build_id": id, "revision": d.Revision, "status": "queued"}
	if in.Wait != nil && !*in.Wait {
		return out, nil
	}
	wait, cancel := context.WithTimeout(ctx, time.Duration(min(cmp.Or(in.Timeout, 300), 600))*time.Second)
	defer cancel()
	req, _ := ctx.Value(progressKey{}).(*sdk.CallToolRequest)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	start := time.Now()
	deadline, _ := wait.Deadline()
	var lastState string
	var lastAttempt int
	var lastNotify time.Time
	notifyCount := 0
	for time.Now().Before(deadline) {
		b, err := s.Drafts.GetBuild(wait, d.ProblemID, id)
		if wait.Err() != nil {
			break
		}
		if err != nil {
			return nil, err
		}
		done := b.State != "queued" && b.State != "running"
		now := time.Now()
		if req != nil && (done || b.State != lastState || b.Attempt != lastAttempt || now.Sub(lastNotify) >= 5*time.Second) {
			notifyCount++
			elapsed := int(now.Sub(start).Seconds())
			_ = req.Session.NotifyProgress(wait, &sdk.ProgressNotificationParams{
				ProgressToken: req.Params.GetProgressToken(),
				Progress:      float64(notifyCount),
				Message:       fmt.Sprintf("Build %s: %s (attempt %d, %ds elapsed)", id, b.State, b.Attempt, elapsed),
			})
			lastState, lastAttempt, lastNotify = b.State, b.Attempt, now
		}
		if done {
			return diagnostics(b), nil
		}
		select {
		case <-wait.Done():
		case <-ticker.C:
			continue
		}
		break
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	out["status"] = "running"
	out["timed_out"] = true
	return out, nil
}

func status(b model.ProblemBuildReport) result {
	tests := 0
	for _, sol := range b.Solutions {
		tests = max(tests, len(sol.Tests))
	}
	return result{"build_id": b.ID, "status": b.State, "revision": b.Revision, "attempt": b.Attempt, "finished_at": b.FinishedAt,
		"tests": tests, "solutions": len(b.Solutions), "program_tests": len(b.ProgramTests), "warnings": len(b.Warnings)}
}

func diagnostics(b model.ProblemBuildReport) result {
	out := status(b)
	var raw result
	if len(b.Diagnostic) > 0 && json.Unmarshal(b.Diagnostic, &raw) == nil && raw != nil {
		truncated, _ := raw["truncated"].(bool)
		failure := result{}
		for _, key := range []string{"stage", "kind", "test", "solution", "validator", "generator", "message", "stdout", "stderr"} {
			switch v := raw[key].(type) {
			case string:
				truncated = truncated || len(v) > 3072
				failure[key] = clip(v, 3072)
			case float64, bool:
				failure[key] = v
			}
		}
		failure["truncated"] = truncated
		out["diagnostic"] = failure
	}
	failures := []result{}
	for _, sol := range b.Solutions {
		if sol.Mismatch == "" {
			continue
		}
		f := result{"solution": sol.Name, "test": sol.Test, "verdict": sol.Verdict, "mismatch": clip(sol.Mismatch, 1024)}
		for _, t := range sol.Tests {
			if t.Verdict != "OK" {
				f["test"] = t.Test
				f["message"] = clip(t.Message, 2048)
				break
			}
		}
		failures = append(failures, f)
		if len(failures) == 5 {
			break
		}
	}
	mismatches := []result{}
	for _, t := range b.ProgramTests {
		if t.Mismatch != "" {
			mismatches = append(mismatches, result{"id": t.ID, "verdict": t.Verdict, "mismatch": clip(t.Mismatch, 1024)})
		}
		if len(mismatches) == 5 {
			break
		}
	}
	warnings := []string{}
	for _, w := range b.Warnings[:min(len(b.Warnings), 5)] {
		warnings = append(warnings, clip(w, 1024))
	}
	out["solution_failures"], out["program_failures"], out["warning_messages"] = failures, mismatches, warnings
	return out
}
