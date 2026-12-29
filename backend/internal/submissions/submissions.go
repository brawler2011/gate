package submissions

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"uuid"

	"github.com/brawler2011/gate/backend/pkg/outputs"

	"github.com/brawler2011/gate/backend/internal/access"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"

	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	eventdata "github.com/brawler2011/gate/backend/internal/events"
	submissionsmodel "github.com/brawler2011/gate/backend/internal/submissions/model"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/brawler2011/gate/backend/pkg/logging"
)

type SubmissionsUseCase struct {
	submissionsRepo SubmissionsRepo
	problems        ContestProblemReader
	transactor      SubmissionTransactions
	access          access.Loader
	outputs         OutputsStore
}

// OutputsStore keeps the outputs archives of output-only submissions.
type OutputsStore struct {
	Store interface {
		UploadFile(ctx context.Context, bucket, key string, reader io.ReadSeeker, contentType string) error
		DownloadFile(ctx context.Context, bucket, key string, ifNoneMatch *string) (io.ReadCloser, string, error)
	}
	Bucket string
}

func NewSubmissionsUseCase(submissionsRepo SubmissionsRepo, problems ContestProblemReader, transactor SubmissionTransactions, loader access.Loader, outputs OutputsStore) *SubmissionsUseCase {
	return &SubmissionsUseCase{submissionsRepo: submissionsRepo, problems: problems, transactor: transactor, access: loader, outputs: outputs}
}

// OpenOutputs opens an output-only submission's outputs archive where its source would be visible.
func (uc *SubmissionsUseCase) OpenOutputs(ctx context.Context, id uuid.UUID) (io.ReadCloser, error) {
	sub, err := uc.GetSubmission(ctx, id)
	if err != nil {
		return nil, err
	}
	if sub.SourceHidden {
		return nil, pkg.ErrForbidden
	}
	if sub.Outputs == nil {
		return nil, pkg.ErrNotFound
	}
	r, _, err := uc.outputs.Store.DownloadFile(ctx, uc.outputs.Bucket, outputs.Key(*sub.Outputs), nil)
	return r, err //nolint:wrapcheck // storage errors carry their kind
}

// CreateOutputsSubmission submits outputs packed by outputs.Pack to an output-only problem.
func (uc *SubmissionsUseCase) CreateOutputsSubmission(ctx context.Context, creation *submissionsmodel.SubmissionCreation, archive outputs.Archive) (uuid.UUID, error) {
	input := *creation
	input.Solution, input.Language, input.Outputs = "", submissionsmodel.OutputsLanguage, &archive.SHA256
	input.ContentHash = archive.ContentHash
	a, err := access.Contest(ctx, uc.access, input.ContestId, accessmodel.ContestView)
	if err != nil {
		return uuid.Nil(), err
	}
	if _, err := submissionKind(a, input.UserId); err != nil {
		return uuid.Nil(), err
	}
	if err := checkSubmissionProblem(ctx, uc.problems, a, &input); err != nil {
		return uuid.Nil(), err
	}

	// A retry must not repeat the upload. Other submissions may share the key even if this one fails.
	if err := uc.outputs.Store.UploadFile(ctx, uc.outputs.Bucket, outputs.Key(archive.SHA256), bytes.NewReader(archive.Data), "application/zip"); err != nil {
		return uuid.Nil(), err //nolint:wrapcheck // storage errors carry their kind
	}
	return uc.CreateSubmission(ctx, &input)
}

func (uc *SubmissionsUseCase) GetSubmission(ctx context.Context, id uuid.UUID) (submissionsmodel.Submission, error) {
	if _, err := accessmodel.RequireUser(ctx); err != nil {
		return submissionsmodel.Submission{}, err
	}
	sub, err := uc.submissionsRepo.GetSubmission(ctx, id)
	if err != nil {
		return sub, err
	}
	views := contestViews{uc: uc}
	return views.apply(ctx, sub, true)
}

// contestViews loads each contest's access once while projecting a page of submissions.
type contestViews struct {
	uc     *SubmissionsUseCase
	access map[uuid.UUID]access.ContestAccess
}

func (v *contestViews) apply(ctx context.Context, sub submissionsmodel.Submission, requireRead bool) (submissionsmodel.Submission, error) {
	if sub.ContestID == nil {
		actor, err := access.Actor(ctx, v.uc.access)
		if err != nil {
			return submissionsmodel.Submission{}, err
		}
		if (sub.CreatedBy == nil || *sub.CreatedBy != actor.Id) && !actor.IsAdmin() {
			return submissionsmodel.Submission{}, pkg.ErrForbidden
		}
		return sub, nil
	}
	a, ok := v.access[*sub.ContestID]
	if !ok {
		var err error
		if a, err = access.Contest(ctx, v.uc.access, *sub.ContestID, accessmodel.ContestView); err != nil {
			return submissionsmodel.Submission{}, err
		}
		if v.access == nil {
			v.access = map[uuid.UUID]access.ContestAccess{}
		}
		v.access[*sub.ContestID] = a
	}
	if requireRead && !a.Submission(a.SubmissionRelation(sub.CreatedBy), sub.Kind == submissionsmodel.KindVirtual).Open {
		return submissionsmodel.Submission{}, pkg.ErrForbidden
	}
	return SubmissionView(a, sub.CreatedBy, sub.CreatedAt, sub.Kind).Apply(sub), nil
}

func submissionKind(a access.ContestAccess, userID uuid.UUID) (submissionsmodel.Kind, error) {
	kind, err := a.Submit()
	if err != nil {
		return "", err
	}
	if userID != a.Actor.Id {
		return "", pkg.ErrForbidden
	}
	return kind, nil
}

func checkSubmissionProblem(ctx context.Context, problems ContestProblemReader, a access.ContestAccess, creation *submissionsmodel.SubmissionCreation) error {
	problem, err := problems.GetContestProblem(ctx, contestsmodel.ContestProblemGet{ContestId: creation.ContestId, ProblemId: creation.ProblemId})
	if err != nil {
		return pkg.OnNotFound(err, pkg.ErrNotFound, "problem does not belong to contest")
	}
	switch problem.Status {
	case contestsmodel.ContestProblemStatusHidden:
		if !a.Can(accessmodel.ContestManage) {
			return pkg.Wrap(pkg.ErrNotFound, nil, "problem does not belong to contest")
		}
		return pkg.Wrap(pkg.ErrForbidden, nil, "problem is hidden")
	case contestsmodel.ContestProblemStatusClosed:
		return pkg.Wrap(pkg.ErrForbidden, nil, "problem is closed")
	}
	if outputOnly := problem.Type == "output-only"; outputOnly != (creation.Outputs != nil) {
		if outputOnly {
			return pkg.Invalid(pkg.ErrInconsistent, "an output-only problem takes outputs, not a program", nil)
		}
		return pkg.Invalid(pkg.ErrInconsistent, "this problem takes a program, not outputs", nil)
	}
	if len(problem.Languages) > 0 && !slices.Contains(problem.Languages, creation.Language) {
		return pkg.Invalid(pkg.ErrLanguageNotAllowed, "the problem's graders do not compile this language", map[string]any{"id": creation.Language})
	}
	return nil
}

func (uc *SubmissionsUseCase) CreateSubmission(ctx context.Context, creation *submissionsmodel.SubmissionCreation) (uuid.UUID, error) {
	var id uuid.UUID
	err := access.WithinContest(ctx, uc.transactor, creation.ContestId, accessmodel.ContestView, func(tx SubmissionTxStore, a access.ContestAccess) error {
		kind, err := submissionKind(a, creation.UserId)
		if err != nil {
			return err
		}
		if err := tx.LockSubmissionTuple(ctx, creation.ContestId, creation.UserId, creation.ProblemId); err != nil {
			return err
		}

		if err := checkSubmissionProblem(ctx, tx, a, creation); err != nil {
			return err
		}
		input := *creation
		input.Kind = kind
		input.ContentHash = input.Hash()
		existing, err := tx.FindDuplicateSubmission(ctx, &input)
		if err == nil {
			return pkg.Invalid(pkg.ErrDuplicateSubmission, "solution already submitted", map[string]any{"submission_id": existing.String()})
		}
		if !errors.Is(err, pkg.ErrNotFound) {
			return err
		}
		settings := a.Facts.Contest.Settings
		input.Penalty = settings.Penalty
		if settings.TryLimit > 0 {
			n, err := tx.CountAttempts(ctx, &input, settings.IgnoreCE)
			if err != nil {
				return err
			}
			if n >= int64(settings.TryLimit) {
				return pkg.Invalid(pkg.ErrLimitReached, "attempt limit reached", map[string]any{"limit": settings.TryLimit, "resource": "attempts"})
			}
		}
		id, err = createSubmission(ctx, tx, &input)
		return err
	})
	if err != nil {
		return uuid.Nil(), err
	}

	logging.Component("submissions").InfoContext(ctx, "submission_accepted", "submission_id", id)
	return id, nil
}

// ImportSubmission records and schedules a contest submission on behalf of a participant
// (organization service API keys with submissions:import only).
func (uc *SubmissionsUseCase) ImportSubmission(ctx context.Context, creation *submissionsmodel.SubmissionCreation) (uuid.UUID, error) {
	var id uuid.UUID
	err := access.WithinContest(ctx, uc.transactor, creation.ContestId, accessmodel.ContestImportSubmissions, func(tx SubmissionTxStore, a access.ContestAccess) error {
		if err := tx.LockSubmissionTuple(ctx, creation.ContestId, creation.UserId, creation.ProblemId); err != nil {
			return err
		}
		if creation.IdempotencyKey != nil && *creation.IdempotencyKey != "" {
			existing, err := tx.FindSubmissionByIdempotencyKey(ctx, creation.ContestId, *creation.IdempotencyKey)
			if err == nil {
				id = existing
				return nil
			}
			if !errors.Is(err, pkg.ErrNotFound) {
				return err
			}
		}
		if err := checkSubmissionProblem(ctx, tx, a, creation); err != nil {
			return err
		}
		input := *creation
		at := a.Facts.Now
		if input.CreatedAt != nil {
			at = *input.CreatedAt
		}
		if a.Facts.Contest.EndTime != nil && !at.Before(*a.Facts.Contest.EndTime) {
			input.Kind = submissionsmodel.KindUpsolving
		} else {
			input.Kind = submissionsmodel.KindContest
		}
		input.ContentHash = input.Hash()
		input.Penalty = a.Facts.Contest.Settings.Penalty

		var err error
		id, err = createSubmission(ctx, tx, &input)
		return err
	})
	if err != nil {
		return uuid.Nil(), err
	}

	logging.Component("submissions").InfoContext(ctx, "submission_imported", "submission_id", id, "owner_id", creation.UserId)
	return id, nil
}

func createSubmission(ctx context.Context, tx SubmissionTxStore, input *submissionsmodel.SubmissionCreation) (uuid.UUID, error) {
	block, err := tx.GetContestUserProblemBlock(ctx, input.ContestId, input.UserId, input.ProblemId)
	if err != nil && !errors.Is(err, pkg.ErrNotFound) {
		return uuid.Nil(), err
	}
	disqualified := block != nil
	if disqualified {
		state := submissionsmodel.Disqualified
		input.State, input.BanReason = &state, block.Reason
	}

	id, err := tx.CreateSubmission(ctx, input)
	if err != nil {
		return uuid.Nil(), err
	}

	if disqualified || (input.State != nil && *input.State == submissionsmodel.Disqualified) {
		return id, tx.Notify(ctx, eventdata.Notice{Type: submissionsmodel.SubmissionEventCompleted, ID: id})
	}

	if _, err := tx.ScheduleJob(ctx, id); err != nil {
		return uuid.Nil(), err
	}
	return id, tx.Notify(ctx, eventdata.Notice{Type: submissionsmodel.SubmissionEventCreated, ID: id})
}

// SetSubmissionBlocked blocks a contest submission, or unblocks it by rejudging.
func (uc *SubmissionsUseCase) SetSubmissionBlocked(ctx context.Context, submissionID uuid.UUID, blocked bool, reason *string) error {
	if _, err := accessmodel.RequireUser(ctx); err != nil {
		return err
	}
	sub, err := uc.submissionsRepo.GetSubmission(ctx, submissionID)
	if err != nil {
		return err
	}
	if sub.ContestID == nil {
		return pkg.Wrap(pkg.ErrInvalid, nil, "only contest submissions can be blocked")
	}
	contestID := *sub.ContestID
	if !blocked {
		_, err := uc.RejudgeSubmissions(ctx, submissionsmodel.RejudgeFilter{ContestID: contestID, SubmissionID: &submissionID})
		return err
	}
	return access.WithinContest(ctx, uc.transactor, contestID, accessmodel.ContestModerate, func(tx SubmissionTxStore, _ access.ContestAccess) error {
		if err := tx.BlockSubmission(ctx, submissionID, reason); err != nil {
			return err
		}
		return tx.Notify(ctx, eventdata.Notice{Type: submissionsmodel.SubmissionEventCompleted, ID: submissionID})
	})
}

func (uc *SubmissionsUseCase) ListSubmissions(ctx context.Context, filter submissionsmodel.SubmissionsFilter) (*submissionsmodel.SubmissionsList, error) {
	user, err := accessmodel.RequireUser(ctx)
	if err != nil {
		return nil, err
	}
	ownOnly := filter.UserId != nil && *filter.UserId == user.Id
	views := contestViews{uc: uc}
	if filter.ContestId != nil {
		a, err := access.Contest(ctx, uc.access, *filter.ContestId, accessmodel.ContestView)
		if err != nil {
			return nil, err
		}
		action := accessmodel.ContestListSubmissions
		if ownOnly {
			action = accessmodel.ContestListOwnSubmissions
		}
		if !a.Can(action) {
			return nil, pkg.ErrForbidden
		}
		if filter.State != nil {
			relation := access.SubmissionOther
			if ownOnly {
				relation = access.SubmissionOwn
			}
			normal, virtual := a.Submission(relation, false), a.Submission(relation, true)
			if !normal.Unfrozen {
				if !ownOnly && a.Facts.Contest.IsFrozenAt(a.Facts.Now) {
					return nil, pkg.Wrap(pkg.ErrScoreboardFrozen, nil, "state filter is unavailable during freeze")
				}
				if normal.Results == contestsmodel.FeedbackHidden || virtual.Results == contestsmodel.FeedbackHidden {
					return nil, pkg.Wrap(pkg.ErrForbidden, nil, "state filter is unavailable while results are hidden")
				}
			}
		}
		views.access = map[uuid.UUID]access.ContestAccess{*filter.ContestId: a}
	} else if !user.IsAdmin() && (!ownOnly || filter.State != nil) {
		// A state filter across contests would reveal results that a contest hides.
		return nil, pkg.ErrForbidden
	}

	if filter.PageSize <= 0 {
		filter.PageSize = 50
	}
	if filter.PageSize > 100 {
		return nil, pkg.AtField("/pageSize", pkg.Invalid(pkg.ErrInvalid, "page size must be at most 100", nil))
	}
	if filter.Cursor != nil && *filter.Cursor != "" {
		if _, err := submissionsmodel.ParseSubmissionCursor(*filter.Cursor); err != nil {
			return nil, pkg.AtField("/cursor", pkg.Invalid(pkg.ErrInvalid, "invalid pagination cursor", nil))
		}
	}

	submissions, nextCursor, err := uc.submissionsRepo.ListSubmissions(ctx, filter)
	if err != nil {
		return nil, err
	}
	if filter.ContestId == nil && len(submissions) > 0 {
		contestIDs := make([]uuid.UUID, 0, len(submissions))
		seen := make(map[uuid.UUID]struct{}, len(submissions))
		for _, sub := range submissions {
			if sub.ContestID == nil {
				continue
			}
			if _, ok := seen[*sub.ContestID]; !ok {
				seen[*sub.ContestID] = struct{}{}
				contestIDs = append(contestIDs, *sub.ContestID)
			}
		}
		if len(contestIDs) > 0 {
			views.access, err = access.Contests(ctx, uc.access, contestIDs, accessmodel.ContestView)
			if err != nil {
				return nil, err
			}
		}
	}
	for i, sub := range submissions {
		visible, err := views.apply(ctx, sub, false)
		if err != nil {
			return nil, err
		}
		submissions[i] = visible
	}

	return &submissionsmodel.SubmissionsList{
		Submissions: submissions,
		NextCursor:  nextCursor,
	}, nil
}

func (uc *SubmissionsUseCase) RejudgeSubmissions(ctx context.Context, filter submissionsmodel.RejudgeFilter) (int, error) {
	if filter.ContestID == uuid.Nil() {
		return 0, pkg.AtField("/contest_id", pkg.Invalid(pkg.ErrRequired, "contest id is required", nil))
	}

	var rejudgedCount int
	var rejudgedIDs []uuid.UUID

	err := access.WithinContest(ctx, uc.transactor, filter.ContestID, accessmodel.ContestModerate, func(tx SubmissionTxStore, _ access.ContestAccess) error {
		if filter.SubmissionID != nil && *filter.SubmissionID != uuid.Nil() {
			sub, err := tx.GetSubmission(ctx, *filter.SubmissionID)
			if err != nil {
				return err
			}
			if sub.ContestID == nil || *sub.ContestID != filter.ContestID {
				return pkg.Wrap(pkg.ErrNotFound, nil, "submission does not belong to specified contest")
			}
		}

		resetIDs, err := tx.ResetSubmissionsState(ctx, filter)
		if err != nil {
			return fmt.Errorf("failed to reset submissions state: %w", err)
		}

		ids := make([]uuid.UUID, len(resetIDs))
		notices := make([]eventdata.Notice, len(resetIDs))
		for i, reset := range resetIDs {
			ids[i] = reset.ID
			notices[i] = eventdata.Notice{Type: submissionsmodel.SubmissionEventCreated, ID: reset.ID}
		}
		if _, err := tx.ScheduleJobs(ctx, ids); err != nil {
			return err
		}
		if err := tx.NotifyBatch(ctx, notices); err != nil {
			return fmt.Errorf("notify rejudge submissions: %w", err)
		}

		rejudgedCount = len(resetIDs)
		rejudgedIDs = ids
		return nil
	})

	if err != nil {
		return 0, err
	}

	for _, id := range rejudgedIDs {
		logging.Component("submissions").InfoContext(ctx, "submission_rejudge_requested", "submission_id", id)
	}
	return rejudgedCount, nil
}
