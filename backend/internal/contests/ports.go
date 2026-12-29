package contests

import (
	"context"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/access"
	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	notificationsmodel "github.com/brawler2011/gate/backend/internal/notifications/model"
)

type ContestsRepo interface {
	// History rows group by user and problem, chronologically within each group.
	GetScoreboardSubmissions(context.Context, contestsmodel.ScoreboardFilter) ([]contestsmodel.ScoreboardSubmission, error)
	GetContest(ctx context.Context, id uuid.UUID) (contestsmodel.Contest, error)
	GetContestProblems(ctx context.Context, contestId uuid.UUID) ([]contestsmodel.ContestProblem, error)
	ListContestParticipants(ctx context.Context, contestID uuid.UUID) (map[uuid.UUID]contestsmodel.Participant, error)
	GetContestUserProblemBlock(ctx context.Context, contestID, userID, problemID uuid.UUID) (*contestsmodel.ContestUserProblemBlock, error)
	GetPendingContestJoinRequest(ctx context.Context, contestID, userID uuid.UUID) (*contestsmodel.ContestJoinRequest, error)
	ListContestJoinRequests(ctx context.Context, contestID uuid.UUID, status *string) ([]contestsmodel.ContestJoinRequest, error)

	GetContestTeams(context.Context, uuid.UUID) ([]contestsmodel.ContestTeam, error)
	ListContests(context.Context, access.ListScope, contestsmodel.ListContestsFilter) (*contestsmodel.ContestsList, error)
	ListContestMembers(context.Context, contestsmodel.ParticipantsFilter) (*contestsmodel.ContestMembersList, error)
	ListVirtualRuns(context.Context, uuid.UUID, *uuid.UUID) ([]contestsmodel.VirtualRun, error)
}

type NotificationsUC interface {
	SendEmail(context.Context, notificationsmodel.Notification)
}
