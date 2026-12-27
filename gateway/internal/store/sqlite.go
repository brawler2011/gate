package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

type Status string

const (
	StatusPending      Status = "pending"
	StatusDelivered    Status = "delivered"
	StatusFailed       Status = "failed"
	StatusNeedsMapping Status = "needs_mapping"
	StatusIgnored      Status = "ignored"
)

// SubmissionEvent is the normalized payload captured from a mirrored xelez/gate POST.
type SubmissionEvent struct {
	OldSubmissionID string    `json:"old_submission_id"`
	OldContestID    string    `json:"old_contest_id"`
	OldProblemID    string    `json:"old_problem_id"`
	ProblemLetter   string    `json:"problem_letter,omitempty"`
	ProblemTitle    string    `json:"problem_title,omitempty"`
	OldUserID       string    `json:"old_user_id"`
	OldUsername     string    `json:"old_username,omitempty"`
	OldUserName     string    `json:"old_user_name,omitempty"`
	OldCompilerID   string    `json:"old_compiler_id"`
	Source          string    `json:"source"`
	// CookieHeader is stored transiently until the worker resolves the session, then wiped.
	CookieHeader string    `json:"cookie_header,omitempty"`
	SubmittedAt  time.Time `json:"submitted_at"`
}

type SessionCacheRecord struct {
	SessionKey   string
	OldUserID    string
	Username     string
	DisplayName  string
	OldContestID string
	ProblemsJSON string
	ExpiresAt    time.Time
}

// EventRecord is a persisted outbox row.
type EventRecord struct {
	ID              int64
	OldSubmissionID string
	OldContestID    string
	Payload         SubmissionEvent
	Status          Status
	Attempts        int
	NextRetryAt     time.Time
	LastError       string
	NewSubmissionID string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type UserMappingRecord struct {
	OldUserID   string
	NewUserID   string
	Username    string
	DisplayName string
}

type StatusSummary struct {
	Counts        map[Status]int `json:"counts"`
	RecentErrors  []ErrorSummary `json:"recent_errors"`
	TotalEvents   int            `json:"total_events"`
	OldestPending *time.Time     `json:"oldest_pending,omitempty"`
}

type ErrorSummary struct {
	ID              int64     `json:"id"`
	OldSubmissionID string    `json:"old_submission_id"`
	OldContestID    string    `json:"old_contest_id"`
	Status          Status    `json:"status"`
	Attempts        int       `json:"attempts"`
	LastError       string    `json:"last_error"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type Store struct {
	db *sql.DB
}

func Open(path string) (*Store, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)", path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %q: %w", path, err)
	}
	db.SetMaxOpenConns(1)
	if err := migrate(db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func migrate(db *sql.DB) error {
	const schema = `
CREATE TABLE IF NOT EXISTS events (
	id                INTEGER PRIMARY KEY AUTOINCREMENT,
	old_submission_id TEXT NOT NULL UNIQUE,
	old_contest_id    TEXT NOT NULL,
	payload_json      TEXT NOT NULL,
	status            TEXT NOT NULL,
	attempts          INTEGER NOT NULL DEFAULT 0,
	next_retry_at     TEXT NOT NULL,
	last_error        TEXT NOT NULL DEFAULT '',
	new_submission_id TEXT NOT NULL DEFAULT '',
	created_at        TEXT NOT NULL,
	updated_at        TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_events_status_retry ON events (status, next_retry_at, id);
CREATE INDEX IF NOT EXISTS idx_events_contest_status ON events (old_contest_id, status);

CREATE TABLE IF NOT EXISTS problem_mappings (
	old_contest_id TEXT NOT NULL,
	old_problem_id TEXT NOT NULL,
	new_problem_id TEXT NOT NULL,
	letter         TEXT NOT NULL DEFAULT '',
	updated_at     TEXT NOT NULL,
	PRIMARY KEY (old_contest_id, old_problem_id)
);

CREATE TABLE IF NOT EXISTS user_mappings (
	old_user_id  TEXT PRIMARY KEY,
	new_user_id  TEXT NOT NULL,
	username     TEXT NOT NULL DEFAULT '',
	display_name TEXT NOT NULL DEFAULT '',
	updated_at   TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_user_mappings_new_id ON user_mappings (new_user_id);

CREATE TABLE IF NOT EXISTS session_cache (
	session_key    TEXT PRIMARY KEY,
	old_user_id    TEXT NOT NULL,
	username       TEXT NOT NULL DEFAULT '',
	display_name   TEXT NOT NULL DEFAULT '',
	old_contest_id TEXT NOT NULL DEFAULT '',
	problems_json  TEXT NOT NULL DEFAULT '{}',
	expires_at     TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS reconcile_alerts (
	alert_key   TEXT PRIMARY KEY,
	fingerprint TEXT NOT NULL,
	sent_at     TEXT NOT NULL
);
`
	if _, err := db.Exec(schema); err != nil {
		return fmt.Errorf("migrate sqlite schema: %w", err)
	}
	return nil
}

// Enqueue persists a new submission event. Returns (id, created=false, nil) if old_submission_id already exists.
func (s *Store) Enqueue(ctx context.Context, ev SubmissionEvent) (int64, bool, error) {
	payload, err := json.Marshal(ev)
	if err != nil {
		return 0, false, fmt.Errorf("marshal submission event: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	res, err := s.db.ExecContext(ctx, `
INSERT INTO events (
	old_submission_id, old_contest_id, payload_json, status,
	attempts, next_retry_at, last_error, new_submission_id, created_at, updated_at
) VALUES (?, ?, ?, ?, 0, ?, '', '', ?, ?)
ON CONFLICT(old_submission_id) DO NOTHING
`, ev.OldSubmissionID, ev.OldContestID, string(payload), string(StatusPending), now, now, now)
	if err != nil {
		return 0, false, fmt.Errorf("insert event: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return 0, false, err
	}
	if affected == 0 {
		var existingID int64
		if err := s.db.QueryRowContext(ctx, `SELECT id FROM events WHERE old_submission_id = ?`, ev.OldSubmissionID).Scan(&existingID); err != nil {
			return 0, false, fmt.Errorf("lookup duplicate event: %w", err)
		}
		return existingID, false, nil
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, false, err
	}
	return id, true, nil
}

// ListDue returns pending and needs_mapping events whose next_retry_at <= now, ordered FIFO by id.
func (s *Store) ListDue(ctx context.Context, now time.Time, limit int) ([]EventRecord, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, old_submission_id, old_contest_id, payload_json, status,
       attempts, next_retry_at, last_error, new_submission_id, created_at, updated_at
FROM events
WHERE status IN (?, ?) AND next_retry_at <= ?
ORDER BY id ASC
LIMIT ?
`, string(StatusPending), string(StatusNeedsMapping), now.UTC().Format(time.RFC3339Nano), limit)
	if err != nil {
		return nil, fmt.Errorf("query due events: %w", err)
	}
	defer rows.Close()
	return scanEvents(rows)
}

func (s *Store) UpdatePayload(ctx context.Context, id int64, ev SubmissionEvent) error {
	payload, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err = s.db.ExecContext(ctx, `
UPDATE events
SET old_contest_id = ?, payload_json = ?, updated_at = ?
WHERE id = ?
`, ev.OldContestID, string(payload), now, id)
	return err
}

func (s *Store) GetSessionCache(ctx context.Context, sessionKey string, now time.Time) (SessionCacheRecord, bool, error) {
	var rec SessionCacheRecord
	var expiresRaw string
	err := s.db.QueryRowContext(ctx, `
SELECT session_key, old_user_id, username, display_name, old_contest_id, problems_json, expires_at
FROM session_cache WHERE session_key = ?
`, sessionKey).Scan(&rec.SessionKey, &rec.OldUserID, &rec.Username, &rec.DisplayName, &rec.OldContestID, &rec.ProblemsJSON, &expiresRaw)
	if errors.Is(err, sql.ErrNoRows) {
		return SessionCacheRecord{}, false, nil
	}
	if err != nil {
		return SessionCacheRecord{}, false, err
	}
	rec.ExpiresAt, _ = time.Parse(time.RFC3339Nano, expiresRaw)
	if !rec.ExpiresAt.After(now) {
		return SessionCacheRecord{}, false, nil
	}
	return rec, true, nil
}

func (s *Store) SaveSessionCache(ctx context.Context, rec SessionCacheRecord) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO session_cache (session_key, old_user_id, username, display_name, old_contest_id, problems_json, expires_at)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(session_key) DO UPDATE
SET old_user_id = excluded.old_user_id, username = excluded.username,
    display_name = excluded.display_name, old_contest_id = excluded.old_contest_id,
    problems_json = excluded.problems_json, expires_at = excluded.expires_at
`, rec.SessionKey, rec.OldUserID, rec.Username, rec.DisplayName, rec.OldContestID, rec.ProblemsJSON, rec.ExpiresAt.UTC().Format(time.RFC3339Nano))
	return err
}

func (s *Store) MarkDelivered(ctx context.Context, id int64, newSubmissionID string) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.db.ExecContext(ctx, `
UPDATE events
SET status = ?, new_submission_id = ?, last_error = '', attempts = attempts + 1, updated_at = ?
WHERE id = ?
`, string(StatusDelivered), newSubmissionID, now, id)
	return err
}

func (s *Store) ScheduleRetry(ctx context.Context, id int64, status Status, nextRetryAt time.Time, lastErr string) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.db.ExecContext(ctx, `
UPDATE events
SET status = ?, attempts = attempts + 1, next_retry_at = ?, last_error = ?, updated_at = ?
WHERE id = ?
`, string(status), nextRetryAt.UTC().Format(time.RFC3339Nano), lastErr, now, id)
	return err
}

func (s *Store) MarkTerminal(ctx context.Context, id int64, status Status, lastErr string) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.db.ExecContext(ctx, `
UPDATE events
SET status = ?, attempts = attempts + 1, last_error = ?, updated_at = ?
WHERE id = ?
`, string(status), lastErr, now, id)
	return err
}

// Replay re-queues failed and/or needs_mapping events immediately.
func (s *Store) Replay(ctx context.Context, statuses []Status) (int64, error) {
	if len(statuses) == 0 {
		statuses = []Status{StatusFailed, StatusNeedsMapping}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var total int64
	for _, st := range statuses {
		res, err := s.db.ExecContext(ctx, `
UPDATE events
SET status = ?, next_retry_at = ?, updated_at = ?
WHERE status = ?
`, string(StatusPending), now, now, string(st))
		if err != nil {
			return total, fmt.Errorf("replay %s: %w", st, err)
		}
		n, _ := res.RowsAffected()
		total += n
	}
	return total, nil
}

func (s *Store) GetProblemMapping(ctx context.Context, oldContestID, oldProblemID string) (string, bool, error) {
	var newID string
	err := s.db.QueryRowContext(ctx, `
SELECT new_problem_id FROM problem_mappings WHERE old_contest_id = ? AND old_problem_id = ?
`, oldContestID, oldProblemID).Scan(&newID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return newID, true, nil
}

func (s *Store) GetProblemMappingByNewID(ctx context.Context, oldContestID, newProblemID string) (oldProblemID string, ok bool, err error) {
	err = s.db.QueryRowContext(ctx, `
SELECT old_problem_id FROM problem_mappings WHERE old_contest_id = ? AND new_problem_id = ? LIMIT 1
`, oldContestID, newProblemID).Scan(&oldProblemID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return oldProblemID, true, nil
}

func (s *Store) SaveProblemMapping(ctx context.Context, oldContestID, oldProblemID, newProblemID, letter string) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.db.ExecContext(ctx, `
INSERT INTO problem_mappings (old_contest_id, old_problem_id, new_problem_id, letter, updated_at)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(old_contest_id, old_problem_id) DO UPDATE
SET new_problem_id = excluded.new_problem_id, letter = excluded.letter, updated_at = excluded.updated_at
`, oldContestID, oldProblemID, newProblemID, letter, now)
	return err
}

func (s *Store) GetUserMapping(ctx context.Context, oldUserID string) (UserMappingRecord, bool, error) {
	var rec UserMappingRecord
	err := s.db.QueryRowContext(ctx, `
SELECT old_user_id, new_user_id, username, display_name FROM user_mappings WHERE old_user_id = ?
`, oldUserID).Scan(&rec.OldUserID, &rec.NewUserID, &rec.Username, &rec.DisplayName)
	if errors.Is(err, sql.ErrNoRows) {
		return UserMappingRecord{}, false, nil
	}
	if err != nil {
		return UserMappingRecord{}, false, err
	}
	return rec, true, nil
}

func (s *Store) GetUserMappingByNewID(ctx context.Context, newUserID string) (UserMappingRecord, bool, error) {
	var rec UserMappingRecord
	err := s.db.QueryRowContext(ctx, `
SELECT old_user_id, new_user_id, username, display_name FROM user_mappings WHERE new_user_id = ? LIMIT 1
`, newUserID).Scan(&rec.OldUserID, &rec.NewUserID, &rec.Username, &rec.DisplayName)
	if errors.Is(err, sql.ErrNoRows) {
		return UserMappingRecord{}, false, nil
	}
	if err != nil {
		return UserMappingRecord{}, false, err
	}
	return rec, true, nil
}

func (s *Store) SaveUserMapping(ctx context.Context, rec UserMappingRecord) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.db.ExecContext(ctx, `
INSERT INTO user_mappings (old_user_id, new_user_id, username, display_name, updated_at)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(old_user_id) DO UPDATE
SET new_user_id = excluded.new_user_id, username = excluded.username,
    display_name = excluded.display_name, updated_at = excluded.updated_at
`, rec.OldUserID, rec.NewUserID, rec.Username, rec.DisplayName, now)
	return err
}

func (s *Store) Summary(ctx context.Context, recentLimit int) (StatusSummary, error) {
	out := StatusSummary{
		Counts: map[Status]int{
			StatusPending:      0,
			StatusDelivered:    0,
			StatusFailed:       0,
			StatusNeedsMapping: 0,
			StatusIgnored:      0,
		},
	}
	rows, err := s.db.QueryContext(ctx, `SELECT status, COUNT(*) FROM events GROUP BY status`)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var st string
		var cnt int
		if err := rows.Scan(&st, &cnt); err != nil {
			return out, err
		}
		out.Counts[Status(st)] = cnt
		out.TotalEvents += cnt
	}
	if err := rows.Err(); err != nil {
		return out, err
	}

	var oldest string
	err = s.db.QueryRowContext(ctx, `SELECT created_at FROM events WHERE status IN (?, ?) ORDER BY id ASC LIMIT 1`,
		string(StatusPending), string(StatusNeedsMapping)).Scan(&oldest)
	if err == nil && oldest != "" {
		if t, parseErr := time.Parse(time.RFC3339Nano, oldest); parseErr == nil {
			out.OldestPending = &t
		}
	} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return out, err
	}

	errRows, err := s.db.QueryContext(ctx, `
SELECT id, old_submission_id, old_contest_id, status, attempts, last_error, updated_at
FROM events
WHERE last_error != ''
ORDER BY updated_at DESC
LIMIT ?
`, recentLimit)
	if err != nil {
		return out, err
	}
	defer errRows.Close()
	for errRows.Next() {
		var item ErrorSummary
		var st, updated string
		if err := errRows.Scan(&item.ID, &item.OldSubmissionID, &item.OldContestID, &st, &item.Attempts, &item.LastError, &updated); err != nil {
			return out, err
		}
		item.Status = Status(st)
		item.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
		out.RecentErrors = append(out.RecentErrors, item)
	}
	return out, nil
}

// ShouldSendAlert returns true if this alertKey has not been sent with the same fingerprint before,
// and records the new fingerprint.
func (s *Store) ShouldSendAlert(ctx context.Context, alertKey, fingerprint string) (bool, error) {
	var existing string
	err := s.db.QueryRowContext(ctx, `SELECT fingerprint FROM reconcile_alerts WHERE alert_key = ?`, alertKey).Scan(&existing)
	if err == nil && existing == fingerprint {
		return false, nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err = s.db.ExecContext(ctx, `
INSERT INTO reconcile_alerts (alert_key, fingerprint, sent_at) VALUES (?, ?, ?)
ON CONFLICT(alert_key) DO UPDATE SET fingerprint = excluded.fingerprint, sent_at = excluded.sent_at
`, alertKey, fingerprint, now)
	if err != nil {
		return false, err
	}
	return true, nil
}

// ClearAlert removes a previously recorded alert key (e.g. when a mismatch or missing mapping resolves itself).
func (s *Store) ClearAlert(ctx context.Context, alertKey string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM reconcile_alerts WHERE alert_key = ?`, alertKey)
	return err
}

func scanEvents(rows *sql.Rows) ([]EventRecord, error) {
	var out []EventRecord
	for rows.Next() {
		var rec EventRecord
		var payloadRaw, st, nextRetry, created, updated string
		if err := rows.Scan(
			&rec.ID, &rec.OldSubmissionID, &rec.OldContestID, &payloadRaw, &st,
			&rec.Attempts, &nextRetry, &rec.LastError, &rec.NewSubmissionID, &created, &updated,
		); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(payloadRaw), &rec.Payload); err != nil {
			return nil, fmt.Errorf("unmarshal event %d payload: %w", rec.ID, err)
		}
		rec.Status = Status(st)
		rec.NextRetryAt, _ = time.Parse(time.RFC3339Nano, nextRetry)
		rec.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		rec.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
		out = append(out, rec)
	}
	return out, rows.Err()
}
