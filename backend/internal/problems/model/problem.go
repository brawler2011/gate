package problemsmodel

import (
	"time"
	"uuid"

	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	"github.com/brawler2011/gate/backend/pkg/formats/spec"

	paging "github.com/brawler2011/gate/backend/internal/page"
)

// Statement sections are sanitized HTML.
type Statement struct {
	Title    string `json:"title"`
	Language string `json:"language"`

	Legend       string `json:"legend"`
	InputFormat  string `json:"input_format"`
	OutputFormat string `json:"output_format"`
	Notes        string `json:"notes"`
	Interaction  string `json:"interaction"`
	Scoring      string `json:"scoring"`
	Tutorial     string `json:"tutorial"`
	PDF          string `json:"pdf,omitempty"`
}

const (
	ProblemVisibilityPrivate = "private"
	ProblemVisibilityShared  = "shared"
	ProblemVisibilityPublic  = "public"
)

type Problem struct {
	spec.Metadata
	ID                uuid.UUID
	OrganizationID    uuid.UUID
	OrganizationLogin string
	Visibility        string
	Title             string
	// TimeLimitMs is the draft's, nil while builds derive it.
	TimeLimitMs   *int
	MemoryLimitMb int
	IsTemplate    bool
	ForkedFromID  *uuid.UUID
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type ProblemMember struct {
	ProblemID uuid.UUID
	UserID    uuid.UUID
	Role      accessmodel.ProblemRole
	Username  string
	Email     string
	CreatedAt time.Time
}

type ProblemPackage struct {
	ID             uuid.UUID
	ProblemID      uuid.UUID
	OrganizationID uuid.UUID
	BuildID        uuid.UUID
	ObjectID       uuid.UUID
	Revision       int64
	PackageHash    string
	CreatedAt      time.Time
	Title, Type    string
	Grading        string
	Statements     []BuiltStatement
	TimeLimitMs    int32
	MemoryLimitMb  int32
	InputFile      string
	OutputFile     string
	Files          bool
}

// CreatedDraft is the first draft of a new problem with the objects it uploaded.
type CreatedDraft struct {
	Draft        Draft
	Objects      []StoredObject
	ForkedFromID *uuid.UUID
}

type ImportedProblem struct {
	ID    uuid.UUID
	Title string
}

type CreateProblemInput struct {
	OrganizationID uuid.UUID
	Title          string
	TemplateID     string
}

type ForkProblemInput struct {
	SourceProblemID uuid.UUID
	OrganizationID  uuid.UUID
	Title           string
}

type CreateProblemParams struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	Title          string
	Visibility     string
	ForkedFromID   *uuid.UUID
}

type BankFilter struct {
	Semantic          bool        `json:"semantic,omitempty"`
	Tags              []string    `json:"tags,omitempty"`
	ExcludeTags       []string    `json:"exclude_tags,omitempty"`
	AnyTag            bool        `json:"any_tag,omitempty"`
	MinRating         int32       `json:"difficulty_min,omitempty"`
	MaxRating         int32       `json:"difficulty_max,omitempty"`
	MissingTags       bool        `json:"missing_tags,omitempty"`
	MissingDifficulty bool        `json:"missing_difficulty,omitempty"`
	ReadyOnly         bool        `json:"ready_only,omitempty"`
	Excluded          []uuid.UUID `json:"exclude_contest_ids,omitempty"`
}

type EmbeddingJob struct {
	ProblemID, Generation uuid.UUID
	Title, Body           string
}

type ProblemsFilter struct {
	QueryVector []float32
	BankFilter
	Page           int32
	PageSize       int32
	OrganizationID *uuid.UUID
	IncludeShared  bool
	OwnerID        *uuid.UUID
	Search         string
	Visibility     string
	IsTemplate     *bool
	Descending     *bool
}

type ProblemsList struct {
	Semantic   bool              `json:"semantic"`
	Problems   []Problem         `json:"problems"`
	Pagination paging.Pagination `json:"pagination"`
}

type ProblemUpdate struct {
	Visibility *string
	IsTemplate *bool
}

type CreateProblemMemberParams struct {
	ProblemID uuid.UUID
	UserID    uuid.UUID
	Role      accessmodel.ProblemRole
}

type Sample struct {
	Input  string `json:"input"`
	Output string `json:"output"`
}

type PackageStatement struct {
	ProblemID  uuid.UUID
	Title      string
	Statements []BuiltStatement
	Samples    []Sample
	// Assets maps each statement asset name to its content SHA-256.
	Assets map[string]string
}

type StatementContent struct {
	Statement *Statement
	Samples   []Sample
	Assets    map[string]string
}

type PackageAsset struct {
	Name string
	Key  string
}
type ProblemDetails struct {
	Problem   Problem
	Statement *Statement
	Samples   []Sample
}
