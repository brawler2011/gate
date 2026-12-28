package core

import (
	"fmt"
	"log/slog"
	"net/http"

	corev1 "github.com/brawler2011/gate/backend/contracts/core/v1"
	"github.com/brawler2011/gate/backend/internal/ratelimit"
	"github.com/brawler2011/gate/backend/internal/transport/middleware"
	"github.com/brawler2011/gate/backend/pkg/outputs"
)

const (
	MaxMediaFileSize        = 50 << 20
	DefaultRequestBodyLimit = 1 << 20
	// Multipart framing and metadata have a separate, bounded allowance.
	multipartOverheadLimit = 1 << 20
)

func NewHTTPHandler(handler corev1.Handler, logger *slog.Logger, limiter *ratelimit.Limiter, draftBytes, objectBytes int64) (http.Handler, error) {
	limits := map[corev1.OperationName]int64{
		corev1.UploadAvatarOperation:            MaxMediaFileSize + multipartOverheadLimit,
		corev1.CreatePostOperation:              MaxMediaFileSize + multipartOverheadLimit,
		corev1.PatchPostByIdOperation:           MaxMediaFileSize + multipartOverheadLimit,
		corev1.CreateOutputsSubmissionOperation: outputs.MaxBytes + multipartOverheadLimit,
		corev1.SaveProblemDraftOperation:        draftBytes,
		corev1.ImportProblemDraftOperation:      objectBytes + multipartOverheadLimit,
		corev1.StartProblemImportOperation:      objectBytes + multipartOverheadLimit,
		corev1.UploadProblemDraftOperation:      2*objectBytes + multipartOverheadLimit,
	}
	onError := middleware.ResponseErrorHandler(logger)
	server, err := corev1.NewServer(handler, middleware.NewSecurityHandler(DefaultRequestBodyLimit, limits, limiter),
		corev1.WithMaxMultipartMemory(64*1024),
		corev1.WithMiddleware(middleware.RecordRoute),
		corev1.WithErrorHandler(onError),
		corev1.WithNotFound(middleware.NotFound),
	)
	if err != nil {
		return nil, fmt.Errorf("create core server: %w", err)
	}
	return server, nil
}
