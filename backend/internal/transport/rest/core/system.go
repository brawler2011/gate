package core

import (
	"context"

	corev1 "github.com/brawler2011/gate/backend/contracts/core/v1"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	judgingmodel "github.com/brawler2011/gate/backend/internal/judging/model"
	"github.com/brawler2011/gate/backend/pkg/statement"
	"github.com/brawler2011/gate/backend/pkg/syslib"
)

func (h *CoreServer) GetAdminStatus(ctx context.Context) (*corev1.AdminStatusResponse, error) {
	if err := accessmodel.RequireAdmin(ctx); err != nil {
		return nil, err
	}
	status, err := h.SystemStatus.SystemStatus(ctx)
	if err != nil {
		return nil, err
	}
	workers := make([]corev1.WorkerStatus, 0, len(status.Workers))
	for _, w := range status.Workers {
		reasons := w.Reasons
		if reasons == nil {
			reasons = []string{}
		}
		workers = append(workers, corev1.WorkerStatus{
			ID:               w.ID,
			Hostname:         w.Hostname,
			Mode:             corev1.WorkerStatusMode(w.Mode),
			Ready:            w.Ready,
			Reasons:          reasons,
			JudgeImageDigest: w.JudgeImageDigest,
			Concurrency:      w.Concurrency,
			StartedAt:        w.StartedAt,
			LastSeenAt:       w.LastSeenAt,
		})
	}
	return &corev1.AdminStatusResponse{
		Ready:      status.Ready,
		Workers:    workers,
		JudgeQueue: mapQueueStatus(status.JudgeQueue),
		BuildQueue: mapQueueStatus(status.BuildQueue),
	}, nil
}

func mapQueueStatus(q judgingmodel.QueueStatus) corev1.QueueStatus {
	out := corev1.QueueStatus{
		Pending: q.Pending,
		Running: q.Running,
	}
	if q.OldestPendingSeconds != nil {
		out.OldestPendingSeconds = corev1.NewOptFloat64(*q.OldestPendingSeconds)
	}
	return out
}

func (h *CoreServer) GetLanguages(ctx context.Context) (*corev1.SupportedLanguagesResponse, error) {
	items := make([]corev1.SupportedLanguage, 0, len(h.languages.Order))
	for _, id := range h.languages.Order {
		l := h.languages.Langs[id]
		items = append(items, corev1.SupportedLanguage{ID: id, Name: l.Name, Extensions: l.Extensions, Syntax: l.Syntax})
	}
	return &corev1.SupportedLanguagesResponse{Languages: items}, nil
}

func (h *CoreServer) GetStatementLanguages(ctx context.Context) (*corev1.StatementLanguagesResponse, error) {
	return &corev1.StatementLanguagesResponse{Languages: statement.Languages}, nil
}

func (h *CoreServer) GetSystemLibrary(ctx context.Context) (*corev1.SystemLibrary, error) {
	files := []corev1.SystemLibraryFile{}
	for _, f := range syslib.Files() {
		files = append(files, corev1.SystemLibraryFile{Name: f.Name, Extensions: f.Extensions, Version: f.Version, Commit: f.Commit, Content: f.Content})
	}
	checkers := []corev1.SystemChecker{}
	for _, c := range syslib.Checkers() {
		checkers = append(checkers, corev1.SystemChecker{Name: c.Name, Description: c.Description, Content: c.Content})
	}
	return &corev1.SystemLibrary{Files: files, Checkers: checkers}, nil
}
