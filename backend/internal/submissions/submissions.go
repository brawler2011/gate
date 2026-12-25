package submissions

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"uuid"

	"github.com/brawler2011/gate/backend/pkg/outputs"

	"github.com/brawler2011/gate/backend/internal/access"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"

	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	eventdata "github.com/brawler2011/gate/backend/internal/events"
	paging "github.com/brawler2011/gate/backend/internal/page"
	submissionsmodel "github.com/brawler2011/gate/backend/internal/submissions/model"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/brawler2011/gate/backend/pkg/requestid"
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
func (uc *SubmissionsUseCase) CreateOutputsSubmission(ctx context.Context, req submissionsmodel.SubmitRequest, archive []byte, sha string) (uuid.UUID, error) {
	req.Solution, req.Language = "", submissionsmodel.OutputsLanguage
	a, err := access.Contest(ctx, uc.access, req.ContestID, accessmodel.ContestView)
	if err != nil {
		return uuid.Nil(), err
	}
	input, err := authorizeSubmission(ctx, uc.access, a, req)
	if err != nil {
		return uuid.Nil(), err
	}
	input.Outputs = &sha
	if err := checkSubmissionProblem(ctx, uc.problems, input); err != nil {
		return uuid.Nil(), err
	}

	// A retry must not repeat the upload. Other submissions may share the key even if this one fails.
	if err := uc.outputs.Store.UploadFile(ctx, uc.outputs.Bucket, outputs.Key(sha), bytes.NewReader(archive), "application/zip"); err != nil {
		return uuid.Nil(), err //nolint:wrapcheck // storage errors carry their kind
	}
	return uc.createSubmission(ctx, req, &sha)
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

func authorizeSubmission(ctx context.Context, loader access.Loader, caller access.ContestAccess, req submissionsmodel.SubmitRequest) (*submissionsmodel.SubmissionCreation, error) {
	author := caller
	var keyID *uuid.UUID
	if key := caller.Actor.OrganizationKey; key != nil {
		if !key.SubmissionsWrite {
			return nil, pkg.ErrForbidden
		}
		if req.UserID == nil || *req.UserID == uuid.Nil() {
			return nil, pkg.Invalid(pkg.ErrRequired, "user_id is required", nil)
		}
		keyID = &key.ID
		authorCtx := accessmodel.WithUser(ctx, accessmodel.User{Id: *req.UserID})
		var err error
		author, err = access.Contest(authorCtx, loader, req.ContestID, accessmodel.ContestView)
		if err != nil {
			return nil, err
		}
	} else if req.UserID != nil {
		return nil, pkg.ErrForbidden
	}
	kind, err := author.Submit()
	if err != nil {
		return nil, err
	}
	return &submissionsmodel.SubmissionCreation{
		ContestId: req.ContestID, ProblemId: req.ProblemID, Language: req.Language, Solution: req.Solution,
		UserId: author.Actor.Id, SubmittedByKeyID: keyID, Kind: kind,
	}, nil
}

func checkSubmissionProblem(ctx context.Context, problems ContestProblemReader, creation *submissionsmodel.SubmissionCreation) error {
	problem, err := problems.GetContestProblem(ctx, contestsmodel.ContestProblemGet{ContestId: creation.ContestId, ProblemId: creation.ProblemId})
	if err != nil {
		return pkg.OnNotFound(err, pkg.ErrNotFound, "problem does not belong to contest")
	}
	if problem.Disabled {
		return pkg.Wrap(pkg.ErrForbidden, nil, "problem is disabled")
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

func (uc *SubmissionsUseCase) CreateSubmission(ctx context.Context, req submissionsmodel.SubmitRequest) (uuid.UUID, error) {
	return uc.createSubmission(ctx, req, nil)
}

func (uc *SubmissionsUseCase) createSubmission(ctx context.Context, req submissionsmodel.SubmitRequest, outputsSHA *string) (uuid.UUID, error) {
	var id uuid.UUID
	err := access.WithinContest(ctx, uc.transactor, req.ContestID, accessmodel.ContestView, func(tx SubmissionTxStore, a access.ContestAccess) error {
		input, err := authorizeSubmission(ctx, tx, a, req)
		if err != nil {
			return err
		}
		input.Outputs = outputsSHA
		if err := tx.LockSubmissionTuple(ctx, input.ContestId, input.UserId, input.ProblemId); err != nil {
			return err
		}
		if err := checkSubmissionProblem(ctx, tx, input); err != nil {
			return err
		}
		settings := a.Facts.Contest.Settings
		input.Penalty = settings.Penalty
		if settings.TryLimit > 0 {
			n, err := tx.CountAttempts(ctx, input, settings.IgnoreCE)
			if err != nil {
				return err
			}
			if n >= int64(settings.TryLimit) {
				return pkg.Invalid(pkg.ErrLimitReached, "attempt limit reached", map[string]any{"limit": settings.TryLimit, "resource": "attempts"})
			}
		}
		block, err := tx.GetContestUserProblemBlock(ctx, input.ContestId, input.UserId, input.ProblemId)
		if err != nil && !errors.Is(err, pkg.ErrNotFound) {
			return err
		}
		if block != nil {
			state := submissionsmodel.Disqualified
			input.State, input.BanReason = &state, block.Reason
		}

		id, err = tx.CreateSubmission(ctx, input)
		if err != nil {
			return err
		}

		submission, err := tx.GetSubmission(ctx, id)
		if err != nil {
			return err
		}

		if submission.State == submissionsmodel.Disqualified {
			return tx.Notify(ctx, eventdata.Notice{Type: submissionsmodel.SubmissionEventCompleted, ID: id})
		}

		if _, err := tx.ScheduleJob(ctx, id); err != nil {
			return err
		}
		return tx.Notify(ctx, eventdata.Notice{Type: submissionsmodel.SubmissionEventCreated, ID: id})
	})
	if err != nil {
		return uuid.Nil(), err
	}

	slog.InfoContext(ctx, "submission_accepted", "event", "submission_accepted", "submission_id", id, "request_id", requestid.Get(ctx))
	return id, nil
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
		if filter.State != nil && !a.Can(accessmodel.ContestManage) && user.OrganizationKey == nil {
			if !ownOnly && a.Facts.Contest.IsFrozenAt(a.Facts.Now) {
				return nil, pkg.Wrap(pkg.ErrScoreboardFrozen, nil, "state filter is unavailable during freeze")
			}
			relation := access.SubmissionOther
			if ownOnly {
				relation = access.SubmissionOwn
			}
			if a.Submission(relation, false).Results == contestsmodel.FeedbackHidden || a.Submission(relation, true).Results == contestsmodel.FeedbackHidden {
				return nil, pkg.Wrap(pkg.ErrForbidden, nil, "state filter is unavailable while results are hidden")
			}
		}
		views.access = map[uuid.UUID]access.ContestAccess{*filter.ContestId: a}
	} else if !user.IsAdmin() && (!ownOnly || filter.State != nil) {
		// A state filter across contests would reveal results that a contest hides.
		return nil, pkg.ErrForbidden
	}

	submissions, total, err := uc.submissionsRepo.ListSubmissions(ctx, filter)
	if err != nil {
		return nil, err
	}
	for i, sub := range submissions {
		visible, err := views.apply(ctx, sub, false)
		if err != nil {
			return nil, err
		}
		submissions[i] = visible
	}

	return &submissionsmodel.SubmissionsList{
		Submissions: submissions, TotalCount: total,
		Pagination: paging.NewPagination(filter.Page, filter.PageSize, total),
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

		for _, reset := range resetIDs {
			id := reset.ID
			if _, err := tx.ScheduleJob(ctx, id); err != nil {
				return err
			}
			if err := tx.Notify(ctx, eventdata.Notice{Type: submissionsmodel.SubmissionEventCreated, ID: id}); err != nil {
				return fmt.Errorf("notify rejudge of submission %s: %w", id, err)
			}
		}

		rejudgedCount = len(resetIDs)
		for _, reset := range resetIDs {
			rejudgedIDs = append(rejudgedIDs, reset.ID)
		}
		return nil
	})

	if err != nil {
		return 0, err
	}

	for _, id := range rejudgedIDs {
		slog.InfoContext(ctx, "submission_rejudge_requested", "event", "submission_rejudge_requested", "submission_id", id, "request_id", requestid.Get(ctx))
	}
	return rejudgedCount, nil
}
