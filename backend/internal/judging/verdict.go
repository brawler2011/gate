package judging

import (
	"fmt"
	"math"

	"github.com/brawler2011/gate/backend/pkg/formats/gfmt"
	"github.com/brawler2011/gate/backend/pkg/formats/spec"
	"github.com/brawler2011/gate/backend/pkg/points"
	"github.com/brawler2011/gate/backend/pkg/sandbox"

	submissionsmodel "github.com/brawler2011/gate/backend/internal/submissions/model"
)

func safeInt32[T ~int | ~int64 | ~float64](v T) int32 {
	v64 := float64(v)
	if v64 > math.MaxInt32 {
		return math.MaxInt32
	}
	if v64 < math.MinInt32 {
		return math.MinInt32
	}
	return int32(v)
}

const maxTestDetailSize = 128 * 1024

func truncateDetailString(s string) (string, bool) {
	if len(s) > maxTestDetailSize {
		return s[:maxTestDetailSize], true
	}
	return s, false
}

type TestResult struct {
	TestNumber int
	Sample     bool
	Public     bool
	Group      string
	Verdict    sandbox.Status
	// Score is the share of the test's points a checker or interactor gave with POINTS; Award turns it into Points.
	Score         *float64
	Points        points.Value
	Time          int64 // nanoseconds
	Memory        int64 // bytes
	Message       string
	Error         string
	Input         string
	Output        string
	Answer        string
	CheckerOutput string
	IsTruncated   bool
}

// Award settles what the test earned: OK earns its points, and POINTS the jury's share of them, which passes the test only
// when it is all of them. Points on a pass-fail problem or a share outside 0 to 1 are a jury failure.
func (r *TestResult) Award(max points.Value, grading string) {
	r.Points = 0
	switch {
	case r.Verdict == sandbox.StatusOK:
		r.Points = max
	case r.Verdict != sandbox.StatusPoints:
	case grading != spec.GradingPoints:
		r.Verdict, r.Message = sandbox.StatusFail, "the jury gave points on a pass-fail problem"
	case r.Score == nil:
		r.Verdict, r.Message = sandbox.StatusFail, "the jury gave no points with the POINTS verdict"
	default:
		share := *r.Score
		earned, ok := points.FromFloat(share * max.Float64())
		switch {
		case !ok || share < 0 || share > 1:
			r.Verdict, r.Message = sandbox.StatusFail, fmt.Sprintf("the jury gave a share of %g, not from 0 to 1", share)
		// A test worth nothing passes with any share.
		case max == 0:
			r.Verdict = sandbox.StatusOK
		case earned == max:
			r.Verdict, r.Points = sandbox.StatusOK, earned
		default:
			r.Points = earned
		}
	}
}

type FinalVerdict struct {
	State       submissionsmodel.State
	Score       points.Value
	MaxTime     int32 // milliseconds
	MaxMemory   int32 // megabytes
	Message     string
	FailedTest  *int
	Pretests    bool
	TestDetails *submissionsmodel.SubmissionTestDetails
}

// VerdictCalculator grades awarded test results of a problem.
type VerdictCalculator struct {
	problem *gfmt.Problem
}

func NewVerdictCalculator(problem *gfmt.Problem) *VerdictCalculator {
	return &VerdictCalculator{problem: problem}
}

func MapSandboxVerdict(verdict sandbox.Status) submissionsmodel.State {
	switch verdict {
	case sandbox.StatusOK:
		return submissionsmodel.Accepted
	case sandbox.StatusWA, sandbox.StatusPoints:
		return submissionsmodel.GotWA
	case sandbox.StatusTLE:
		return submissionsmodel.GotTL
	case sandbox.StatusILE:
		return submissionsmodel.GotIL
	case sandbox.StatusMLE:
		return submissionsmodel.GotML
	case sandbox.StatusOLE:
		return submissionsmodel.GotOL
	case sandbox.StatusRE:
		return submissionsmodel.GotRE
	case sandbox.StatusPE:
		return submissionsmodel.GotPE
	case sandbox.StatusCE:
		return submissionsmodel.GotCE
	case sandbox.StatusFail:
		return submissionsmodel.GotIE
	default:
		return submissionsmodel.GotIE
	}
}

func buildSubmissionTestDetails(results []TestResult, scored bool) *submissionsmodel.SubmissionTestDetails {
	if len(results) == 0 {
		return nil
	}

	testItems := make([]submissionsmodel.TestDetailItem, 0, len(results))
	var failedTestDetails *submissionsmodel.FailedTestDetail

	for _, result := range results {
		item := submissionsmodel.TestDetailItem{
			TestIndex: safeInt32(result.TestNumber),
			Verdict:   string(result.Verdict),
			TimeMs:    safeInt32(result.Time / 1_000_000),
			MemoryKb:  safeInt32(result.Memory / 1024),
			Sample:    result.Sample,
			Group:     result.Group,
		}
		if scored {
			item.Points = &result.Points
		}
		testItems = append(testItems, item)

		if result.Verdict != sandbox.StatusOK && failedTestDetails == nil {
			inStr, inTrunc := truncateDetailString(result.Input)
			outStr, outTrunc := truncateDetailString(result.Output)
			ansStr, ansTrunc := truncateDetailString(result.Answer)
			chkStr, chkTrunc := truncateDetailString(result.CheckerOutput)
			errStr, errTrunc := truncateDetailString(result.Message)

			isTruncated := result.IsTruncated || inTrunc || outTrunc || ansTrunc || chkTrunc || errTrunc

			failedTestDetails = &submissionsmodel.FailedTestDetail{
				TestIndex:     safeInt32(result.TestNumber),
				Public:        result.Public,
				Input:         inStr,
				Output:        outStr,
				Answer:        ansStr,
				CheckerOutput: chkStr,
				ErrorMessage:  errStr,
				IsTruncated:   isTruncated,
			}
		}
	}

	return &submissionsmodel.SubmissionTestDetails{
		Tests:             testItems,
		FailedTestDetails: failedTestDetails,
	}
}

// Calculate grades awarded results. A pass-fail problem takes the verdict of the first failed test.
// A points problem is accepted at full score and partial above zero, as on Codeforces; at zero it takes the first failed test's verdict.
func (vc *VerdictCalculator) Calculate(results []TestResult) *FinalVerdict {
	byTest := make(map[int]TestResult, len(results))
	var maxTime, maxMemory int64
	for _, r := range results {
		byTest[r.TestNumber] = r
		maxTime = max(maxTime, r.Time)
		maxMemory = max(maxMemory, r.Memory)
	}
	scored := vc.problem.Grading == spec.GradingPoints
	verdict := &FinalVerdict{State: submissionsmodel.Accepted, MaxTime: safeInt32(maxTime / 1_000_000), MaxMemory: safeInt32(maxMemory / 1024 / 1024),
		TestDetails: buildSubmissionTestDetails(results, scored)}
	var failed *gfmt.Test
	for _, t := range vc.problem.Tests() {
		if r, ok := byTest[t.Test.Ordinal]; !ok || r.Verdict != sandbox.StatusOK {
			failed = &t.Test
			break
		}
	}
	earned := gfmt.Full
	if scored {
		earned = func(t gfmt.Test) (points.Value, bool) {
			r, ok := byTest[t.Ordinal]
			return r.Points, ok && r.Verdict == sandbox.StatusOK
		}
	}
	score, groups := vc.problem.Grade(earned)
	max, _ := vc.problem.Grade(gfmt.Full)
	if verdict.TestDetails != nil {
		verdict.TestDetails.Groups = groupResults(groups, scored)
		if scored {
			verdict.TestDetails.Subtasks = subtaskScores(&vc.problem.Testset, groups, byTest)
		}
	}
	switch {
	case failed == nil || scored && max > 0 && score == max:
		verdict.Score, verdict.Message = max, "All tests passed"
	case scored && score > 0:
		verdict.State, verdict.Score, verdict.Message = submissionsmodel.Partial, score, "Score: "+score.String()
	default:
		n := failed.Ordinal
		verdict.FailedTest = &n
		verdict.State, verdict.Message = submissionsmodel.GotIE, fmt.Sprintf("Test %d was not judged", n)
		if r, ok := byTest[n]; ok {
			verdict.State, verdict.Message = MapSandboxVerdict(r.Verdict), fmt.Sprintf("Failed on test %d: %s", n, r.Message)
		}
	}
	return verdict
}

// groupResults carries feedback policies for the report, and scores when scored is set.
func groupResults(groups []gfmt.GroupResult, scored bool) []submissionsmodel.GroupResult {
	results := make([]submissionsmodel.GroupResult, 0, len(groups))
	for _, g := range groups {
		result := submissionsmodel.GroupResult{Name: g.Group.Name, Feedback: g.Group.Feedback}
		if scored {
			result.Score, result.Points = &g.Score, &g.Max
		}
		results = append(results, result)
	}
	return results
}

// Only additive top-level groups are independent. Tests outside groups form one component.
func subtaskScores(root *gfmt.Group, groups []gfmt.GroupResult, tests map[int]TestResult) []points.Value {
	if len(root.Groups) == 0 || root.StopOnFailure || (root.Aggregate != "" && root.Aggregate != "sum") {
		return nil
	}
	scores := make([]points.Value, len(root.Groups))
	index := make(map[*gfmt.Group]int, len(root.Groups))
	for i := range root.Groups {
		index[&root.Groups[i]] = i
	}
	for _, g := range groups {
		if i, ok := index[g.Group]; ok {
			scores[i] = g.Score
		}
	}
	if len(root.Tests) > 0 {
		var direct points.Value
		for _, t := range root.Tests {
			direct += tests[t.Ordinal].Points
		}
		scores = append(scores, direct)
	}
	return scores
}
