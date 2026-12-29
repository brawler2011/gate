package builder

import (
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/brawler2011/gate/backend/internal/judging"
	model "github.com/brawler2011/gate/backend/internal/problems/model"
	"github.com/brawler2011/gate/backend/pkg/sandbox"
	"github.com/stretchr/testify/require"
)

func TestFailureTruncatesAtRuneBoundary(t *testing.T) {
	prefix := strings.Repeat("a", 8191)
	var failure *Failure
	require.ErrorAs(t, fail("compile", 0, "author", errors.New(prefix+"я")), &failure)
	require.True(t, failure.Truncated)
	require.True(t, utf8.ValidString(failure.Message))
	require.Equal(t, prefix, failure.Message)
}

func TestWarnTimeMargins(t *testing.T) {
	t.Parallel()
	tl := 2000
	ms := func(v int64) int64 { return v * int64(time.Millisecond) }

	t.Run("warns on slowest test over half the time limit", func(t *testing.T) {
		t.Parallel()
		e := &execution{
			build: model.ProblemBuild{Snapshot: model.BuildSnapshot{Draft: model.Draft{
				Type:        "standard",
				TimeLimitMs: &tl,
				DraftContent: model.DraftContent{
					Solutions: []model.DraftSolution{
						{DraftNamedProgram: model.DraftNamedProgram{Name: "fast"}, Verdicts: []string{"OK"}},
						{DraftNamedProgram: model.DraftNamedProgram{Name: "exact"}, Verdicts: []string{"OK"}},
						{DraftNamedProgram: model.DraftNamedProgram{Name: "slow"}, Verdicts: []string{"OK"}},
						{DraftNamedProgram: model.DraftNamedProgram{Name: "wa"}, Verdicts: []string{"WA"}},
						{DraftNamedProgram: model.DraftNamedProgram{Name: "failing"}, Verdicts: []string{"OK"}},
					},
				},
			}}},
			solutions: map[string][]judging.TestResult{
				"fast":    {{TestNumber: 1, Verdict: sandbox.StatusOK, Time: ms(400)}},
				"exact":   {{TestNumber: 1, Verdict: sandbox.StatusOK, Time: ms(1000)}},
				"slow":    {{TestNumber: 1, Verdict: sandbox.StatusOK, Time: ms(1100)}, {TestNumber: 2, Verdict: sandbox.StatusOK, Time: ms(1450)}},
				"wa":      {{TestNumber: 1, Verdict: sandbox.StatusOK, Time: ms(1800)}, {TestNumber: 2, Verdict: sandbox.StatusWA, Time: ms(50)}},
				"failing": {{TestNumber: 1, Verdict: sandbox.StatusOK, Time: ms(1500)}, {TestNumber: 2, Verdict: sandbox.StatusWA, Time: ms(10)}},
			},
			uncompiled: map[string]bool{},
		}

		e.warnTimeMargins()
		require.Equal(t, []string{
			"solution slow: test 2 runs 1450 ms, exceeding the 2x safety margin (1000 ms for 2000 ms time limit)",
		}, e.warnings)
	})

	t.Run("skips output-only drafts", func(t *testing.T) {
		t.Parallel()
		e := &execution{
			build: model.ProblemBuild{Snapshot: model.BuildSnapshot{Draft: model.Draft{
				Type:        "output-only",
				TimeLimitMs: &tl,
				DraftContent: model.DraftContent{
					Solutions: []model.DraftSolution{{DraftNamedProgram: model.DraftNamedProgram{Name: "main"}, Verdicts: []string{"OK"}}},
				},
			}}},
			solutions:  map[string][]judging.TestResult{"main": {{TestNumber: 1, Verdict: sandbox.StatusOK, Time: ms(1500)}}},
			uncompiled: map[string]bool{},
		}

		e.warnTimeMargins()
		require.Empty(t, e.warnings)
	})
}
