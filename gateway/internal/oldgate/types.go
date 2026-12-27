package oldgate

import "time"

// Submission represents a submission state read from the old PHP gate (HTML status table or JSON feed).
type Submission struct {
	ID            string  `json:"id"`
	ContestID     string  `json:"contest_id"`
	ProblemID     string  `json:"problem_id"`
	ProblemLetter string  `json:"problem_letter,omitempty"`
	UserID        string  `json:"user_id"`
	UserName      string  `json:"user_name,omitempty"`
	Status        int     `json:"status"` // in xelez/gate: 0=queued, 1=testing, 2=tested
	Verdict       string  `json:"errors"` // in xelez/gate: OK, WA, TL, ML, RE, PE, CE, CR...
	Points        float64 `json:"points"`
	Timestamp     int64   `json:"timestamp"`
}

func (s Submission) IsFinished() bool {
	return s.Status == 2
}

func (s Submission) SubmittedAt() time.Time {
	return time.Unix(s.Timestamp, 0).UTC()
}

// MonitorRow is a normalized participant row parsed from xelez/gate monitor HTML.
type MonitorRow struct {
	Place      int
	OldUserID  string // extracted from user link (?id=...) when available
	UserName   string
	Solved     int     // ACM solved count
	Penalty    int64   // ACM penalty
	TotalScore float64 // Kirov/IOI total points
}
