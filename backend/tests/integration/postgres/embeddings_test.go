//go:build integration

package postgres_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	access "github.com/brawler2011/gate/backend/internal/access/model"
	"github.com/brawler2011/gate/backend/internal/postgres"
	"github.com/brawler2011/gate/backend/internal/problems"
	model "github.com/brawler2011/gate/backend/internal/problems/model"
	"github.com/brawler2011/gate/backend/pkg/encoder"
	"github.com/stretchr/testify/require"
)

func TestProblemEmbeddings(t *testing.T) {
	pool := getTestPool(t)
	ctx := t.Context()
	org := helperCreateOrg(t, ctx, pool, "vectors", "Vectors")
	owner := access.WithUser(ctx, access.User{Id: helperOrgOwner(t, ctx, pool, org), Role: access.UserRoleUser})
	repo := postgres.NewProblemsRepo(pool)
	create := func(title, body string) uuid.UUID {
		t.Helper()
		id := uuid.New()
		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		defer tx.Rollback(ctx)
		_, err = tx.Exec(ctx, "INSERT INTO problems(id,organization_id,visibility) VALUES ($1,$2,'public')", id, org)
		require.NoError(t, err)
		_, err = tx.Exec(ctx, "INSERT INTO problem_members(problem_id,user_id,role) VALUES($1,$2,'owner')", id, access.UserFromContext(owner).Id)
		require.NoError(t, err)
		_, err = tx.Exec(ctx, "INSERT INTO problem_drafts(problem_id,organization_id,title,type,grading,memory_limit_mb,search_body) VALUES($1,$2,$3,'standard','pass-fail',256,$4)", id, org, title, body)
		require.NoError(t, err)

		require.NoError(t, tx.Commit(ctx))

		return id
	}
	id := create("Roads", "old text")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		text, _ := io.ReadAll(r.Body)
		if string(text) == "title: Roads | text: old text" {
			// Commit an edit while the old embedding is in flight.
			if _, e := pool.Exec(ctx, "UPDATE problem_drafts SET search_body='count the lanterns' WHERE problem_id=$1", id); e != nil {
				t.Error(e)
			}
		}
		var vector [768]float32
		if strings.Contains(string(text), "lanterns") || strings.Contains(string(text), "фонари") {
			vector[0] = 1
		} else {
			vector[1] = 1
		}
		_ = json.NewEncoder(w).Encode(vector)
	}))
	defer server.Close()
	enc := encoder.New(server.URL)
	uc := problems.NewProblemsUseCase(repo, postgres.NewProblemTransactions(pool), postgres.NewOrganizationsRepo(pool), postgres.NewAccess(pool), postgres.NewPackagesRepo(pool), enc.Embed)
	index := func() {
		t.Helper()
		worked, e := uc.IndexNext(ctx)
		require.NoError(t, e)
		require.True(t, worked)
	}
	filter := model.ProblemsFilter{BankFilter: model.BankFilter{Semantic: true}, OrganizationID: &org, Search: "как посчитать фонари", Page: 1, PageSize: 10}
	index()
	stale, err := uc.ListProblems(owner, &filter)
	require.NoError(t, err)
	require.Empty(t, stale.Problems)
	index()
	second := create("Bridges", "crossing the river")
	fresh, err := uc.ListProblems(owner, &model.ProblemsFilter{OrganizationID: &org, Search: "Bridges"})
	require.NoError(t, err)
	require.Len(t, fresh.Problems, 1)
	require.Equal(t, second, fresh.Problems[0].ID)
	index()
	result, err := uc.ListProblems(owner, &filter)
	require.NoError(t, err)
	require.Len(t, result.Problems, 2)
	require.Equal(t, id, result.Problems[0].ID)
	require.True(t, result.Semantic)
	negative, err := uc.ListProblems(owner, &model.ProblemsFilter{OrganizationID: &org, Search: "рецепт приготовления борща"})
	require.NoError(t, err)
	require.Empty(t, negative.Problems)
	other := helperCreateOrg(t, ctx, pool, "outsiders", "Outsiders")
	outsider := access.WithUser(ctx, access.User{Id: helperOrgOwner(t, ctx, pool, other), Role: access.UserRoleUser})
	public, err := uc.ListProblems(outsider, &filter)
	require.NoError(t, err)
	require.Empty(t, public.Problems)
	_, err = pool.Exec(ctx, "UPDATE problem_drafts SET search_tags='{graphs}' WHERE problem_id=$1", id)
	require.NoError(t, err)
	worked, err := uc.IndexNext(ctx)
	require.NoError(t, err)
	require.False(t, worked)
	_, err = pool.Exec(ctx, "UPDATE problem_drafts SET title='New roads' WHERE problem_id=$1", id)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, "UPDATE problem_drafts SET title='New bridges' WHERE problem_id=$1", second)
	require.NoError(t, err)
	server.Close()
	filter.Search = "count the lanterns"
	result, err = uc.ListProblems(owner, &filter)
	require.NoError(t, err)
	require.False(t, result.Semantic)
	require.Len(t, result.Problems, 1)
	filter.Search = "lanterns"
	result, err = uc.ListProblems(owner, &filter)
	require.NoError(t, err)
	require.Len(t, result.Problems, 1)
	_, err = uc.IndexNext(ctx)
	require.Error(t, err)
	var pending bool
	require.NoError(t, pool.QueryRow(ctx, "SELECT embedding IS NULL FROM problem_embeddings WHERE problem_id=$1", id).Scan(&pending))
	require.True(t, pending)
	job, err := repo.PendingEmbedding(ctx)
	require.NoError(t, err)
	require.NotNil(t, job)
	require.Equal(t, second, job.ProblemID)
	job, err = repo.PendingEmbedding(ctx)
	require.NoError(t, err)
	require.Nil(t, job)
	_, err = pool.Exec(ctx, "UPDATE problem_embeddings SET available_at=now() WHERE problem_id=$1", id)
	require.NoError(t, err)
	job, err = repo.PendingEmbedding(ctx)
	require.NoError(t, err)
	require.Equal(t, id, job.ProblemID)
}
