package problemsmodel

import (
	"time"

	"github.com/google/uuid"
)

const (
	ImportRunning = "running"
	ImportDone    = "done"
	ImportFailed  = "failed"
	// ImportInterrupted is a running import whose process stopped; it is never stored.
	ImportInterrupted = "interrupted"
)

// Import stages in the order an import passes them.
const (
	StageExtract = "extract"
	StageRead    = "read"
	StageConvert = "convert"
	StageUpload  = "upload"
	StageSave    = "save"
)

// ProblemImportUpdated is the notice of a changed import.
const ProblemImportUpdated = "problem_import.updated"

var ImportStages = []string{StageExtract, StageRead, StageConvert, StageUpload, StageSave}

// Counters of the convert and upload stages.
const (
	CounterStatements = "statements"
	CounterTests      = "tests"
	CounterFiles      = "files"
)

type ImportCounter struct {
	Name  string `json:"name"`
	Done  int    `json:"done"`
	Total int    `json:"total"`
}

type ImportStage struct {
	Name       string          `json:"name"`
	StartedAt  *time.Time      `json:"started_at,omitempty"`
	FinishedAt *time.Time      `json:"finished_at,omitempty"`
	Counters   []ImportCounter `json:"counters,omitempty"`
}

// ImportError keeps what an API error response would show.
type ImportError struct {
	Code   string         `json:"code"`
	Detail string         `json:"detail,omitempty"`
	Params map[string]any `json:"params,omitempty"`
}

type ProblemImport struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	UserID         uuid.UUID
	ArchiveName    string
	Status         string
	Stages         []ImportStage
	Error          *ImportError
	Problems       []ImportedProblem
	CreatedAt      time.Time
	FinishedAt     *time.Time
}
