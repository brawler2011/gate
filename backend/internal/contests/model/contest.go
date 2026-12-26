package contestsmodel

import (
	"slices"
	"time"
	"uuid"

	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	organizationsmodel "github.com/brawler2011/gate/backend/internal/organizations/model"
	paging "github.com/brawler2011/gate/backend/internal/page"
	submissionsmodel "github.com/brawler2011/gate/backend/internal/submissions/model"
	"github.com/brawler2011/gate/backend/pkg/points"
)

type ContestVisibility = string

const (
	ContestVisibilityPublic  ContestVisibility = "public"
	ContestVisibilityPrivate ContestVisibility = "private"
)

type UserContestMembership struct {
	ContestID uuid.UUID
	Role      accessmodel.ContestRole
}

type FreezeStatus string

const (
	FreezeStatusAuto     FreezeStatus = "auto"
	FreezeStatusFrozen   FreezeStatus = "frozen"
	FreezeStatusUnfrozen FreezeStatus = "unfrozen"
)

// ContestScope is the lowest audience that may see a contest view.
type ContestScope string

const (
	ScopePublic      ContestScope = "public"
	ScopeParticipant ContestScope = "participant"
	ScopeModerator   ContestScope = "moderator"
)

// FeedbackLevel is what authors see about their own submissions; others never see more.
type FeedbackLevel string

const (
	FeedbackHidden  FeedbackLevel = "hidden"
	FeedbackVerdict FeedbackLevel = "verdict"
	FeedbackSamples FeedbackLevel = "samples"
	FeedbackTests   FeedbackLevel = "tests"
	FeedbackFull    FeedbackLevel = "full"
)

// Tests reports whether the level shows per-test results.
func (l FeedbackLevel) Tests() bool {
	return l == FeedbackSamples || l == FeedbackTests || l == FeedbackFull
}

// Meet is the most either level allows; samples and tests share only the verdict.
func (l FeedbackLevel) Meet(o FeedbackLevel) FeedbackLevel {
	rank := map[FeedbackLevel]int{FeedbackHidden: 0, FeedbackVerdict: 1, FeedbackSamples: 2, FeedbackTests: 2, FeedbackFull: 3}
	switch {
	case l == o:
		return l
	case rank[l] == rank[o]:
		return FeedbackVerdict
	case rank[l] < rank[o]:
		return l
	}
	return o
}

// Phased holds a setting while the contest runs and after it ends.
type Phased[T any] struct{ During, After T }

func Same[T any](v T) Phased[T] { return Phased[T]{During: v, After: v} }

func (p Phased[T]) At(after bool) T {
	if after {
		return p.After
	}
	return p.During
}

const DefaultICPCPenalty int32 = 20

type ScorePolicy string

const (
	ScoreBest           ScorePolicy = "best"
	ScoreLast           ScorePolicy = "last"
	ScoreBestPerSubtask ScorePolicy = "best_per_subtask"
)

type Ranking string

const (
	RankingICPC   Ranking = "icpc"
	RankingPoints Ranking = "points"
)

// TieBreak orders equal totals under points ranking.
type TieBreak string

const (
	TieBreakShared TieBreak = "shared"
	// TieBreakTime ranks the earlier last score improvement first.
	TieBreakTime TieBreak = "time"
)

type CreateContestParams struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	FolderID       *uuid.UUID
	Visibility     ContestVisibility
	Title          string
	Login          string
	Description    string
	StartTime      *time.Time
	EndTime        *time.Time
}

type CreateContestInput struct {
	OrganizationID uuid.UUID
	FolderID       *uuid.UUID
	Title          string
	Login          string
	Description    string
	Visibility     ContestVisibility
	StartTime      *time.Time
	EndTime        *time.Time
}

type ListContestsFilter struct {
	Page           int32
	PageSize       int32
	Search         string
	OrganizationID *uuid.UUID
	TeamID         *uuid.UUID
	FolderID       *uuid.UUID
	Visibility     ContestVisibility
	SortBy         string
	SortOrder      paging.SortOrder
}

type ContestUpdateInput struct {
	ID           uuid.UUID
	Login        *string
	Title        *string
	Place        *string
	Description  *string
	Visibility   *ContestVisibility
	FolderID     *uuid.UUID
	FolderIDSet  bool
	Settings     ContestSettingsPatch
	StartTime    *time.Time
	StartTimeSet bool
	EndTime      *time.Time
	EndTimeSet   bool
}

type ContestProblemGet struct {
	ContestId uuid.UUID
	ProblemId uuid.UUID
}

type ContestProblemCreation struct {
	ContestId uuid.UUID
	ProblemId uuid.UUID
	PackageId uuid.UUID
}

type ContestProblemDeletion struct {
	ContestId uuid.UUID
	ProblemId uuid.UUID
}

type ContestProblemReorderItem struct {
	ProblemID uuid.UUID `json:"problem_id"`
	Position  int32     `json:"position"`
}

type ParticipantDeletion struct {
	ContestId uuid.UUID
	UserId    uuid.UUID
}

type ParticipantsFilter struct {
	Page      int32
	PageSize  int32
	ContestId uuid.UUID
}

type ContestPermissionGet struct {
	ContestId uuid.UUID
	UserId    uuid.UUID
}

type CreateContestMemberInput struct {
	ContestId uuid.UUID
	UserId    uuid.UUID
	Role      string
}

type CreateContestMemberParams struct {
	ContestId uuid.UUID
	UserId    uuid.UUID
	Role      accessmodel.ContestRole
}

type ContestUserProblemBlock struct {
	ContestID uuid.UUID  `json:"contest_id"`
	UserID    uuid.UUID  `json:"user_id"`
	ProblemID uuid.UUID  `json:"problem_id"`
	Reason    *string    `json:"reason,omitempty"`
	CreatedBy *uuid.UUID `json:"created_by,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

type CreateContestUserProblemBlockParams struct {
	ContestID uuid.UUID
	UserID    uuid.UUID
	ProblemID uuid.UUID
	Reason    *string
	CreatedBy *uuid.UUID
}

type Contest struct {
	ID                uuid.UUID
	OrganizationID    uuid.UUID
	OrganizationLogin string
	FolderID          *uuid.UUID
	Visibility        ContestVisibility
	Title             string
	// Empty prints the organization name in booklets.
	Place       string
	Login       string
	Description string
	Settings    ContestSettings
	StartTime   *time.Time
	EndTime     *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type ContestsList struct {
	Contests   []Contest
	Pagination paging.Pagination
}

type ContestProblemStatus string

const (
	ContestProblemStatusOpen   ContestProblemStatus = "open"
	ContestProblemStatusClosed ContestProblemStatus = "closed"
	ContestProblemStatusHidden ContestProblemStatus = "hidden"
)

type ContestProblemPatch struct {
	Points, Bonus *points.Value
	Status        *ContestProblemStatus
}

type ContestProblem struct {
	Bonus   points.Value
	Status  ContestProblemStatus
	Type    string
	Grading string
	// MaxScore is what full marks score under points ranking: the package max, or the contest's value for a pass-fail problem.
	MaxScore      points.Value
	TimeLimitMs   int
	MemoryLimitMb int
	InputFile     string
	OutputFile    string
	// Languages a submission may use; empty allows every language.
	Languages []string
	// Files reports that participants can download the package's files archive.
	Files     bool
	UpdatedAt time.Time
	ContestID uuid.UUID
	ProblemID uuid.UUID
	PackageID uuid.UUID
	Ordinal   int
	Title     string
	CreatedAt time.Time
}

type ContestMember struct {
	DisplayName *string
	UserID      uuid.UUID
	ContestID   uuid.UUID
	Username    string
	Role        accessmodel.UserRole
	ContestRole accessmodel.ContestRole
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type ContestJoinRequest struct {
	ID                uuid.UUID
	ContestID         uuid.UUID
	ContestTitle      string
	ContestLogin      string
	OrganizationLogin string
	UserID            uuid.UUID
	Username          string
	Email             string
	Message           *string
	Status            organizationsmodel.RequestStatus
	ReviewedBy        *uuid.UUID
	ReviewerUsername  *string
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type CreateContestJoinRequestInput struct {
	ContestID uuid.UUID
	UserID    uuid.UUID
	Message   *string
}

type ContestSettings struct {
	ScorePolicy      ScorePolicy
	Penalty          int32
	TryLimit         int32
	IgnoreCE         bool
	ShowLastAccepted bool
	JoinPolicy       accessmodel.JoinPolicy
	// Scoreboard, Submissions, Sources and Reports admit viewers of other people's results.
	Scoreboard            Phased[ContestScope]
	Submissions           Phased[ContestScope]
	Sources               Phased[ContestScope]
	Reports               Phased[ContestScope]
	Tutorials             Phased[ContestScope]
	PDFs                  ContestScope
	Feedback              Phased[FeedbackLevel]
	FreezeStatus          FreezeStatus
	FreezeDurationMinutes *int32
	FreezeStartedAt       *time.Time
	FreezeHidesAttempts   bool
	UnfreezeTime          *time.Time
	HideStatements        bool
	AllowClarifications   bool
	EnableDrafts          bool
	EnableUpsolving       bool
	AllowVirtual          bool
	Pretests              bool
	Ranking               Ranking
	TieBreak              TieBreak
	Languages             []string
}

func (s ContestSettings) UsesSubtasks() bool {
	return s.Ranking == RankingPoints && s.ScorePolicy == ScoreBestPerSubtask
}

// Nil fields keep stored values unless the corresponding Set flag requests a reset.
type ContestSettingsPatch struct {
	PenaltySet            bool
	ScorePolicy           *ScorePolicy
	Penalty               *int32
	TryLimit              *int32
	IgnoreCE              *bool
	ShowLastAccepted      *bool
	JoinPolicy            *accessmodel.JoinPolicy
	ScoreboardDuring      *ContestScope
	ScoreboardAfter       *ContestScope
	SubmissionsDuring     *ContestScope
	SubmissionsAfter      *ContestScope
	SourcesDuring         *ContestScope
	SourcesAfter          *ContestScope
	ReportsDuring         *ContestScope
	ReportsAfter          *ContestScope
	TutorialsDuring       *ContestScope
	TutorialsAfter        *ContestScope
	PDFs                  *ContestScope
	FeedbackDuring        *FeedbackLevel
	FeedbackAfter         *FeedbackLevel
	FreezeStatus          *FreezeStatus
	FreezeDurationMinutes *int32
	FreezeDurationSet     bool
	FreezeHidesAttempts   *bool
	UnfreezeTime          *time.Time
	UnfreezeTimeSet       bool
	HideStatements        *bool
	AllowClarifications   *bool
	EnableDrafts          *bool
	EnableUpsolving       *bool
	AllowVirtual          *bool
	Pretests              *bool
	Ranking               *Ranking
	TieBreak              *TieBreak
	Languages             []string
}

// Contest language restrictions do not apply to problem programs.
func (s ContestSettings) AllowsLanguage(id string) bool {
	return len(s.Languages) == 0 || slices.Contains(s.Languages, id)
}

func (c *Contest) GetFreezeTime() *time.Time {
	if c.Settings.FreezeStatus == FreezeStatusFrozen {
		return c.Settings.FreezeStartedAt
	}
	duration := c.Settings.FreezeDurationMinutes
	if duration == nil || c.EndTime == nil {
		return nil
	}
	freezeTime := c.EndTime.Add(-time.Duration(*duration) * time.Minute)
	if c.StartTime != nil && freezeTime.Before(*c.StartTime) {
		freezeTime = *c.StartTime
	}
	return &freezeTime
}

func (c *Contest) IsFrozenAt(t time.Time) bool {
	thaw := c.EndTime
	if c.Settings.UnfreezeTime != nil {
		thaw = c.Settings.UnfreezeTime
	}
	if c.StartTime != nil && t.Before(*c.StartTime) || thaw != nil && !t.Before(*thaw) {
		return false
	}
	switch c.Settings.FreezeStatus {
	case FreezeStatusUnfrozen:
		return false
	case FreezeStatusFrozen:
		boundary := c.GetFreezeTime()
		return boundary == nil || !t.Before(*boundary)
	case FreezeStatusAuto:
		freezeTime := c.GetFreezeTime()
		if freezeTime == nil {
			return false
		}
		return !t.Before(*freezeTime)
	default:
		return false
	}
}

type Participant struct {
	Username    string
	DisplayName *string
}

// VirtualRun is a user's personal replay of a finished contest within [StartedAt, EndsAt); FinishedAt ends it early.
type VirtualRun struct {
	DisplayName *string
	UserID      uuid.UUID
	Username    string
	StartedAt   time.Time
	EndsAt      time.Time
	FinishedAt  *time.Time
}

// Over is when the run stopped or will stop accepting submissions.
func (r VirtualRun) Over() time.Time {
	if r.FinishedAt != nil {
		return *r.FinishedAt
	}
	return r.EndsAt
}

// Shift moves a contest with a start time onto the run's window, keeping its freeze rules.
func (c *Contest) Shift(run VirtualRun) Contest {
	shifted := *c
	offset := run.StartedAt.Sub(*c.StartTime)
	start, end := run.StartedAt, run.EndsAt
	shifted.StartTime, shifted.EndTime = &start, &end
	if c.Settings.FreezeStartedAt != nil {
		freeze := c.Settings.FreezeStartedAt.Add(offset)
		shifted.Settings.FreezeStartedAt = &freeze
	}
	shifted.Settings.UnfreezeTime = nil
	return shifted
}

type ContestProblemResult struct {
	Bonus           points.Value `json:"bonus,omitempty"`
	ProblemID       uuid.UUID    `json:"problem_id"`
	Solved          bool         `json:"solved"`
	FailedAttempts  int32        `json:"failed_attempts"`
	PendingAttempts int32        `json:"pending_attempts"`
	FirstACTime     *time.Time   `json:"first_ac_time,omitempty"`
	TimeMinutes     *int32       `json:"time_minutes,omitempty"`
	Penalty         int64        `json:"penalty"`
	// Score and ScoredAt, when the credited score was reached, are set under points ranking.
	Score    *points.Value `json:"score,omitempty"`
	ScoredAt *time.Time    `json:"scored_at,omitempty"`
}

type ScoreboardItem struct {
	DisplayName    *string                `json:"display_name,omitempty"`
	UserID         uuid.UUID              `json:"user_id"`
	Username       string                 `json:"username"`
	ProblemsSolved int32                  `json:"problems_solved"`
	TotalPenalty   int64                  `json:"total_penalty"`
	LastAcceptedAt *time.Time             `json:"last_accepted_at,omitempty"`
	Score          *points.Value          `json:"score,omitempty"`
	ScoredAt       *time.Time             `json:"scored_at,omitempty"`
	Rank           int32                  `json:"rank"`
	ProblemResults []ContestProblemResult `json:"problem_results"`
	Virtual        bool                   `json:"virtual,omitempty"`
}

type ScoreboardProblemHeader struct {
	Bonus     points.Value `json:"bonus"`
	ProblemID uuid.UUID    `json:"problem_id"`
	Title     string       `json:"title"`
	Ordinal   int32        `json:"ordinal"`
	MaxScore  points.Value `json:"max_score"`
}

type ScoreboardResponse struct {
	ShowLastAccepted  bool                      `json:"show_last_accepted"`
	ContestID         uuid.UUID                 `json:"contest_id"`
	ContestLogin      string                    `json:"contest_login"`
	OrganizationLogin string                    `json:"organization_login"`
	PenaltyPerAttempt int32                     `json:"penalty_per_attempt"`
	Ranking           Ranking                   `json:"ranking"`
	TieBreak          TieBreak                  `json:"tie_break"`
	IsFrozen          bool                      `json:"is_frozen"`
	FreezeTime        *time.Time                `json:"freeze_time,omitempty"`
	Problems          []ScoreboardProblemHeader `json:"problems"`
	Items             []ScoreboardItem          `json:"items"`
}

type ScoreboardSnapshot struct {
	Response *ScoreboardResponse
	ETag     string
	Public   bool
}

type ScoreboardFilter struct {
	ContestID       uuid.UUID
	UserID          *uuid.UUID
	Kind            submissionsmodel.Kind
	IncludeSubtasks bool
}

type ScoreboardSubmission struct {
	UserID    uuid.UUID
	ProblemID uuid.UUID
	SubmissionForScoreboard
}

type SubmissionForScoreboard struct {
	PackageID uuid.UUID
	Pretests  bool
	Subtasks  []points.Value
	State     submissionsmodel.State
	Score     points.Value
	CreatedAt time.Time
}

type ContestMembersList struct {
	Members    []ContestMember
	Pagination paging.Pagination
}

// PackageRef identifies the package a contest problem pins.
type PackageRef struct {
	ID, ProblemID uuid.UUID
}
