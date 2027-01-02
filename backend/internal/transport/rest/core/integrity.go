package core

import (
	"context"
	"fmt"
	"uuid"

	corev1 "github.com/brawler2011/gate/backend/contracts/core/v1"
	"github.com/brawler2011/gate/backend/internal/integrity"
)

type IntegrityUC interface {
	GetSettings(context.Context, uuid.UUID) (integrity.Settings, error)
	UpdateSettings(context.Context, uuid.UUID, integrity.Settings) error
	ListReferences(context.Context, uuid.UUID) ([]integrity.Reference, error)
	CreateReference(context.Context, uuid.UUID, integrity.ReferenceInput) (integrity.Reference, error)
	DeleteReference(context.Context, uuid.UUID, uuid.UUID) error
	ListRuns(context.Context, uuid.UUID) ([]integrity.Run, error)
	StartRun(context.Context, uuid.UUID) (integrity.Run, error)
	GetRun(context.Context, uuid.UUID, uuid.UUID) (integrity.RunDetail, error)
}

// ValidateIntegrityReport rejects sidecar responses the API could not serve after completion.
func ValidateIntegrityReport(raw []byte) error {
	var report corev1.IntegrityReport
	if err := report.UnmarshalJSON(raw); err != nil {
		return fmt.Errorf("decode report: %w", err)
	}
	return report.Validate()
}

func (h *CoreServer) GetIntegritySettings(ctx context.Context, p corev1.GetIntegritySettingsParams) (*corev1.IntegritySettings, error) {
	settings, err := h.Integrity.GetSettings(ctx, p.ContestID)
	if err != nil {
		return nil, err
	}
	return &corev1.IntegritySettings{ContestFormat: corev1.IntegrityContestFormat(settings.ContestFormat), PriorityMinScore: settings.PriorityMinScore, PriorityMinSolved: settings.PriorityMinSolved}, nil
}

func (h *CoreServer) UpdateIntegritySettings(ctx context.Context, req *corev1.IntegritySettings, p corev1.UpdateIntegritySettingsParams) (*corev1.IntegritySettings, error) {
	settings := integrity.Settings{ContestFormat: string(req.ContestFormat), PriorityMinScore: req.PriorityMinScore, PriorityMinSolved: req.PriorityMinSolved}
	if err := h.Integrity.UpdateSettings(ctx, p.ContestID, settings); err != nil {
		return nil, err
	}
	return req, nil
}

func integrityReferenceDTO(r integrity.Reference) corev1.IntegrityReference {
	return corev1.IntegrityReference{ID: r.ID, ProblemID: r.ProblemID, Label: r.Label, SourceKind: corev1.IntegrityReferenceKind(r.SourceKind),
		Language: r.Language, Code: r.Code, CreatedBy: uuidPtrToOptUUID(r.CreatedBy), CreatedAt: r.CreatedAt}
}

func (h *CoreServer) ListIntegrityReferences(ctx context.Context, p corev1.ListIntegrityReferencesParams) (*corev1.IntegrityReferences, error) {
	refs, err := h.Integrity.ListReferences(ctx, p.ContestID)
	if err != nil {
		return nil, err
	}
	out := &corev1.IntegrityReferences{References: make([]corev1.IntegrityReference, len(refs))}
	for i, r := range refs {
		out.References[i] = integrityReferenceDTO(r)
	}
	return out, nil
}

func (h *CoreServer) CreateIntegrityReference(ctx context.Context, req *corev1.CreateIntegrityReferenceRequest, p corev1.CreateIntegrityReferenceParams) (*corev1.IntegrityReference, error) {
	ref, err := h.Integrity.CreateReference(ctx, p.ContestID, integrity.ReferenceInput{ProblemID: req.ProblemID, Label: req.Label, SourceKind: string(req.SourceKind), Language: req.Language, Code: req.Code})
	if err != nil {
		return nil, err
	}
	out := integrityReferenceDTO(ref)
	return &out, nil
}

func (h *CoreServer) DeleteIntegrityReference(ctx context.Context, p corev1.DeleteIntegrityReferenceParams) error {
	return h.Integrity.DeleteReference(ctx, p.ContestID, p.ReferenceID)
}

func integrityRunDTO(r integrity.Run) (corev1.IntegrityRun, error) {
	out := corev1.IntegrityRun{ID: r.ID, ContestID: r.ContestID, Status: corev1.IntegrityRunStatus(r.Status),
		ContestFormat: corev1.IntegrityContestFormat(r.ContestFormat), PriorityMinScore: r.PriorityMinScore, PriorityMinSolved: r.PriorityMinSolved,
		ErrorMessage: stringPtrToOptString(r.ErrorMessage), CreatedBy: uuidPtrToOptUUID(r.CreatedBy), CreatedAt: r.CreatedAt,
		StartedAt: timePtrToOptDateTime(r.StartedAt), FinishedAt: timePtrToOptDateTime(r.FinishedAt)}
	if err := out.Summary.UnmarshalJSON(r.Summary); err != nil {
		return corev1.IntegrityRun{}, fmt.Errorf("read integrity summary: %w", err)
	}
	return out, nil
}

func (h *CoreServer) ListIntegrityRuns(ctx context.Context, p corev1.ListIntegrityRunsParams) (*corev1.IntegrityRuns, error) {
	runs, err := h.Integrity.ListRuns(ctx, p.ContestID)
	if err != nil {
		return nil, err
	}
	out := &corev1.IntegrityRuns{Runs: make([]corev1.IntegrityRun, len(runs))}
	for i, r := range runs {
		out.Runs[i], err = integrityRunDTO(r)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (h *CoreServer) StartIntegrityRun(ctx context.Context, p corev1.StartIntegrityRunParams) (*corev1.IntegrityRun, error) {
	run, err := h.Integrity.StartRun(ctx, p.ContestID)
	if err != nil {
		return nil, err
	}
	out, err := integrityRunDTO(run)
	return &out, err
}

func (h *CoreServer) GetIntegrityRun(ctx context.Context, p corev1.GetIntegrityRunParams) (*corev1.IntegrityRunDetail, error) {
	detail, err := h.Integrity.GetRun(ctx, p.ContestID, p.RunID)
	if err != nil {
		return nil, err
	}
	run, err := integrityRunDTO(detail.Run)
	if err != nil {
		return nil, err
	}
	out := &corev1.IntegrityRunDetail{Run: run, Submissions: make(corev1.IntegrityRunDetailSubmissions, len(detail.Submissions)),
		References: make(corev1.IntegrityRunDetailReferences, len(detail.References))}
	if raw := detail.Run.Report; len(raw) > 0 {
		if err := out.Report.UnmarshalJSON(raw); err != nil {
			return nil, fmt.Errorf("read integrity report: %w", err)
		}
	}
	for id, s := range detail.Submissions {
		out.Submissions[id.String()] = corev1.IntegritySubmission{ID: id, UserID: s.UserID, ProblemID: s.ProblemID, Language: s.Language,
			Verdict: s.Verdict, Score: s.Score, SubmittedAt: s.SubmittedAt, Code: s.Code, Blocked: s.Blocked}
	}
	for id, r := range detail.References {
		out.References[id.String()] = integrityReferenceDTO(r)
	}
	return out, nil
}
