//go:build integration && !benchmark

package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"uuid"

	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	identitymodel "github.com/brawler2011/gate/backend/internal/identity/model"
	"github.com/brawler2011/gate/backend/internal/submissions"
	submissionsmodel "github.com/brawler2011/gate/backend/internal/submissions/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

// Disable background and parallel work so query plans do not depend on timing.
var databaseCommand = []string{
	"postgres",
	"-c", "fsync=off", "-c", "synchronous_commit=off", "-c", "full_page_writes=off",
	"-c", "autovacuum=off", "-c", "max_parallel_workers_per_gather=0",
}

// Sequential-scan assertions watch only tables populated to production-like scale by the seed.
var queryWorkLargeTables = map[string]bool{
	"submissions":     true,
	"users":           true,
	"contest_members": true,
	"problem_builds":  true,
}

type statementRecorder struct {
	mu         sync.Mutex
	recording  bool
	statements []recordedStatement
}

type recordedStatement struct {
	sql  string
	args []any
}

func (r *statementRecorder) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.recording {
		r.statements = append(r.statements, recordedStatement{data.SQL, data.Args})
	}
	return ctx
}

func (r *statementRecorder) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func (r *statementRecorder) start() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.recording, r.statements = true, nil
}

func (r *statementRecorder) stop() []recordedStatement {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.recording = false
	return r.statements
}

type queryInvariants struct {
	maxStatements   int
	maxTransactions int
	maxSorts        int
	maxSeqScans     int
}

type workScenario struct {
	name       string
	write      bool
	invariants queryInvariants
	run        func(ctx context.Context, tx pgx.Tx) error
}

func TestQueryWork(t *testing.T) {
	ctx := context.Background()
	recorder := &statementRecorder{}
	config := migratedSchema(t)
	config.MaxConns, config.MinConns = 1, 1
	config.ConnConfig.Tracer = recorder
	pool, err := pgxpool.NewWithConfig(ctx, config)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	f := seedSubmissions(t, pool, 100000)
	fixtureExec(t, pool, "VACUUM ANALYZE")

	for _, scenario := range workScenarios(pool, f) {
		t.Run(scenario.name, func(t *testing.T) {
			stmts, txs, sorts, seqScans := measureScenario(t, pool, recorder, scenario)
			t.Logf("statements=%d transactions=%d sorts=%d seq_scans=%d", stmts, txs, sorts, seqScans)
			require.LessOrEqual(t, stmts, scenario.invariants.maxStatements, "too many SQL statements")
			require.LessOrEqual(t, txs, scenario.invariants.maxTransactions, "too many transactions")
			require.LessOrEqual(t, sorts, scenario.invariants.maxSorts, "unexpected Sort node in query plan")
			require.LessOrEqual(t, seqScans, scenario.invariants.maxSeqScans, "unexpected Seq Scan on large table")
		})
	}

	t.Run("Usecase/RejudgeBatch", func(t *testing.T) {
		// Rejudging many submissions must stay O(1) statements inside the transaction.
		adminID := uuid.New()
		_, err := pool.Exec(ctx, `INSERT INTO users (id, username, role, password_hash) VALUES ($1, $2, 'admin', 'hash')`, adminID, "rejudge_admin")
		require.NoError(t, err)
		uc := submissions.NewSubmissionsUseCase(NewSubmissionsRepo(pool), NewContestsRepo(pool), NewSubmissionTransactions(pool), NewAccess(pool), submissions.OutputsStore{})
		adminCtx := accessmodel.WithUser(ctx, accessmodel.User{Id: adminID, Role: accessmodel.UserRoleAdmin})

		recorder.start()
		rejudged, err := uc.RejudgeSubmissions(adminCtx, submissionsmodel.RejudgeFilter{ContestID: f.contest, UserID: &f.user})
		stmts := recorder.stop()
		require.NoError(t, err)
		require.Greater(t, rejudged, 10)
		sqlCount, txCount := countStatements(stmts)
		t.Logf("rejudged=%d statements=%d transactions=%d", rejudged, sqlCount, txCount)
		require.LessOrEqual(t, sqlCount, 6, "RejudgeSubmissions must batch ScheduleJobs and NotifyBatch")
		require.Equal(t, 1, txCount)
	})
}

func workScenarios(pool *pgxpool.Pool, f submissionBenchFixture) []workScenario {
	subs := NewSubmissionsRepo(pool)
	contests := NewContestsRepo(pool)
	users := NewUsersRepo(pool)
	creation := submissionsmodel.SubmissionCreation{
		Kind: submissionsmodel.KindContest, ContestId: f.contest, ProblemId: f.problem,
		UserId: f.user, Solution: strings.Repeat("print(1)\n", 32), Language: "python3",
	}
	order := submissionsmodel.SortOrderDesc
	filter := submissionsmodel.SubmissionsFilter{ContestId: &f.contest, PageSize: 50, Order: &order}
	return []workScenario{
		{
			name: "Submissions/Create", write: true,
			invariants: queryInvariants{maxStatements: 1, maxTransactions: 0, maxSorts: 0, maxSeqScans: 0},
			run: func(ctx context.Context, tx pgx.Tx) error {
				input := creation
				input.Solution += "# " + uuid.New().String()
				id, err := subs.WithTx(tx).CreateSubmission(ctx, &input)
				if err == nil && id == uuid.Nil() {
					err = errors.New("create returned nil ID")
				}
				return err
			},
		},
		{
			name: "Submissions/UpdateRevision", write: true,
			invariants: queryInvariants{maxStatements: 1, maxTransactions: 0, maxSorts: 0, maxSeqScans: 0},
			run: func(ctx context.Context, tx pgx.Tx) error {
				change, err := subs.WithTx(tx).UpdateSubmission(ctx, f.submission, &submissionsmodel.SubmissionUpdate{State: submissionsmodel.Accepted})
				if err == nil && change.Revision != 2 {
					err = fmt.Errorf("revision %d, want 2", change.Revision)
				}
				return err
			},
		},
		{
			name:       "Submissions/Get",
			invariants: queryInvariants{maxStatements: 1, maxTransactions: 0, maxSorts: 0, maxSeqScans: 0},
			run: func(ctx context.Context, _ pgx.Tx) error {
				sub, err := subs.GetSubmission(ctx, f.submission)
				if err == nil && sub.ID != f.submission {
					err = errors.New("unexpected submission")
				}
				return err
			},
		},
		{
			name:       "Submissions/Latest",
			invariants: queryInvariants{maxStatements: 1, maxTransactions: 0, maxSorts: 0, maxSeqScans: 0},
			run: func(ctx context.Context, _ pgx.Tx) error {
				items, nextCursor, err := subs.ListSubmissions(ctx, filter)
				if err == nil && (len(items) != 50 || nextCursor == nil) {
					err = errors.New("incomplete submission snapshot")
				}
				return err
			},
		},
		{
			name: "ScoreboardQueries/Contest",
			// ListContestParticipants hashes the full users/contest_members tables when the entire user base competes.
			invariants: queryInvariants{maxStatements: 2, maxTransactions: 0, maxSorts: 0, maxSeqScans: 2},
			run: func(ctx context.Context, _ pgx.Tx) error {
				return contestScoreboardQueries(ctx, contests, f)
			},
		},
		{
			name:       "ScoreboardQueries/User",
			invariants: queryInvariants{maxStatements: 1, maxTransactions: 0, maxSorts: 0, maxSeqScans: 0},
			run: func(ctx context.Context, _ pgx.Tx) error {
				return userScoreboardQueries(ctx, contests, f)
			},
		},
		{
			name: "Users/ListNoSearch",
			// CountUsersNoSearch scans users; ListUsersNoSearch must use users_created_at_idx (0 sorts).
			invariants: queryInvariants{maxStatements: 2, maxTransactions: 0, maxSorts: 0, maxSeqScans: 1},
			run: func(ctx context.Context, _ pgx.Tx) error {
				res, err := users.ListUsers(ctx, identitymodel.UsersListFilter{Page: 1, PageSize: 50})
				if err == nil && len(res.Users) == 0 {
					err = errors.New("empty users list")
				}
				return err
			},
		},
	}
}

func measureScenario(t *testing.T, pool *pgxpool.Pool, recorder *statementRecorder, scenario workScenario) (stmts, txs, sorts, seqScans int) {
	t.Helper()
	ctx := context.Background()
	for _, measured := range []bool{false, true} {
		func() {
			var tx pgx.Tx
			var explainer interface {
				Query(context.Context, string, ...any) (pgx.Rows, error)
			} = pool
			if scenario.write {
				var err error
				tx, err = pool.Begin(ctx)
				require.NoError(t, err)
				defer func() { require.NoError(t, tx.Rollback(ctx)) }()
				explainer = tx
			}
			recorder.start()
			require.NoError(t, scenario.run(ctx, tx), scenario.name)
			recorded := recorder.stop()
			if !measured {
				return
			}
			stmts, txs = countStatements(recorded)
			for _, st := range recorded {
				if isTransactionControl(st.sql) {
					continue
				}
				s, seq := explainPlanShape(t, explainer, st)
				sorts += s
				seqScans += seq
			}
		}()
	}
	if scenario.write {
		fixtureExec(t, pool, "VACUUM")
	}
	return stmts, txs, sorts, seqScans
}

func countStatements(recorded []recordedStatement) (stmts, txs int) {
	for _, st := range recorded {
		if isTransactionControl(st.sql) {
			if strings.HasPrefix(strings.ToLower(strings.TrimSpace(st.sql)), "begin") {
				txs++
			}
			continue
		}
		stmts++
	}
	return stmts, txs
}

func isTransactionControl(sql string) bool {
	word, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(sql)), " ")
	switch word {
	case "begin", "start", "commit", "end", "rollback", "savepoint", "release":
		return true
	}
	return false
}

// EXPLAIN without ANALYZE inspects plan shape without executing the statement.
func explainPlanShape(t *testing.T, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, statement recordedStatement) (sorts, seqScans int) {
	t.Helper()
	rows, err := q.Query(context.Background(), "EXPLAIN (FORMAT JSON) "+statement.sql, statement.args...)
	require.NoError(t, err)
	plans, err := pgx.CollectExactlyOneRow(rows, pgx.RowTo[[]struct {
		Plan planNode `json:"Plan"`
	}])
	require.NoError(t, err)
	var visit func(planNode)
	visit = func(node planNode) {
		switch node.NodeType {
		case "Sort", "Incremental Sort":
			sorts++
		case "Seq Scan":
			if queryWorkLargeTables[node.RelationName] {
				seqScans++
			}
		}
		for _, child := range node.Plans {
			visit(child)
		}
	}
	for _, plan := range plans {
		visit(plan.Plan)
	}
	return sorts, seqScans
}

type planNode struct {
	NodeType     string     `json:"Node Type"`
	RelationName string     `json:"Relation Name"`
	Plans        []planNode `json:"Plans"`
}
