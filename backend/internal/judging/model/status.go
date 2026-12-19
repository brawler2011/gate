package judgingmodel

import (
	"time"
	"uuid"
)

type WorkerStatus struct {
	ID               uuid.UUID
	Hostname         string
	Mode             string
	Ready            bool
	Reasons          []string
	JudgeImageDigest string
	Concurrency      int32
	StartedAt        time.Time
	LastSeenAt       time.Time
}

type QueueStatus struct {
	Pending              int64
	Running              int64
	OldestPendingSeconds *float64
}

type SystemStatus struct {
	Ready      bool
	Workers    []WorkerStatus
	JudgeQueue QueueStatus
	BuildQueue QueueStatus
}
