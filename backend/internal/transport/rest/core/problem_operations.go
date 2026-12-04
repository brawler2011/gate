package core

import (
	"context"
	"io"

	corev1 "github.com/brawler2011/gate/backend/contracts/core/v1"
	paging "github.com/brawler2011/gate/backend/internal/page"
	problemsmodel "github.com/brawler2011/gate/backend/internal/problems/model"
	"github.com/brawler2011/gate/backend/internal/transport/middleware"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/google/uuid"
)

type PackagesReader interface {
	ListPackages(ctx context.Context, problemID uuid.UUID, request paging.Request) (*paging.List[problemsmodel.ProblemPackage], error)
	DownloadPackage(ctx context.Context, problemID, packageID uuid.UUID) (io.ReadCloser, error)
	Statement(ctx context.Context, problemID uuid.UUID) (problemsmodel.ProblemPackage, problemsmodel.StatementContent, bool, error)
	OpenStatementImage(ctx context.Context, problemID uuid.UUID, sha256 string) (io.ReadCloser, string, error)
	OpenStatementPDF(ctx context.Context, problemID uuid.UUID, language string) (io.ReadCloser, error)
	OpenFiles(ctx context.Context, problemID uuid.UUID) (io.ReadCloser, error)
}

func (h *CoreServer) DownloadProblemFiles(ctx context.Context, params corev1.DownloadProblemFilesParams) (corev1.DownloadProblemFilesOK, error) {
	file, err := h.Packages.OpenFiles(ctx, params.ID)
	if err != nil {
		return corev1.DownloadProblemFilesOK{}, err
	}
	return corev1.DownloadProblemFilesOK{Data: file}, nil
}

func (h *CoreServer) DownloadProblemStatementPdf(ctx context.Context, params corev1.DownloadProblemStatementPdfParams) (corev1.DownloadProblemStatementPdfOK, error) {
	file, err := h.Packages.OpenStatementPDF(ctx, params.ID, params.Lang.Or(""))
	if err != nil {
		return corev1.DownloadProblemStatementPdfOK{}, err
	}
	return corev1.DownloadProblemStatementPdfOK{Data: file}, nil
}

func (h *CoreServer) GetProblemAsset(ctx context.Context, params corev1.GetProblemAssetParams) (*corev1.GetProblemAssetOKHeaders, error) {
	file, contentType, err := h.Packages.OpenStatementImage(ctx, params.ID, params.SHA256)
	if err != nil {
		return nil, err
	}
	return &corev1.GetProblemAssetOKHeaders{
		CacheControl:          corev1.NewOptString("private, max-age=31536000, immutable"),
		ETag:                  corev1.NewOptString(`"` + params.SHA256 + `"`),
		ContentSecurityPolicy: corev1.NewOptString(statementAssetPolicy),
		ContentType:           contentType,
		Response:              corev1.GetProblemAssetOK{Data: file},
	}, nil
}

func (h *CoreServer) StartProblemImport(ctx context.Context, req *corev1.StartProblemImportReq, params corev1.StartProblemImportParams) (*corev1.ProblemImport, error) {
	if req == nil || req.Package.File == nil {
		return nil, pkg.Wrap(pkg.ErrInvalid, nil, "expected 'package' field")
	}
	imp, err := h.ProblemDrafts.StartImport(ctx, params.OrganizationID.Or(uuid.Nil), req.Title.Or(""), req.Package.Name, req.Package.File)
	if err != nil {
		return nil, err
	}
	return problemImport(ctx, imp), nil
}

func (h *CoreServer) GetProblemImport(ctx context.Context, params corev1.GetProblemImportParams) (*corev1.ProblemImport, error) {
	imp, err := h.ProblemDrafts.GetImport(ctx, params.ID)
	if err != nil {
		return nil, err
	}
	return problemImport(ctx, imp), nil
}

func problemImport(ctx context.Context, imp problemsmodel.ProblemImport) *corev1.ProblemImport {
	res := &corev1.ProblemImport{ID: imp.ID, OrganizationID: imp.OrganizationID, ArchiveName: imp.ArchiveName, Status: corev1.ProblemImportStatus(imp.Status),
		Stages: make([]corev1.ProblemImportStage, len(imp.Stages)), Problems: make([]corev1.ProblemImportProblemsItem, len(imp.Problems)), CreatedAt: imp.CreatedAt}
	if imp.FinishedAt != nil {
		res.FinishedAt = corev1.NewOptDateTime(*imp.FinishedAt)
	}
	for i, s := range imp.Stages {
		stage := corev1.ProblemImportStage{Name: corev1.ProblemImportStageName(s.Name), Counters: make([]corev1.ProblemImportStageCountersItem, len(s.Counters))}
		if s.StartedAt != nil {
			stage.StartedAt = corev1.NewOptDateTime(*s.StartedAt)
		}
		if s.FinishedAt != nil {
			stage.FinishedAt = corev1.NewOptDateTime(*s.FinishedAt)
		}
		for j, c := range s.Counters {
			stage.Counters[j] = corev1.ProblemImportStageCountersItem{Name: corev1.ProblemImportStageCountersItemName(c.Name), Done: c.Done, Total: c.Total}
		}
		res.Stages[i] = stage
	}
	for i, p := range imp.Problems {
		res.Problems[i] = corev1.ProblemImportProblemsItem{ID: p.ID, Title: p.Title}
	}
	if e := imp.Error; e != nil {
		problem := middleware.ProblemBody(ctx, &pkg.Error{Code: pkg.Code(e.Code), Message: e.Detail, Params: e.Params})
		problem.RequestID = ""
		res.Error = corev1.NewOptProblem(problem)
	}
	return res
}

func (h *CoreServer) ListProblemPackages(ctx context.Context, params corev1.ListProblemPackagesParams) (*corev1.ListProblemPackagesOK, error) {
	packages, err := h.Packages.ListPackages(ctx, params.ID, paging.Request{Page: params.Page.Or(1), PageSize: params.PageSize.Or(50)})
	if err != nil {
		return nil, err
	}
	items := make([]corev1.ProblemPackage, len(packages.Items))
	for i, p := range packages.Items {
		items[i] = corev1.ProblemPackage{ID: p.ID, ProblemID: p.ProblemID, BuildID: p.BuildID, Revision: p.Revision, PackageHash: p.PackageHash, CreatedAt: p.CreatedAt, TimeLimitMs: p.TimeLimitMs}
	}
	return &corev1.ListProblemPackagesOK{Packages: items, Pagination: PaginationDTO(packages.Pagination)}, nil
}

func (h *CoreServer) DownloadProblemPackage(ctx context.Context, params corev1.DownloadProblemPackageParams) (corev1.DownloadProblemPackageOK, error) {
	reader, err := h.Packages.DownloadPackage(ctx, params.ID, params.PackageId)
	if err != nil {
		return corev1.DownloadProblemPackageOK{}, err
	}
	return corev1.DownloadProblemPackageOK{Data: reader}, nil
}
