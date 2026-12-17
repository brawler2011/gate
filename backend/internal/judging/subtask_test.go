package judging

import (
	"testing"

	submissionsmodel "github.com/brawler2011/gate/backend/internal/submissions/model"
	"github.com/brawler2011/gate/backend/pkg/formats/gfmt"
	"github.com/brawler2011/gate/backend/pkg/formats/spec"
	"github.com/brawler2011/gate/backend/pkg/points"
	"github.com/brawler2011/gate/backend/pkg/sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func runWithShortCircuit(p *gfmt.Problem, outcomes map[int]TestResult) (ran []int, results []TestResult) {
	tracker := newSubtaskTracker(p)
	for _, gt := range p.Tests() {
		if tracker.Skip(gt.Group, gt.Test.Ordinal) {
			continue
		}
		ran = append(ran, gt.Test.Ordinal)
		r := outcomes[gt.Test.Ordinal]
		r.TestNumber = gt.Test.Ordinal
		r.Group = gt.Group.Name
		r.Award(gt.Test.Points, p.Grading)
		results = append(results, r)
		tracker.Record(gt.Group, r)
	}
	return ran, results
}

func runAllTests(p *gfmt.Problem, outcomes map[int]TestResult) []TestResult {
	var results []TestResult
	for _, gt := range p.Tests() {
		r := outcomes[gt.Test.Ordinal]
		r.TestNumber = gt.Test.Ordinal
		r.Group = gt.Group.Name
		r.Award(gt.Test.Points, p.Grading)
		results = append(results, r)
	}
	return results
}

func TestSubtaskShortCircuit(t *testing.T) {
	test := func(ordinal int, score points.Value) gfmt.Test {
		return gfmt.Test{Ordinal: ordinal, Points: score * points.Unit}
	}
	half := 0.5

	for name, tc := range map[string]struct {
		problem  *gfmt.Problem
		outcomes map[int]TestResult
		wantRan  []int
		wantZero submissionsmodel.State // if non-zero, assert this state (never GotIE)
	}{
		"stop_on_failure skips rest of group and dependent groups": {
			problem: &gfmt.Problem{Type: "standard", Grading: spec.GradingPoints, Testset: gfmt.Group{Groups: []gfmt.Group{
				{Name: "g1", Aggregate: "min", StopOnFailure: true, Tests: []gfmt.Test{test(1, 20), test(2, 20), test(3, 20)}},
				{Name: "g2", Aggregate: "min", StopOnFailure: true, Requires: []string{"g1"}, Tests: []gfmt.Test{test(4, 30), test(5, 30)}},
				{Name: "g3", Aggregate: "min", StopOnFailure: true, Requires: []string{"g2"}, Tests: []gfmt.Test{test(6, 50)}},
			}}},
			outcomes: map[int]TestResult{
				1: {Verdict: "TLE"}, 2: {Verdict: "OK"}, 3: {Verdict: "OK"},
				4: {Verdict: "OK"}, 5: {Verdict: "OK"}, 6: {Verdict: "OK"},
			},
			wantRan:  []int{1},
			wantZero: submissionsmodel.GotTL,
		},
		"sum group keeps running while dependent group is skipped": {
			problem: &gfmt.Problem{Type: "standard", Grading: spec.GradingPoints, Testset: gfmt.Group{Groups: []gfmt.Group{
				{Name: "g1", Aggregate: "sum", Tests: []gfmt.Test{test(1, 10), test(2, 10), test(3, 10)}},
				{Name: "g2", Aggregate: "sum", Requires: []string{"g1"}, Tests: []gfmt.Test{test(4, 20), test(5, 20)}},
				{Name: "g3", Aggregate: "avg", Tests: []gfmt.Test{test(6, 10), test(7, 20)}},
			}}},
			outcomes: map[int]TestResult{
				1: {Verdict: "WA"}, 2: {Verdict: "OK"}, 3: {Verdict: "OK"},
				4: {Verdict: "OK"}, 5: {Verdict: "OK"},
				6: {Verdict: "OK"}, 7: {Verdict: "WA"},
			},
			wantRan: []int{1, 2, 3, 6, 7},
		},
		"min group skips after zero score but continues after partial score": {
			problem: &gfmt.Problem{Type: "standard", Grading: spec.GradingPoints, Testset: gfmt.Group{Groups: []gfmt.Group{
				{Name: "partial", Aggregate: "min", Tests: []gfmt.Test{test(1, 40), test(2, 40)}},
				{Name: "zero", Aggregate: "min", Tests: []gfmt.Test{test(3, 60), test(4, 60), test(5, 60)}},
			}}},
			outcomes: map[int]TestResult{
				1: {Verdict: sandbox.StatusPoints, Score: &half}, 2: {Verdict: sandbox.StatusOK},
				3: {Verdict: "WA"}, 4: {Verdict: "OK"}, 5: {Verdict: "OK"},
			},
			wantRan: []int{1, 2, 3},
		},
		"parent stop_on_failure lets failing sum subgroup finish before stopping parent": {
			problem: &gfmt.Problem{Type: "standard", Grading: spec.GradingPoints, Testset: gfmt.Group{Groups: []gfmt.Group{
				{Name: "a", StopOnFailure: true, Tests: []gfmt.Test{test(1, 10), test(5, 10)},
					Groups: []gfmt.Group{{Name: "b", Aggregate: "sum", Tests: []gfmt.Test{test(2, 5), test(3, 5)}}}},
			}}},
			outcomes: map[int]TestResult{
				1: {Verdict: "OK"}, 2: {Verdict: "WA"}, 3: {Verdict: "OK"}, 5: {Verdict: "OK"},
			},
			wantRan: []int{1, 2, 3},
		},
		"nested min subgroup stops both itself and parent stop_on_failure": {
			problem: &gfmt.Problem{Type: "standard", Grading: spec.GradingPoints, Testset: gfmt.Group{Groups: []gfmt.Group{
				{Name: "a", StopOnFailure: true, Tests: []gfmt.Test{test(1, 10), test(5, 10)},
					Groups: []gfmt.Group{{Name: "b", Aggregate: "min", Tests: []gfmt.Test{test(2, 5), test(3, 5)}}}},
			}}},
			outcomes: map[int]TestResult{
				1: {Verdict: "OK"}, 2: {Verdict: "WA"}, 3: {Verdict: "OK"}, 5: {Verdict: "OK"},
			},
			wantRan: []int{1, 2},
		},
		"external dependent keeps unfailed subgroup running": {
			problem: &gfmt.Problem{Type: "standard", Grading: spec.GradingPoints, Testset: gfmt.Group{Groups: []gfmt.Group{
				{Name: "a", StopOnFailure: true, Tests: []gfmt.Test{test(1, 10)},
					Groups: []gfmt.Group{{Name: "b", Tests: []gfmt.Test{test(2, 10)}}}},
				{Name: "c", Requires: []string{"b"}, Tests: []gfmt.Test{test(3, 20)}},
			}}},
			outcomes: map[int]TestResult{
				1: {Verdict: "WA"}, 2: {Verdict: "OK"}, 3: {Verdict: "OK"},
			},
			wantRan: []int{1, 2, 3},
		},
		"zero-point passing test in min group does not skip rest or cause IE": {
			problem: &gfmt.Problem{Type: "standard", Grading: spec.GradingPoints, Testset: gfmt.Group{Groups: []gfmt.Group{
				{Name: "samples", Aggregate: "min", Tests: []gfmt.Test{test(1, 0), test(2, 0)}},
				{Name: "g1", Aggregate: "min", StopOnFailure: true, Tests: []gfmt.Test{test(3, 100)}},
			}}},
			outcomes: map[int]TestResult{
				1: {Verdict: "OK"}, 2: {Verdict: "OK"}, 3: {Verdict: "WA"},
			},
			wantRan:  []int{1, 2, 3},
			wantZero: submissionsmodel.GotWA,
		},
		"interleaved subgroup before failed direct test keeps running": {
			problem: &gfmt.Problem{Type: "standard", Grading: spec.GradingPoints, Testset: gfmt.Group{Groups: []gfmt.Group{
				{Name: "a", StopOnFailure: true, Tests: []gfmt.Test{test(2, 10), test(4, 10)},
					Groups: []gfmt.Group{{Name: "b", Tests: []gfmt.Test{test(1, 5), test(3, 5)}}}},
			}}},
			outcomes: map[int]TestResult{
				1: {Verdict: "OK"}, 2: {Verdict: "WA"}, 3: {Verdict: "OK"}, 4: {Verdict: "OK"},
			},
			wantRan: []int{1, 2, 3},
		},
	} {
		t.Run(name, func(t *testing.T) {
			ran, shortResults := runWithShortCircuit(tc.problem, tc.outcomes)
			assert.Equal(t, tc.wantRan, ran)

			shortVerdict := NewVerdictCalculator(tc.problem).Calculate(shortResults)
			fullVerdict := NewVerdictCalculator(tc.problem).Calculate(runAllTests(tc.problem, tc.outcomes))

			assert.Equal(t, fullVerdict.State, shortVerdict.State)
			assert.Equal(t, fullVerdict.Score, shortVerdict.Score)
			assert.Equal(t, fullVerdict.FailedTest, shortVerdict.FailedTest)
			require.NotNil(t, shortVerdict.TestDetails)
			assert.Equal(t, fullVerdict.TestDetails.Groups, shortVerdict.TestDetails.Groups)
			if tc.wantZero != 0 {
				assert.Equal(t, tc.wantZero, shortVerdict.State)
			}
		})
	}
}
