package postgres

import (
	"context"
	"encoding/json"
	"uuid"

	sqlc "github.com/brawler2011/gate/backend/internal/postgres/sqlc"
	submissionsmodel "github.com/brawler2011/gate/backend/internal/submissions/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type SubmissionsRepo struct {
	pool    *pgxpool.Pool
	queries *sqlc.Queries
}

func NewSubmissionsRepo(db *pgxpool.Pool) *SubmissionsRepo {
	return &SubmissionsRepo{
		queries: sqlc.New(db), pool: db,
	}
}

func (r *SubmissionsRepo) WithTx(tx pgx.Tx) *SubmissionsRepo {
	return &SubmissionsRepo{
		queries: sqlc.New(tx),
	}
}

func (r *SubmissionsRepo) GetSubmission(ctx context.Context, id uuid.UUID) (submissionsmodel.Submission, error) {
	row, err := r.queries.GetSubmission(ctx, id)
	if err != nil {
		return submissionsmodel.Submission{
			Revision: row.Revision}, dbError("get submission", err)
	}
	return mapGetSubmissionRow(row), nil
}

func (r *SubmissionsRepo) FindDuplicateSubmission(ctx context.Context, c *submissionsmodel.SubmissionCreation) (uuid.UUID, error) {
	id, err := r.queries.FindDuplicateSubmission(ctx, sqlc.FindDuplicateSubmissionParams{
		ContestID: c.ContestId, OwnerID: c.UserId, ProblemID: c.ProblemId, Language: c.Language, ContentHash: c.ContentHash,
	})
	return id, dbError("find duplicate submission", err)
}

func (r *SubmissionsRepo) FindSubmissionByIdempotencyKey(ctx context.Context, contestID uuid.UUID, key string) (uuid.UUID, error) {
	id, err := r.queries.FindSubmissionByIdempotencyKey(ctx, sqlc.FindSubmissionByIdempotencyKeyParams{
		ContestID:      contestID,
		IdempotencyKey: &key,
	})
	return id, dbError("find submission by idempotency key", err)
}

func (r *SubmissionsRepo) CreateSubmission(ctx context.Context, creation *submissionsmodel.SubmissionCreation) (uuid.UUID, error) {
	id, err := r.queries.CreateSubmission(ctx, sqlc.CreateSubmissionParams{
		ContestID:   creation.ContestId,
		ProblemID:   creation.ProblemId,
		OwnerID:     creation.UserId,
		Kind:        creation.Kind,
		Source:      creation.Solution,
		ContentHash: creation.Hash(),
		Language:    creation.Language,
		Penalty:     int32(creation.Penalty),
		State:       creation.State,
		BanReason:      creation.BanReason,
		Outputs:        creation.Outputs,
		CreatedAt:      creation.CreatedAt,
		IdempotencyKey: creation.IdempotencyKey,
	})
	if err != nil {
		return uuid.Nil(), dbError("create submission", err)
	}
	return id, nil
}

func (r *SubmissionsRepo) UpdateSubmission(ctx context.Context, id uuid.UUID, update *submissionsmodel.SubmissionUpdate) (submissionsmodel.SubmissionChange, error) {
	var detailsBytes []byte

	testDetails := update.TestDetails
	if testDetails == nil {
		testDetails = &submissionsmodel.SubmissionTestDetails{}
	}
	if update.TimeStat > 0 {
		testDetails.TimeStat = &update.TimeStat
	}
	if update.MemoryStat > 0 {
		testDetails.MemoryStat = &update.MemoryStat
	}
	if update.FailedTest != nil {
		testDetails.FailedTest = update.FailedTest
	}

	var err error
	detailsBytes, err = json.Marshal(testDetails)
	if err != nil {
		return submissionsmodel.SubmissionChange{}, dbError("marshal test details", err)
	}

	var subtaskScores []int64
	if len(testDetails.Subtasks) > 0 {
		subtaskScores = make([]int64, len(testDetails.Subtasks))
		for i, score := range testDetails.Subtasks {
			subtaskScores[i] = int64(score)
		}
	}

	params := sqlc.UpdateSubmissionParams{
		State:         update.State,
		Score:         update.Score,
		TestDetails:   detailsBytes,
		SubtaskScores: subtaskScores,
		Pretests:      update.Pretests,
		ID:            id,
	}
	change, err := r.queries.UpdateSubmission(ctx, params)
	if err != nil {
		return submissionsmodel.SubmissionChange{}, dbError("update submission", err)
	}
	return submissionsmodel.SubmissionChange{Revision: change.Revision, PreviousState: change.PreviousState}, nil
}

func (r *SubmissionsRepo) BlockSubmission(ctx context.Context, id uuid.UUID, reason *string) error {
	err := r.queries.BlockSubmission(ctx, sqlc.BlockSubmissionParams{
		ID:        id,
		BanReason: reason,
	})
	if err != nil {
		return dbError("block submission", err)
	}
	return nil
}

func (r *SubmissionsRepo) BlockUserProblemSubmissions(ctx context.Context, contestID, userID, problemID uuid.UUID, reason *string) ([]submissionsmodel.SubmissionReset, error) {
	rows, err := r.queries.BlockUserProblemSubmissions(ctx, sqlc.BlockUserProblemSubmissionsParams{
		ContestID: contestID, OwnerID: userID, ProblemID: problemID, BanReason: reason,
	})
	if err != nil {
		return nil, dbError("block user problem submissions", err)
	}
	result := make([]submissionsmodel.SubmissionReset, len(rows))
	for i, row := range rows {
		result[i] = submissionsmodel.SubmissionReset{ID: row.ID, PreviousState: row.PreviousState}
	}
	return result, nil
}

func (r *SubmissionsRepo) ListSubmissions(ctx context.Context, filter submissionsmodel.SubmissionsFilter) ([]submissionsmodel.Submission, int32, error) {
	if r.pool != nil {
		type page struct {
			rows  []submissionsmodel.Submission
			count int32
		}
		res, err := readSnapshot(ctx, r.pool, func(q *sqlc.Queries) (page, error) {
			rows, count, err := listSubmissions(ctx, q, filter)
			return page{rows: rows, count: count}, err
		})
		return res.rows, res.count, err
	}
	return listSubmissions(ctx, r.queries, filter)
}

func listSubmissions(ctx context.Context, q *sqlc.Queries, filter submissionsmodel.SubmissionsFilter) ([]submissionsmodel.Submission, int32, error) {
	var sortOrder *string
	if filter.Order != nil {
		val := string(*filter.Order)
		sortOrder = &val
	}

	totalCount, err := q.CountSubmissions(ctx, sqlc.CountSubmissionsParams{
		ContestID: filter.ContestId,
		OwnerID:   filter.UserId,
		ProblemID: filter.ProblemId,
		Language:  filter.Language,
		State:     statePtrToInt32Ptr(filter.State),
	})
	if err != nil {
		return nil, 0, dbError("list submissions", err)
	}

	rows, err := q.ListSubmissions(ctx, sqlc.ListSubmissionsParams{
		Limit:     int32(filter.PageSize),
		Offset:    Offset(filter.Page, filter.PageSize),
		ContestID: filter.ContestId,
		OwnerID:   filter.UserId,
		ProblemID: filter.ProblemId,
		Language:  filter.Language,
		State:     statePtrToInt32Ptr(filter.State),
		SortOrder: sortOrder,
	})
	if err != nil {
		return nil, 0, dbError("list submissions", err)
	}

	submissions := make([]submissionsmodel.Submission, len(rows))
	for i, row := range rows {
		submissions[i] = mapListSubmissionsRow(row)
	}

	return submissions, safeInt32(totalCount), nil
}

func statePtrToInt32Ptr(s *submissionsmodel.State) *int32 {
	if s == nil {
		return nil
	}
	val := int32(*s)
	return &val
}

func mapGetSubmissionRow(row sqlc.GetSubmissionRow) submissionsmodel.Submission {
	createdBy := row.OwnerID

	problemID := row.ProblemID

	contestID := row.ContestID

	var position *int32
	if row.ProblemOrdinal != nil {
		position = row.ProblemOrdinal
	}

	var username string
	if row.Username != nil {
		username = *row.Username
	}

	var problemTitle string
	if row.ProblemTitle != nil {
		problemTitle = *row.ProblemTitle
	}

	var contestTitle string
	var contestLogin string
	if row.ContestTitle != nil {
		contestTitle = *row.ContestTitle
	} else if row.ContestLogin != nil {
		contestTitle = *row.ContestLogin
	}
	if row.ContestLogin != nil {
		contestLogin = *row.ContestLogin
	}

	var testDetails *submissionsmodel.SubmissionTestDetails
	if len(row.TestDetails) > 0 {
		var td submissionsmodel.SubmissionTestDetails
		if err := json.Unmarshal(row.TestDetails, &td); err == nil {
			testDetails = &td
		}
	}

	var failedTest *int32
	if row.FailedTest > 0 {
		ft := row.FailedTest
		failedTest = &ft
	}

	return submissionsmodel.Submission{
		Revision:          row.Revision,
		ID:                row.ID,
		Kind:              row.Kind,
		CreatedBy:         createdBy,
		Username:          username,
		Submission:        row.Source,
		State:             row.State,
		Score:             row.Score,
		Penalty:           row.Penalty,
		TimeStat:          row.TimeStat,
		MemoryStat:        row.MemoryStat,
		Language:          row.Language,
		FailedTest:        failedTest,
		TestDetails:       testDetails,
		BanReason:         row.BanReason,
		ProblemID:         problemID,
		ProblemTitle:      problemTitle,
		Position:          position,
		ContestID:         contestID,
		ContestLogin:      contestLogin,
		ContestTitle:      contestTitle,
		OrganizationLogin: row.OrganizationLogin,
		UpdatedAt:         row.UpdatedAt,
		CreatedAt:         row.CreatedAt,
		Pretests:          row.Pretests,
		Outputs:           row.Outputs,
	}
}

func mapListSubmissionsRow(row sqlc.ListSubmissionsRow) submissionsmodel.Submission {
	createdBy := row.OwnerID

	problemID := row.ProblemID

	contestID := row.ContestID

	var position *int32
	if row.ProblemOrdinal != nil {
		position = row.ProblemOrdinal
	}

	var username string
	if row.Username != nil {
		username = *row.Username
	}

	var problemTitle string
	if row.ProblemTitle != nil {
		problemTitle = *row.ProblemTitle
	}

	var contestTitle string
	var contestLogin string
	if row.ContestTitle != nil {
		contestTitle = *row.ContestTitle
	} else if row.ContestLogin != nil {
		contestTitle = *row.ContestLogin
	}
	if row.ContestLogin != nil {
		contestLogin = *row.ContestLogin
	}

	var failedTest *int32
	if row.FailedTest > 0 {
		ft := row.FailedTest
		failedTest = &ft
	}

	return submissionsmodel.Submission{
		Revision:           row.Revision,
		ID:                 row.ID,
		Kind:               row.Kind,
		CreatedBy:          createdBy,
		Username:           username,
		Submission:         "",
		State:              row.State,
		Score:              row.Score,
		Penalty:            row.Penalty,
		TimeStat:           row.TimeStat,
		MemoryStat:         row.MemoryStat,
		Language:           row.Language,
		FailedTest:         failedTest,
		FailedTestFeedback: row.FailedTestFeedback,
		BanReason:          row.BanReason,
		ProblemID:          problemID,
		ProblemTitle:       problemTitle,
		Position:           position,
		ContestID:          contestID,
		ContestLogin:       contestLogin,
		ContestTitle:       contestTitle,
		OrganizationLogin:  row.OrganizationLogin,
		UpdatedAt:          row.UpdatedAt,
		CreatedAt:          row.CreatedAt,
		Pretests:           row.Pretests,
	}
}

// ResetFinishedPretests resets contest submissions judged on pretests once their contest has ended.
func (r *SubmissionsRepo) ResetFinishedPretests(ctx context.Context) ([]submissionsmodel.SubmissionReset, error) {
	rows, err := r.queries.ResetFinishedPretests(ctx)
	if err != nil {
		return nil, dbError("reset finished pretests", err)
	}
	result := make([]submissionsmodel.SubmissionReset, len(rows))
	for i, row := range rows {
		result[i] = submissionsmodel.SubmissionReset{ID: row.ID, PreviousState: row.PreviousState}
	}
	return result, nil
}

func (r *SubmissionsRepo) ResetSubmissionsState(ctx context.Context, filter submissionsmodel.RejudgeFilter) ([]submissionsmodel.SubmissionReset, error) {
	rows, err := r.queries.ResetSubmissionsState(ctx, sqlc.ResetSubmissionsStateParams{
		ContestID: filter.ContestID, ProblemID: filter.ProblemID, SubmissionID: filter.SubmissionID, OwnerID: filter.UserID,
	})
	if err != nil {
		return nil, dbError("reset submissions state", err)
	}
	result := make([]submissionsmodel.SubmissionReset, len(rows))
	for i, row := range rows {
		result[i] = submissionsmodel.SubmissionReset{ID: row.ID, PreviousState: row.PreviousState}
	}
	return result, nil
}
