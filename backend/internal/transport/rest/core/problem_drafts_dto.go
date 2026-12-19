package core

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"uuid"

	corev1 "github.com/brawler2011/gate/backend/contracts/core/v1"
	model "github.com/brawler2011/gate/backend/internal/problems/model"
	"github.com/brawler2011/gate/backend/pkg/formats/spec"
	"github.com/brawler2011/gate/backend/pkg/points"
)

func mapSlice[S, D any](src []S, fn func(S) D) []D {
	if src == nil {
		return nil
	}
	dst := make([]D, len(src))
	for i, v := range src {
		dst[i] = fn(v)
	}
	return dst
}

func mapSliceErr[S, D any](src []S, fn func(S) (D, error)) ([]D, error) {
	if src == nil {
		return nil, nil
	}
	dst := make([]D, len(src))
	for i, v := range src {
		var err error
		if dst[i], err = fn(v); err != nil {
			return nil, fmt.Errorf("[%d]: %w", i, err)
		}
	}
	return dst, nil
}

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
	if v, ok := n.Get(); ok {
		return &v
	}
	return nil
}

func nilStringToContract(s *string) corev1.NilString {
	if s == nil {
		return corev1.NilString{Null: true}
	}
	return corev1.NewNilString(*s)
}

func nilStringFromContract(n corev1.NilString) *string {
	if v, ok := n.Get(); ok {
		return &v
	}
	return nil
}

func nilIntToContract(n *int) corev1.NilInt64 {
	if n == nil {
		return corev1.NilInt64{Null: true}
	}
	return corev1.NewNilInt64(int64(*n))
}

func nilIntFromContract(n corev1.NilInt64) *int {
	if v, ok := n.Get(); ok {
		i := int(v)
		return &i
	}
	return nil
}

func draftFilesToContract(src model.DraftFiles) corev1.ProblemDraftFiles {
	if src == nil {
		return nil
	}
	dst := make(corev1.ProblemDraftFiles, len(src))
	for k, f := range src {
		dst[k] = corev1.ProblemDraftLibraryFile{Content: f.Content, AutoUpdate: f.AutoUpdate, ObjectID: nilUUIDToContract(f.ObjectID)}
	}
	return dst
}

func draftFilesFromContract(src corev1.ProblemDraftFiles) model.DraftFiles {
	if src == nil {
		return nil
	}
	dst := make(model.DraftFiles, len(src))
	for k, f := range src {
		dst[k] = model.DraftLibraryFile{Content: f.Content, AutoUpdate: f.AutoUpdate, ObjectID: nilUUIDFromContract(f.ObjectID)}
	}
	return dst
}

func draftStatementToContract(s model.DraftStatement) corev1.ProblemDraftStatement {
	out := corev1.ProblemDraftStatement{
		Language: s.Language, Title: s.Title, Legend: s.Legend, Input: s.Input, Output: s.Output,
		Notes: s.Notes, Interaction: s.Interaction, Scoring: s.Scoring, Tutorial: s.Tutorial,
	}
	if s.PDF != "" {
		out.Pdf.SetTo(s.PDF)
	}
	return out
}

func draftStatementFromContract(s corev1.ProblemDraftStatement) model.DraftStatement {
	return model.DraftStatement{
		Language: s.Language, Title: s.Title, Legend: s.Legend, Input: s.Input, Output: s.Output,
		Notes: s.Notes, Interaction: s.Interaction, Scoring: s.Scoring, Tutorial: s.Tutorial, PDF: s.Pdf.Value,
	}
}

func draftGroupToContract(g model.DraftGroup) corev1.ProblemDraftGroup {
	return corev1.ProblemDraftGroup{
		ID: g.ID, Name: g.Name, Aggregate: corev1.ProblemDraftGroupAggregate(g.Aggregate),
		StopOnFailure: g.StopOnFailure, Requires: slices.Clone(g.Requires), Feedback: corev1.ProblemDraftGroupFeedback(g.Feedback),
		CheckerArgs: slices.Clone(g.CheckerArgs), ValidatorArgs: slices.Clone(g.ValidatorArgs),
		Groups: mapSlice(g.Groups, draftGroupToContract),
	}
}

func draftGroupFromContract(g corev1.ProblemDraftGroup) model.DraftGroup {
	return model.DraftGroup{
		ID: g.ID, Name: g.Name, Aggregate: string(g.Aggregate),
		StopOnFailure: g.StopOnFailure, Requires: slices.Clone(g.Requires), Feedback: string(g.Feedback),
		CheckerArgs: slices.Clone(g.CheckerArgs), ValidatorArgs: slices.Clone(g.ValidatorArgs),
		Groups: mapSlice(g.Groups, draftGroupFromContract),
	}
}

func draftToContract(d model.Draft) *corev1.ProblemDraft {
	out := &corev1.ProblemDraft{
		Tags: d.Tags, Difficulty: ratingDTO(d.Difficulty), Origin: originDTO(d.Origin),
		ProblemID: d.ProblemID, Revision: d.Revision, Title: d.Title,
		Type: corev1.ProblemType(d.Type), Grading: corev1.ProblemGrading(d.Grading),
		TimeLimitMs: nilIntToContract(d.TimeLimitMs), MemoryLimitMB: int64(d.MemoryLimitMb), MaxScore: nilPointsToContract(d.MaxScore),
		TimeRule: corev1.NilProblemTimeRule{Null: true}, Checker: corev1.NilProblemDraftChecker{Null: true}, Interactor: corev1.NilProblemDraftInteractor{Null: true},
		MainSolution: nilStringToContract(d.MainSolution), InputFile: d.InputFile, OutputFile: d.OutputFile, EitherStreams: d.EitherStreams,
		Processes: int32(d.Processes), Passes: int32(d.Passes), //nolint:gosec // bounded small integers
		Library: draftFilesToContract(d.Library), SolutionName: d.SolutionName, Testset: draftGroupToContract(d.Testset),
		Graders:     mapSlice(d.Graders, func(f model.DraftFile) corev1.ProblemDraftFile { return corev1.ProblemDraftFile{Name: f.Name, Content: f.Content} }),
		Attachments: mapSlice(d.Attachments, func(f model.DraftFile) corev1.ProblemDraftFile { return corev1.ProblemDraftFile{Name: f.Name, Content: f.Content} }),
		Statements:  mapSlice(d.Statements, draftStatementToContract),
		Assets:      mapSlice(d.Assets, func(a model.DraftAsset) corev1.ProblemDraftAsset { return corev1.ProblemDraftAsset{Name: a.Name, ObjectID: a.ObjectID} }),
		Generators: mapSlice(d.Generators, func(g model.DraftNamedProgram) corev1.ProblemDraftNamedProgram {
			return corev1.ProblemDraftNamedProgram{Name: g.Name, Language: g.Language, Source: g.Source, Files: draftFilesToContract(g.Files)}
		}),
		Validators: mapSlice(d.Validators, func(v model.DraftValidator) corev1.ProblemDraftValidator {
			return corev1.ProblemDraftValidator{
				Name: v.Name, Language: v.Language, Source: v.Source, Files: draftFilesToContract(v.Files),
				Adapter: corev1.ProblemDraftAdapter(v.Adapter), Args: slices.Clone(v.Args), Groups: slices.Clone(v.Groups),
				Tests: mapSlice(v.Tests, func(t model.DraftValidatorTest) corev1.ProblemDraftValidatorTest {
					return corev1.ProblemDraftValidatorTest{ID: t.ID, Input: t.Input, Valid: t.Valid, Group: t.Group}
				}),
			}
		}),
		Solutions: mapSlice(d.Solutions, func(s model.DraftSolution) corev1.ProblemDraftSolution {
			return corev1.ProblemDraftSolution{
				Name: s.Name, Language: s.Language, Source: s.Source, Files: draftFilesToContract(s.Files),
				Verdicts: mapSlice(s.Verdicts, func(v string) corev1.ProblemSolutionVerdict { return corev1.ProblemSolutionVerdict(v) }),
				Points:   nilPointsToContract(s.Points),
			}
		}),
		Tests: mapSlice(d.Tests, func(t model.DraftTest) corev1.ProblemDraftTest {
			return corev1.ProblemDraftTest{
				Points: t.Points.Float64(), ID: t.ID, Ordinal: int64(t.Ordinal), GroupID: t.GroupID, Sample: t.Sample, Pretest: t.Pretest,
				Input: corev1.ProblemDraftInput{
					Mode: corev1.ProblemDraftInputMode(t.Input.Mode), ObjectID: nilUUIDToContract(t.Input.ObjectID), File: t.Input.File,
					Steps: mapSlice(t.Input.Steps, func(st model.DraftStep) corev1.ProblemDraftStep {
						return corev1.ProblemDraftStep{Generator: st.Generator, Args: slices.Clone(st.Args)}
					}),
				},
				Answer: corev1.ProblemDraftAnswer{
					Mode: corev1.ProblemDraftAnswerMode(t.Answer.Mode), ObjectID: nilUUIDToContract(t.Answer.ObjectID), Solution: nilStringToContract(t.Answer.Solution),
				},
				StatementInput: nilStringToContract(t.StatementInput), StatementOutput: nilStringToContract(t.StatementOutput),
			}
		}),
	}
	if d.TimeRule != nil {
		out.TimeRule.SetTo(corev1.ProblemTimeRule{AcceptedFactor: d.TimeRule.AcceptedFactor, TleFactor: d.TimeRule.TLEFactor, ResolutionMs: int64(d.TimeRule.ResolutionMs)})
	}
	if d.Checker != nil {
		out.Checker.SetTo(corev1.ProblemDraftChecker{
			Language: d.Checker.Language, Source: d.Checker.Source, Files: draftFilesToContract(d.Checker.Files),
			Standard: d.Checker.Standard, Adapter: corev1.ProblemDraftAdapter(d.Checker.Adapter), Args: slices.Clone(d.Checker.Args),
			Tests: mapSlice(d.Checker.Tests, func(t model.DraftCheckerTest) corev1.ProblemDraftCheckerTest {
				return corev1.ProblemDraftCheckerTest{
					ID: t.ID, Input: t.Input, Output: t.Output, Answer: t.Answer,
					Verdict: corev1.ProblemDraftCheckerTestVerdict(t.Verdict), Points: nilPointsToContract(t.Points),
				}
			}),
		})
	}
	if d.Interactor != nil {
		out.Interactor.SetTo(corev1.ProblemDraftInteractor{
			Language: d.Interactor.Language, Source: d.Interactor.Source, Files: draftFilesToContract(d.Interactor.Files),
			Adapter: corev1.ProblemDraftAdapter(d.Interactor.Adapter), Args: slices.Clone(d.Interactor.Args),
		})
	}
	return out
}

func draftFromContract(src *corev1.ProblemDraft) (*model.Draft, error) {
	maxScore, err := nilPointsFromContract(src.MaxScore)
	if err != nil {
		return nil, fmt.Errorf("max_score: %w", err)
	}
	solutions, err := mapSliceErr(src.Solutions, func(s corev1.ProblemDraftSolution) (model.DraftSolution, error) {
		pts, err := nilPointsFromContract(s.Points)
		if err != nil {
			return model.DraftSolution{}, fmt.Errorf("points: %w", err)
		}
		return model.DraftSolution{
			DraftNamedProgram: model.DraftNamedProgram{Name: s.Name, DraftProgram: model.DraftProgram{Language: s.Language, Source: s.Source, Files: draftFilesFromContract(s.Files)}},
			Verdicts:          mapSlice(s.Verdicts, func(v corev1.ProblemSolutionVerdict) string { return string(v) }),
			Points:            pts,
		}, nil
	})
	if err != nil {
		return nil, fmt.Errorf("solutions%w", err)
	}
	tests, err := mapSliceErr(src.Tests, func(t corev1.ProblemDraftTest) (model.DraftTest, error) {
		pts, err := parsePointsFloat(t.Points)
		if err != nil {
			return model.DraftTest{}, fmt.Errorf("points: %w", err)
		}
		return model.DraftTest{
			Points: pts, ID: t.ID, Ordinal: int(t.Ordinal), GroupID: t.GroupID, Sample: t.Sample, Pretest: t.Pretest,
			Input: model.DraftInput{
				Mode: string(t.Input.Mode), ObjectID: nilUUIDFromContract(t.Input.ObjectID), File: t.Input.File,
				Steps: mapSlice(t.Input.Steps, func(st corev1.ProblemDraftStep) model.DraftStep {
					return model.DraftStep{Generator: st.Generator, Args: slices.Clone(st.Args)}
				}),
			},
			Answer:          model.DraftAnswer{Mode: string(t.Answer.Mode), ObjectID: nilUUIDFromContract(t.Answer.ObjectID), Solution: nilStringFromContract(t.Answer.Solution)},
			StatementInput:  nilStringFromContract(t.StatementInput),
			StatementOutput: nilStringFromContract(t.StatementOutput),
		}, nil
	})
	if err != nil {
		return nil, fmt.Errorf("tests%w", err)
	}
	out := &model.Draft{
		ProblemID: src.ProblemID, Revision: src.Revision, Title: src.Title,
		Type: string(src.Type), Grading: string(src.Grading),
		TimeLimitMs: nilIntFromContract(src.TimeLimitMs), MemoryLimitMb: int(src.MemoryLimitMB), MaxScore: maxScore,
		DraftContent: model.DraftContent{
			Metadata:     metadataFromContract(src),
			MainSolution: nilStringFromContract(src.MainSolution), Library: draftFilesFromContract(src.Library),
			SolutionName: src.SolutionName, Testset: draftGroupFromContract(src.Testset),
			InputFile: src.InputFile, OutputFile: src.OutputFile, EitherStreams: src.EitherStreams,
			Processes: int(src.Processes), Passes: int(src.Passes),
			Graders:     mapSlice(src.Graders, func(f corev1.ProblemDraftFile) model.DraftFile { return model.DraftFile{Name: f.Name, Content: f.Content} }),
			Attachments: mapSlice(src.Attachments, func(f corev1.ProblemDraftFile) model.DraftFile { return model.DraftFile{Name: f.Name, Content: f.Content} }),
			Statements:  mapSlice(src.Statements, draftStatementFromContract),
			Assets:      mapSlice(src.Assets, func(a corev1.ProblemDraftAsset) model.DraftAsset { return model.DraftAsset{Name: a.Name, ObjectID: a.ObjectID} }),
			Generators: mapSlice(src.Generators, func(g corev1.ProblemDraftNamedProgram) model.DraftNamedProgram {
				return model.DraftNamedProgram{Name: g.Name, DraftProgram: model.DraftProgram{Language: g.Language, Source: g.Source, Files: draftFilesFromContract(g.Files)}}
			}),
			Validators: mapSlice(src.Validators, func(v corev1.ProblemDraftValidator) model.DraftValidator {
				return model.DraftValidator{
					DraftNamedProgram: model.DraftNamedProgram{Name: v.Name, DraftProgram: model.DraftProgram{Language: v.Language, Source: v.Source, Files: draftFilesFromContract(v.Files)}},
					DraftJury:         model.DraftJury{Adapter: string(v.Adapter), Args: slices.Clone(v.Args)},
					Groups:            slices.Clone(v.Groups),
					Tests: mapSlice(v.Tests, func(t corev1.ProblemDraftValidatorTest) model.DraftValidatorTest {
						return model.DraftValidatorTest{ID: t.ID, Input: t.Input, Valid: t.Valid, Group: t.Group}
					}),
				}
			}),
			Solutions: solutions,
			Tests:     tests,
		},
	}
	if tr, ok := src.TimeRule.Get(); ok {
		out.TimeRule = &spec.TimeRule{AcceptedFactor: tr.AcceptedFactor, TLEFactor: tr.TleFactor, ResolutionMs: int(tr.ResolutionMs)}
	}
	if c, ok := src.Checker.Get(); ok {
		checkerTests, err := mapSliceErr(c.Tests, func(t corev1.ProblemDraftCheckerTest) (model.DraftCheckerTest, error) {
			pts, err := nilPointsFromContract(t.Points)
			if err != nil {
				return model.DraftCheckerTest{}, fmt.Errorf("points: %w", err)
			}
			return model.DraftCheckerTest{ID: t.ID, Input: t.Input, Output: t.Output, Answer: t.Answer, Verdict: string(t.Verdict), Points: pts}, nil
		})
		if err != nil {
			return nil, fmt.Errorf("checker.tests%w", err)
		}
		out.Checker = &model.DraftChecker{
			DraftProgram: model.DraftProgram{Language: c.Language, Source: c.Source, Files: draftFilesFromContract(c.Files)},
			DraftJury:    model.DraftJury{Adapter: string(c.Adapter), Args: slices.Clone(c.Args)},
			Standard:     c.Standard, Tests: checkerTests,
		}
	}
	if inter, ok := src.Interactor.Get(); ok {
		out.Interactor = &model.DraftInteractor{
			DraftProgram: model.DraftProgram{Language: inter.Language, Source: inter.Source, Files: draftFilesFromContract(inter.Files)},
			DraftJury:    model.DraftJury{Adapter: string(inter.Adapter), Args: slices.Clone(inter.Args)},
		}
	}
	return out, nil
}

func problemBuildToContract(b model.ProblemBuildReport) (*corev1.ProblemBuild, error) {
	out := &corev1.ProblemBuild{
		ID: b.ID, ProblemID: b.ProblemID,
		State: corev1.ProblemBuildState(b.State),
		CreatedAt: b.CreatedAt, FinishedAt: corev1.NilDateTime{Null: b.FinishedAt == nil},
		Diagnostic: corev1.NilProblemBuildDiagnostic{Null: true}, Warnings: slices.Clone(b.Warnings),
		Solutions: mapSlice(b.Solutions, func(s model.SolutionResult) corev1.ProblemBuildSolution {
			return corev1.ProblemBuildSolution{
				Name: s.Name, Verdict: corev1.ProblemSolutionVerdict(s.Verdict), Test: nilIntToContract(s.Test),
				TimeMs: s.TimeMs, Points: nilPointsToContract(s.Points), Mismatch: s.Mismatch,
				Tests: mapSlice(s.Tests, func(t model.SolutionTestResult) corev1.ProblemBuildSolutionTest {
					out := corev1.ProblemBuildSolutionTest{
						Test:    int64(t.Test),
						Verdict: corev1.ProblemSolutionVerdict(t.Verdict),
						TimeMs:  t.TimeMs,
					}
					if t.Points != nil {
						out.Points.SetTo(t.Points.Float64())
					}
					if t.MemoryKb > 0 {
						out.MemoryKB.SetTo(t.MemoryKb)
					}
					if t.Message != "" {
						out.Message.SetTo(t.Message)
					}
					return out
				}),
			}
		}),
		ProgramTests: mapSlice(b.ProgramTests, func(t model.ProgramTestResult) corev1.ProblemBuildProgramTest {
			return corev1.ProblemBuildProgramTest{ID: t.ID, Verdict: t.Verdict, Points: nilPointsToContract(t.Points), Mismatch: t.Mismatch}
		}),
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
	return out, nil
}

func ratingDTO(n *int) corev1.OptInt32 {
	if n == nil {
		return corev1.OptInt32{}
	}
	return corev1.NewOptInt32(safeInt32(*n))
}
func originDTO(o *spec.Origin) corev1.OptProblemOrigin {
	if o == nil {
		return corev1.OptProblemOrigin{}
	}
	return corev1.NewOptProblemOrigin(corev1.ProblemOrigin{Name: o.Name, ID: stringToOptString(o.ID), URL: stringToOptString(o.URL)})
}
func metadataFromContract(src *corev1.ProblemDraft) spec.Metadata {
	m := spec.Metadata{Tags: src.Tags}
	if v, ok := src.Difficulty.Get(); ok {
		n := int(v)
		m.Difficulty = &n
	}
	if o, ok := src.Origin.Get(); ok {
		m.Origin = &spec.Origin{Name: o.Name, ID: o.ID.Or(""), URL: o.URL.Or("")}
	}
	return m
}
