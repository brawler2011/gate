package core

import (
	"context"

	corev1 "github.com/brawler2011/gate/backend/contracts/core/v1"
	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	"github.com/brawler2011/gate/backend/pkg"
)

func (h *CoreServer) CreateContestDraft(ctx context.Context, req *corev1.CreateContestDraftRequestModel, params corev1.CreateContestDraftParams) (*corev1.CreationResponseModel, error) {
	if req == nil {
		return nil, pkg.Wrap(pkg.ErrInvalid, nil, "missing request body")
	}

	draftCreation := &contestsmodel.ContestDraftCreation{
		ContestID: params.ContestID,
		Code:      req.Code,
	}

	draftID, err := h.Drafts.CreateDraft(ctx, draftCreation)
	if err != nil {
		return nil, err
	}

	return &corev1.CreationResponseModel{ID: draftID}, nil
}

func (h *CoreServer) ListContestDrafts(ctx context.Context, params corev1.ListContestDraftsParams) (*corev1.ListContestDraftsResponseModel, error) {
	page := params.Page.Or(1)
	pageSize := params.PageSize.Or(20)

	draftsList, err := h.Drafts.ListDrafts(ctx, contestsmodel.ContestDraftsFilter{
		ContestID: params.ContestID,
		Page:      page,
		PageSize:  pageSize,
	})
	if err != nil {
		return nil, err
	}

	return ListContestDraftsResponseDTO(draftsList), nil
}

func (h *CoreServer) DeleteContestDraft(ctx context.Context, params corev1.DeleteContestDraftParams) error {
	return h.Drafts.DeleteDraft(ctx, params.ContestID, params.DraftID)
}
