package postgres

import (
	"context"
	"errors"
	"uuid"

	paging "github.com/brawler2011/gate/backend/internal/page"

	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	sqlc "github.com/brawler2011/gate/backend/internal/postgres/sqlc"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ClarificationsRepo struct {
	queries *sqlc.Queries
}

func NewClarificationsRepo(pool *pgxpool.Pool) *ClarificationsRepo {
	return &ClarificationsRepo{
		queries: sqlc.New(pool),
	}
}

func (r *ClarificationsRepo) CreateClarification(ctx context.Context, userID uuid.UUID, input *contestsmodel.CreateContestClarificationInput) (*contestsmodel.ContestClarification, error) {
	id := uuid.New()
	row, err := r.queries.CreateContestClarification(ctx, sqlc.CreateContestClarificationParams{
		ID:        id,
		ContestID: input.ContestID,
		ProblemID: input.ProblemID,
		UserID:    userID,
		Question:  input.Question,
	})
	if err != nil {
		return nil, dbError("create contest clarification in db", err)
	}

	return r.GetClarificationByID(ctx, row.ID)
}

func (r *ClarificationsRepo) GetClarificationByID(ctx context.Context, id uuid.UUID) (*contestsmodel.ContestClarification, error) {
	row, err := r.queries.GetContestClarificationByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, pkg.ErrNotFound
		}
		return nil, dbError("get contest clarification by id", err)
	}

	return &contestsmodel.ContestClarification{
		ID:                 row.ID,
		ContestID:          row.ContestID,
		ProblemID:          row.ProblemID,
		ProblemTitle:       row.ProblemTitle,
		ProblemLetter:      optionalProblemLetter(row.ProblemOrdinal),
		UserID:             row.UserID,
		DisplayName:        row.DisplayName,
		Username:           row.Username,
		Question:           row.Question,
		Answer:             row.Answer,
		AnsweredBy:         row.AnsweredBy,
		AnsweredByUsername: row.AnsweredByUsername,
		Status:             contestsmodel.ClarificationStatus(row.Status),
		CreatedAt:          row.CreatedAt,
		AnsweredAt:         row.AnsweredAt,
		UpdatedAt:          row.UpdatedAt,
	}, nil
}

func (r *ClarificationsRepo) ListClarificationsForUser(ctx context.Context, contestID, userID uuid.UUID, page, pageSize int32) (*contestsmodel.ContestClarificationsList, error) {
	offset := Offset(page, pageSize)

	rows, err := r.queries.ListContestClarificationsForUser(ctx, sqlc.ListContestClarificationsForUserParams{
		ContestID: contestID,
		UserID:    userID,
		Limit:     pageSize,
		Offset:    offset,
	})
	if err != nil {
		return nil, dbError("list contest clarifications for user", err)
	}

	total, err := r.queries.CountContestClarificationsForUser(ctx, sqlc.CountContestClarificationsForUserParams{
		ContestID: contestID,
		UserID:    userID,
	})
	if err != nil {
		return nil, dbError("count contest clarifications for user", err)
	}

	clarifications := make([]contestsmodel.ContestClarification, len(rows))
	for i, row := range rows {
		clarifications[i] = contestsmodel.ContestClarification{
			ID:                 row.ID,
			ContestID:          row.ContestID,
			ProblemID:          row.ProblemID,
			ProblemTitle:       row.ProblemTitle,
			ProblemLetter:      optionalProblemLetter(row.ProblemOrdinal),
			UserID:             row.UserID,
			DisplayName:        row.DisplayName,
			Username:           row.Username,
			Question:           row.Question,
			Answer:             row.Answer,
			AnsweredBy:         row.AnsweredBy,
			AnsweredByUsername: row.AnsweredByUsername,
			Status:             contestsmodel.ClarificationStatus(row.Status),
			CreatedAt:          row.CreatedAt,
			AnsweredAt:         row.AnsweredAt,
			UpdatedAt:          row.UpdatedAt,
		}
	}

	return &contestsmodel.ContestClarificationsList{
		Clarifications: clarifications,
		Pagination:     paging.NewPagination(page, pageSize, safeInt32(total)),
	}, nil
}

func (r *ClarificationsRepo) ListClarificationsForModerator(ctx context.Context, contestID uuid.UUID, filter *contestsmodel.ContestClarificationsFilter) (*contestsmodel.ContestClarificationsList, error) {
	page, pageSize := filter.Page, filter.PageSize
	offset := Offset(page, pageSize)
	problemID := filter.ProblemID
	var status *string
	if filter.Status != nil && *filter.Status != "" {
		status = filter.Status
	}

	rows, err := r.queries.ListContestClarificationsForModerator(ctx, sqlc.ListContestClarificationsForModeratorParams{
		ContestID: contestID,
		ProblemID: problemID,
		Status:    status,
		Limit:     pageSize,
		Offset:    offset,
	})
	if err != nil {
		return nil, dbError("list contest clarifications for moderator", err)
	}

	total, err := r.queries.CountContestClarificationsForModerator(ctx, sqlc.CountContestClarificationsForModeratorParams{
		ContestID: contestID,
		ProblemID: problemID,
		Status:    status,
	})
	if err != nil {
		return nil, dbError("count contest clarifications for moderator", err)
	}

	clarifications := make([]contestsmodel.ContestClarification, len(rows))
	for i, row := range rows {
		clarifications[i] = contestsmodel.ContestClarification{
			ID:                 row.ID,
			ContestID:          row.ContestID,
			ProblemID:          row.ProblemID,
			ProblemTitle:       row.ProblemTitle,
			ProblemLetter:      optionalProblemLetter(row.ProblemOrdinal),
			UserID:             row.UserID,
			DisplayName:        row.DisplayName,
			Username:           row.Username,
			Question:           row.Question,
			Answer:             row.Answer,
			AnsweredBy:         row.AnsweredBy,
			AnsweredByUsername: row.AnsweredByUsername,
			Status:             contestsmodel.ClarificationStatus(row.Status),
			CreatedAt:          row.CreatedAt,
			AnsweredAt:         row.AnsweredAt,
			UpdatedAt:          row.UpdatedAt,
		}
	}

	return &contestsmodel.ContestClarificationsList{
		Clarifications: clarifications,
		Pagination:     paging.NewPagination(page, pageSize, safeInt32(total)),
	}, nil
}

func (r *ClarificationsRepo) AnswerClarification(ctx context.Context, id, contestID, answeredBy uuid.UUID, answer string) (*contestsmodel.ContestClarification, error) {
	var ansPtr *string
	if answer != "" {
		ansPtr = &answer
	}
	ansByPtr, _ := auditActor(ctx, answeredBy)

	_, err := r.queries.AnswerContestClarification(ctx, sqlc.AnswerContestClarificationParams{
		Answer:     ansPtr,
		AnsweredBy: ansByPtr,
		ID:         id,
		ContestID:  contestID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, pkg.ErrNotFound
		}
		return nil, dbError("answer contest clarification", err)
	}

	return r.GetClarificationByID(ctx, id)
}
