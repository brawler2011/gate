package core

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"uuid"

	corev1 "github.com/brawler2011/gate/backend/contracts/core/v1"
	model "github.com/brawler2011/gate/backend/internal/problems/model"
	"github.com/brawler2011/gate/backend/pkg/formats/spec"
	"github.com/brawler2011/gate/backend/pkg/points"
)

func parsePointsFloat(f float64) (points.Value, error) {
	return points.Parse(strconv.FormatFloat(f, 'f', -1, 64))
}

func nilPointsToContract(p *points.Value) corev1.NilFloat64 {
	if p == nil {
		return corev1.NilFloat64{Null: true}
	}
	return corev1.NewNilFloat64(p.Float64())
}

func nilPointsFromContract(n corev1.NilFloat64) (*points.Value, error) {
	v, ok := n.Get()
	if !ok {
		return nil, nil
	}
	p, err := parsePointsFloat(v)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func nilUUIDToContract(id *uuid.UUID) corev1.NilUUID {
	if id == nil {
		return corev1.NilUUID{Null: true}
	}
	return corev1.NewNilUUID(*id)
}

func nilUUIDFromContract(n corev1.NilUUID) *uuid.UUID {
	v, ok := n.Get()
	if !ok {
		return nil
	}
	return &v
}

func nilStringToContract(s *string) corev1.NilString {
	if s == nil {
		return corev1.NilString{Null: true}
	}
	return corev1.NewNilString(*s)
}

func nilStringFromContract(n corev1.NilString) *string {
	v, ok := n.Get()
	if !ok {
		return nil
	}
	return &v
}

func nilIntToContract(n *int) corev1.NilInt64 {
	if n == nil {
		return corev1.NilInt64{Null: true}
	}
	return corev1.NewNilInt64(int64(*n))
}

func nilIntFromContract(n corev1.NilInt64) *int {
	v, ok := n.Get()
	if !ok {
		return nil
	}
	i := int(v)
	return &i
}

func cloneStrings(src []string) []string {
	if src == nil {
		return nil
	}
	dst := make([]string, len(src))
	copy(dst, src)
	return dst
}

func cloneUUIDs(src []uuid.UUID) []uuid.UUID {
	if src == nil {
		return nil
	}
	dst := make([]uuid.UUID, len(src))
	copy(dst, src)
	return dst
}

func draftFilesToContract(src model.DraftFiles) corev1.ProblemDraftFiles {
	if src == nil {
		return nil
	}
	dst := make(corev1.ProblemDraftFiles, len(src))
	for k, f := range src {
		dst[k] = corev1.ProblemDraftLibraryFile{
			Content:    f.Content,
			AutoUpdate: f.AutoUpdate,
			ObjectID:   nilUUIDToContract(f.ObjectID),
		}
	}
	return dst
}

func draftFilesFromContract(src corev1.ProblemDraftFiles) model.DraftFiles {
	if src == nil {
		return nil
	}
	dst := make(model.DraftFiles, len(src))
	for k, f := range src {
		dst[k] = model.DraftLibraryFile{
			Content:    f.Content,
			AutoUpdate: f.AutoUpdate,
			ObjectID:   nilUUIDFromContract(f.ObjectID),
		}
	}
	return dst
}

func draftPlainFilesToContract(src []model.DraftFile) []corev1.ProblemDraftFile {
	if src == nil {
		return nil
	}
	dst := make([]corev1.ProblemDraftFile, len(src))
	for i, f := range src {
		dst[i] = corev1.ProblemDraftFile{Name: f.Name, Content: f.Content}
	}
	return dst
}

func draftPlainFilesFromContract(src []corev1.ProblemDraftFile) []model.DraftFile {
	if src == nil {
		return nil
	}
	dst := make([]model.DraftFile, len(src))
	for i, f := range src {
		dst[i] = model.DraftFile{Name: f.Name, Content: f.Content}
	}
	return dst
}

func draftStatementToContract(s model.DraftStatement) corev1.ProblemDraftStatement {
	return corev1.ProblemDraftStatement{
		Language:    s.Language,
		Title:       s.Title,
		Legend:      s.Legend,
		Input:       s.Input,
		Output:      s.Output,
		Notes:       s.Notes,
		Interaction: s.Interaction,
		Scoring:     s.Scoring,
		Tutorial:    s.Tutorial,
	}
}

func draftStatementFromContract(s corev1.ProblemDraftStatement) model.DraftStatement {
	return model.DraftStatement{
		Language:    s.Language,
		Title:       s.Title,
		Legend:      s.Legend,
		Input:       s.Input,
		Output:      s.Output,
		Notes:       s.Notes,
		Interaction: s.Interaction,
		Scoring:     s.Scoring,
		Tutorial:    s.Tutorial,
	}
}

func draftGroupToContract(g model.DraftGroup) corev1.ProblemDraftGroup {
	var groups []corev1.ProblemDraftGroup
	if g.Groups != nil {
		groups = make([]corev1.ProblemDraftGroup, len(g.Groups))
		for i, sub := range g.Groups {
			groups[i] = draftGroupToContract(sub)
		}
	}
	return corev1.ProblemDraftGroup{
		ID:            g.ID,
		Name:          g.Name,
		Aggregate:     corev1.ProblemDraftGroupAggregate(g.Aggregate),
		StopOnFailure: g.StopOnFailure,
		Requires:      cloneUUIDs(g.Requires),
		Feedback:      corev1.ProblemDraftGroupFeedback(g.Feedback),
		CheckerArgs:   cloneStrings(g.CheckerArgs),
		ValidatorArgs: cloneStrings(g.ValidatorArgs),
		Groups:        groups,
	}
}

func draftGroupFromContract(g corev1.ProblemDraftGroup) model.DraftGroup {
	var groups []model.DraftGroup
	if g.Groups != nil {
		groups = make([]model.DraftGroup, len(g.Groups))
		for i, sub := range g.Groups {
			groups[i] = draftGroupFromContract(sub)
		}
	}
	return model.DraftGroup{
		ID:            g.ID,
		Name:          g.Name,
		Aggregate:     string(g.Aggregate),
		StopOnFailure: g.StopOnFailure,
		Requires:      cloneUUIDs(g.Requires),
		Feedback:      string(g.Feedback),
		CheckerArgs:   cloneStrings(g.CheckerArgs),
		ValidatorArgs: cloneStrings(g.ValidatorArgs),
		Groups:        groups,
	}
}

func draftToContract(d model.Draft) *corev1.ProblemDraft {
	out := &corev1.ProblemDraft{
		ProblemID:     d.ProblemID,
		Revision:      d.Revision,
		Title:         d.Title,
		ShortName:     d.ShortName,
		Type:          corev1.ProblemType(d.Type),
		Grading:       corev1.ProblemGrading(d.Grading),
		TimeLimitMs:   nilIntToContract(d.TimeLimitMs),
		MemoryLimitMB: int64(d.MemoryLimitMb),
		MaxScore:      nilPointsToContract(d.MaxScore),
		MainSolution:  nilStringToContract(d.MainSolution),
		InputFile:     d.InputFile,
		OutputFile:    d.OutputFile,
		EitherStreams: d.EitherStreams,
		Processes:     int32(d.Processes), //nolint:gosec // bounded small integer
		Passes:        int32(d.Passes),    //nolint:gosec // bounded small integer
		Library:       draftFilesToContract(d.Library),
		Graders:       draftPlainFilesToContract(d.Graders),
		SolutionName:  d.SolutionName,
		Attachments:   draftPlainFilesToContract(d.Attachments),
		Testset:       draftGroupToContract(d.Testset),
	}
	if d.TimeRule != nil {
		out.TimeRule.SetTo(corev1.ProblemTimeRule{
			AcceptedFactor: d.TimeRule.AcceptedFactor,
			TleFactor:      d.TimeRule.TLEFactor,
			ResolutionMs:   int64(d.TimeRule.ResolutionMs),
		})
	} else {
		out.TimeRule.SetToNull()
	}
	if d.Checker != nil {
		var tests []corev1.ProblemDraftCheckerTest
		if d.Checker.Tests != nil {
			tests = make([]corev1.ProblemDraftCheckerTest, len(d.Checker.Tests))
			for i, t := range d.Checker.Tests {
				tests[i] = corev1.ProblemDraftCheckerTest{
					ID:      t.ID,
					Input:   t.Input,
					Output:  t.Output,
					Answer:  t.Answer,
					Verdict: corev1.ProblemDraftCheckerTestVerdict(t.Verdict),
					Points:  nilPointsToContract(t.Points),
				}
			}
		}
		out.Checker.SetTo(corev1.ProblemDraftChecker{
			Language: d.Checker.Language,
			Source:   d.Checker.Source,
			Files:    draftFilesToContract(d.Checker.Files),
			Standard: d.Checker.Standard,
			Adapter:  corev1.ProblemDraftAdapter(d.Checker.Adapter),
			Args:     cloneStrings(d.Checker.Args),
			Tests:    tests,
		})
	} else {
		out.Checker.SetToNull()
	}
	if d.Interactor != nil {
		out.Interactor.SetTo(corev1.ProblemDraftInteractor{
			Language: d.Interactor.Language,
			Source:   d.Interactor.Source,
			Files:    draftFilesToContract(d.Interactor.Files),
			Adapter:  corev1.ProblemDraftAdapter(d.Interactor.Adapter),
			Args:     cloneStrings(d.Interactor.Args),
		})
	} else {
		out.Interactor.SetToNull()
	}
	if d.Validators != nil {
		out.Validators = make([]corev1.ProblemDraftValidator, len(d.Validators))
		for i, v := range d.Validators {
			var tests []corev1.ProblemDraftValidatorTest
			if v.Tests != nil {
				tests = make([]corev1.ProblemDraftValidatorTest, len(v.Tests))
				for j, t := range v.Tests {
					tests[j] = corev1.ProblemDraftValidatorTest{
						ID:    t.ID,
						Input: t.Input,
						Valid: t.Valid,
						Group: t.Group,
					}
				}
			}
			out.Validators[i] = corev1.ProblemDraftValidator{
				Name:     v.Name,
				Language: v.Language,
				Source:   v.Source,
				Files:    draftFilesToContract(v.Files),
				Adapter:  corev1.ProblemDraftAdapter(v.Adapter),
				Args:     cloneStrings(v.Args),
				Groups:   cloneUUIDs(v.Groups),
				Tests:    tests,
			}
		}
	}
	if d.Generators != nil {
		out.Generators = make([]corev1.ProblemDraftNamedProgram, len(d.Generators))
		for i, g := range d.Generators {
			out.Generators[i] = corev1.ProblemDraftNamedProgram{
				Name:     g.Name,
				Language: g.Language,
				Source:   g.Source,
				Files:    draftFilesToContract(g.Files),
			}
		}
	}
	if d.Solutions != nil {
		out.Solutions = make([]corev1.ProblemDraftSolution, len(d.Solutions))
		for i, s := range d.Solutions {
			var verdicts []corev1.ProblemSolutionVerdict
			if s.Verdicts != nil {
				verdicts = make([]corev1.ProblemSolutionVerdict, len(s.Verdicts))
				for j, v := range s.Verdicts {
					verdicts[j] = corev1.ProblemSolutionVerdict(v)
				}
			}
			out.Solutions[i] = corev1.ProblemDraftSolution{
				Name:     s.Name,
				Language: s.Language,
				Source:   s.Source,
				Files:    draftFilesToContract(s.Files),
				Verdicts: verdicts,
				Points:   nilPointsToContract(s.Points),
			}
		}
	}
	if d.Statements != nil {
		out.Statements = make([]corev1.ProblemDraftStatement, len(d.Statements))
		for i, s := range d.Statements {
			out.Statements[i] = draftStatementToContract(s)
		}
	}
	if d.Assets != nil {
		out.Assets = make([]corev1.ProblemDraftAsset, len(d.Assets))
		for i, a := range d.Assets {
			out.Assets[i] = corev1.ProblemDraftAsset{Name: a.Name, ObjectID: a.ObjectID}
		}
	}
	if d.Tests != nil {
		out.Tests = make([]corev1.ProblemDraftTest, len(d.Tests))
		for i, t := range d.Tests {
			var steps []corev1.ProblemDraftStep
			if t.Input.Steps != nil {
				steps = make([]corev1.ProblemDraftStep, len(t.Input.Steps))
				for j, st := range t.Input.Steps {
					steps[j] = corev1.ProblemDraftStep{
						Generator: st.Generator,
						Args:      cloneStrings(st.Args),
					}
				}
			}
			out.Tests[i] = corev1.ProblemDraftTest{
				Points:  t.Points.Float64(),
				ID:      t.ID,
				Ordinal: int64(t.Ordinal),
				GroupID: t.GroupID,
				Sample:  t.Sample,
				Pretest: t.Pretest,
				Input: corev1.ProblemDraftInput{
					Mode:     corev1.ProblemDraftInputMode(t.Input.Mode),
					ObjectID: nilUUIDToContract(t.Input.ObjectID),
					Key:      t.Input.Key,
					Steps:    steps,
					File:     t.Input.File,
				},
				Answer: corev1.ProblemDraftAnswer{
					Mode:     corev1.ProblemDraftAnswerMode(t.Answer.Mode),
					ObjectID: nilUUIDToContract(t.Answer.ObjectID),
					Solution: nilStringToContract(t.Answer.Solution),
				},
				StatementInput:  nilStringToContract(t.StatementInput),
				StatementOutput: nilStringToContract(t.StatementOutput),
			}
		}
	}
	return out
}

func draftFromContract(src *corev1.ProblemDraft) (*model.Draft, error) {
	maxScore, err := nilPointsFromContract(src.MaxScore)
	if err != nil {
		return nil, fmt.Errorf("max_score: %w", err)
	}
	out := &model.Draft{
		ProblemID:     src.ProblemID,
		Revision:      src.Revision,
		Title:         src.Title,
		ShortName:     src.ShortName,
		Type:          string(src.Type),
		Grading:       string(src.Grading),
		TimeLimitMs:   nilIntFromContract(src.TimeLimitMs),
		MemoryLimitMb: int(src.MemoryLimitMB),
		MaxScore:      maxScore,
		DraftContent: model.DraftContent{
			MainSolution:  nilStringFromContract(src.MainSolution),
			Library:       draftFilesFromContract(src.Library),
			Graders:       draftPlainFilesFromContract(src.Graders),
			SolutionName:  src.SolutionName,
			Attachments:   draftPlainFilesFromContract(src.Attachments),
			Testset:       draftGroupFromContract(src.Testset),
			InputFile:     src.InputFile,
			OutputFile:    src.OutputFile,
			EitherStreams: src.EitherStreams,
			Processes:     int(src.Processes),
			Passes:        int(src.Passes),
		},
	}
	if tr, ok := src.TimeRule.Get(); ok {
		out.TimeRule = &spec.TimeRule{
			AcceptedFactor: tr.AcceptedFactor,
			TLEFactor:      tr.TleFactor,
			ResolutionMs:   int(tr.ResolutionMs),
		}
	}
	if c, ok := src.Checker.Get(); ok {
		var tests []model.DraftCheckerTest
		if c.Tests != nil {
			tests = make([]model.DraftCheckerTest, len(c.Tests))
			for i, t := range c.Tests {
				pts, err := nilPointsFromContract(t.Points)
				if err != nil {
					return nil, fmt.Errorf("checker.tests[%d].points: %w", i, err)
				}
				tests[i] = model.DraftCheckerTest{
					ID:      t.ID,
					Input:   t.Input,
					Output:  t.Output,
					Answer:  t.Answer,
					Verdict: string(t.Verdict),
					Points:  pts,
				}
			}
		}
		out.Checker = &model.DraftChecker{
			DraftProgram: model.DraftProgram{
				Language: c.Language,
				Source:   c.Source,
				Files:    draftFilesFromContract(c.Files),
			},
			DraftJury: model.DraftJury{
				Adapter: string(c.Adapter),
				Args:    cloneStrings(c.Args),
			},
			Standard: c.Standard,
			Tests:    tests,
		}
	}
	if inter, ok := src.Interactor.Get(); ok {
		out.Interactor = &model.DraftInteractor{
			DraftProgram: model.DraftProgram{
				Language: inter.Language,
				Source:   inter.Source,
				Files:    draftFilesFromContract(inter.Files),
			},
			DraftJury: model.DraftJury{
				Adapter: string(inter.Adapter),
				Args:    cloneStrings(inter.Args),
			},
		}
	}
	if src.Validators != nil {
		out.Validators = make([]model.DraftValidator, len(src.Validators))
		for i, v := range src.Validators {
			var tests []model.DraftValidatorTest
			if v.Tests != nil {
				tests = make([]model.DraftValidatorTest, len(v.Tests))
				for j, t := range v.Tests {
					tests[j] = model.DraftValidatorTest{
						ID:    t.ID,
						Input: t.Input,
						Valid: t.Valid,
						Group: t.Group,
					}
				}
			}
			out.Validators[i] = model.DraftValidator{
				DraftNamedProgram: model.DraftNamedProgram{
					Name: v.Name,
					DraftProgram: model.DraftProgram{
						Language: v.Language,
						Source:   v.Source,
						Files:    draftFilesFromContract(v.Files),
					},
				},
				DraftJury: model.DraftJury{
					Adapter: string(v.Adapter),
					Args:    cloneStrings(v.Args),
				},
				Groups: cloneUUIDs(v.Groups),
				Tests:  tests,
			}
		}
	}
	if src.Generators != nil {
		out.Generators = make([]model.DraftNamedProgram, len(src.Generators))
		for i, g := range src.Generators {
			out.Generators[i] = model.DraftNamedProgram{
				Name: g.Name,
				DraftProgram: model.DraftProgram{
					Language: g.Language,
					Source:   g.Source,
					Files:    draftFilesFromContract(g.Files),
				},
			}
		}
	}
	if src.Solutions != nil {
		out.Solutions = make([]model.DraftSolution, len(src.Solutions))
		for i, s := range src.Solutions {
			pts, err := nilPointsFromContract(s.Points)
			if err != nil {
				return nil, fmt.Errorf("solutions[%d].points: %w", i, err)
			}
			var verdicts []string
			if s.Verdicts != nil {
				verdicts = make([]string, len(s.Verdicts))
				for j, v := range s.Verdicts {
					verdicts[j] = string(v)
				}
			}
			out.Solutions[i] = model.DraftSolution{
				DraftNamedProgram: model.DraftNamedProgram{
					Name: s.Name,
					DraftProgram: model.DraftProgram{
						Language: s.Language,
						Source:   s.Source,
						Files:    draftFilesFromContract(s.Files),
					},
				},
				Verdicts: verdicts,
				Points:   pts,
			}
		}
	}
	if src.Statements != nil {
		out.Statements = make([]model.DraftStatement, len(src.Statements))
		for i, s := range src.Statements {
			out.Statements[i] = draftStatementFromContract(s)
		}
	}
	if src.Assets != nil {
		out.Assets = make([]model.DraftAsset, len(src.Assets))
		for i, a := range src.Assets {
			out.Assets[i] = model.DraftAsset{Name: a.Name, ObjectID: a.ObjectID}
		}
	}
	if src.Tests != nil {
		out.Tests = make([]model.DraftTest, len(src.Tests))
		for i, t := range src.Tests {
			pts, err := parsePointsFloat(t.Points)
			if err != nil {
				return nil, fmt.Errorf("tests[%d].points: %w", i, err)
			}
			var steps []model.DraftStep
			if t.Input.Steps != nil {
				steps = make([]model.DraftStep, len(t.Input.Steps))
				for j, st := range t.Input.Steps {
					steps[j] = model.DraftStep{
						Generator: st.Generator,
						Args:      cloneStrings(st.Args),
					}
				}
			}
			out.Tests[i] = model.DraftTest{
				Points:  pts,
				ID:      t.ID,
				Ordinal: int(t.Ordinal),
				GroupID: t.GroupID,
				Sample:  t.Sample,
				Pretest: t.Pretest,
				Input: model.DraftInput{
					Mode:     string(t.Input.Mode),
					ObjectID: nilUUIDFromContract(t.Input.ObjectID),
					Key:      t.Input.Key,
					Steps:    steps,
					File:     t.Input.File,
				},
				Answer: model.DraftAnswer{
					Mode:     string(t.Answer.Mode),
					ObjectID: nilUUIDFromContract(t.Answer.ObjectID),
					Solution: nilStringFromContract(t.Answer.Solution),
				},
				StatementInput:  nilStringFromContract(t.StatementInput),
				StatementOutput: nilStringFromContract(t.StatementOutput),
			}
		}
	}
	return out, nil
}

func problemBuildToContract(b model.ProblemBuildReport) (*corev1.ProblemBuild, error) {
	out := &corev1.ProblemBuild{
		ID:             b.ID,
		ProblemID:      b.ProblemID,
		OrganizationID: b.OrganizationID,
		Revision:       b.Revision,
		State:          corev1.ProblemBuildState(b.State),
		Attempt:        int64(b.Attempt),
		MaxAttempts:    int64(b.MaxAttempts),
		Deadline:       b.Deadline,
		CreatedAt:      b.CreatedAt,
		FinishedAt:     corev1.NilDateTime{Null: b.FinishedAt == nil},
		Diagnostic:     corev1.NilProblemBuildDiagnostic{Null: true},
		Warnings:       cloneStrings(b.Warnings),
	}
	if b.FinishedAt != nil {
		out.FinishedAt.SetTo(*b.FinishedAt)
	}
	if trimmed := bytes.TrimSpace(b.Diagnostic); len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
		var diag corev1.ProblemBuildDiagnostic
		if err := json.Unmarshal(trimmed, &diag); err != nil {
			return nil, fmt.Errorf("decode build diagnostic: %w", err)
		}
		out.Diagnostic.SetTo(diag)
	}
	if b.Solutions != nil {
		out.Solutions = make([]corev1.ProblemBuildSolution, len(b.Solutions))
		for i, s := range b.Solutions {
			out.Solutions[i] = corev1.ProblemBuildSolution{
				Name:     s.Name,
				Verdict:  corev1.ProblemSolutionVerdict(s.Verdict),
				Test:     nilIntToContract(s.Test),
				TimeMs:   s.TimeMs,
				Points:   nilPointsToContract(s.Points),
				Mismatch: s.Mismatch,
			}
		}
	}
	if b.ProgramTests != nil {
		out.ProgramTests = make([]corev1.ProblemBuildProgramTest, len(b.ProgramTests))
		for i, t := range b.ProgramTests {
			out.ProgramTests[i] = corev1.ProblemBuildProgramTest{
				ID:       t.ID,
				Verdict:  t.Verdict,
				Points:   nilPointsToContract(t.Points),
				Mismatch: t.Mismatch,
			}
		}
	}
	return out, nil
}
