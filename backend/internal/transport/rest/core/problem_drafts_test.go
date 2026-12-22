package core

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"uuid"

	corev1 "github.com/brawler2011/gate/backend/contracts/core/v1"
	"github.com/brawler2011/gate/backend/internal/access"
	"github.com/brawler2011/gate/backend/internal/access/accesstest"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	"github.com/brawler2011/gate/backend/internal/problems"
	model "github.com/brawler2011/gate/backend/internal/problems/model"
	"github.com/brawler2011/gate/backend/internal/transport/middleware"
	"github.com/stretchr/testify/require"
)

// Fill every reachable field so model additions are covered automatically; recursive types nest once.
func fill(v reflect.Value, n *int) {
	*n++
	switch v.Kind() {
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		fill(v.Elem(), n)
	case reflect.Struct:
		for i := range v.NumField() {
			if f := v.Field(i); f.Kind() == reflect.Slice && f.Type().Elem() == v.Type() {
				f.Set(reflect.MakeSlice(f.Type(), 0, 0))
				continue
			}
			fill(v.Field(i), n)
		}
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		fill(v.Index(0), n)
	case reflect.Map:
		v.Set(reflect.MakeMap(v.Type()))
		key, elem := reflect.New(v.Type().Key()).Elem(), reflect.New(v.Type().Elem()).Elem()
		fill(key, n)
		fill(elem, n)
		v.SetMapIndex(key, elem)
	case reflect.Array:
		for i := range v.Len() {
			v.Index(i).SetUint(uint64(*n + i)) //nolint:gosec // small test values
		}
	case reflect.String:
		v.SetString("text")
	case reflect.Int, reflect.Int32, reflect.Int64:
		v.SetInt(int64(*n * 100))
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Float64:
		v.SetFloat(float64(*n) + 0.5)
	default:
		panic("fill: unsupported kind " + v.Kind().String())
	}
}

// Every draft field must round-trip through the contract to survive a workshop save.
func TestDraftSurvivesContractRoundTrip(t *testing.T) {
	var d model.Draft
	n := 0
	fill(reflect.ValueOf(&d).Elem(), &n)
	d.Type, d.Grading = "standard", "points"
	// Input.Key is a server-managed internal not exposed in the draft API contract.
	d.Testset.Aggregate = "min"
	d.Tests[0].Input.Mode = "generator"
	d.Tests[0].Input.Key = ""
	d.Tests[0].Answer.Mode = "generated"

	contract := draftToContract(d)
	back, err := draftFromContract(contract)
	require.NoError(t, err)
	require.Equal(t, d, *back)
}

type draftObjectFixture struct {
	problems.DraftRepository
	problems.DraftObjectStore
	draft model.Draft
	body  string
}

func (f draftObjectFixture) GetProblemById(_ context.Context, id uuid.UUID) (model.Problem, error) {
	return model.Problem{ID: id}, nil
}

func (f draftObjectFixture) GetDraft(context.Context, uuid.UUID) (model.Draft, error) {
	return f.draft, nil
}

func (f draftObjectFixture) GetObject(context.Context, uuid.UUID) (model.StoredObject, error) {
	return model.StoredObject{SHA256: "draft-object-hash"}, nil
}

func (f draftObjectFixture) DownloadFile(context.Context, string, string, *string) (io.ReadCloser, string, error) {
	return io.NopCloser(strings.NewReader(f.body)), "application/octet-stream", nil
}

func TestDraftObjectMediaType(t *testing.T) {
	id, objectID, actor := uuid.New(), uuid.New(), uuid.New()
	loader := &accesstest.Loader{Problems: map[uuid.UUID]access.ProblemFacts{id: {ID: id}}}
	loader.Grant(id, actor, string(accessmodel.ProblemOwner))

	for _, tc := range []struct{ name, body, contentType string }{
		{"polygon.SVG", `<svg xmlns="http://www.w3.org/2000/svg"/>`, "image/svg+xml"},
		{"statement.pdf", "%PDF-1.7", "application/pdf"},
		{"notes.html", "<html></html>", "application/octet-stream"},
		{"", "1 2", "application/octet-stream"},
	} {
		t.Run(tc.contentType+"/"+tc.name, func(t *testing.T) {
			f := &draftObjectFixture{body: tc.body}
			if tc.name != "" {
				f.draft.Assets = []model.DraftAsset{{Name: tc.name, ObjectID: objectID}}
			} else {
				f.draft.Tests = []model.DraftTest{{Input: model.DraftInput{ObjectID: &objectID}}}
			}
			uc := &problems.DraftUseCase{Repo: f, Store: f, Problems: f, Access: loader}
			server, err := corev1.NewServer(NewCoreServer(Services{ProblemDrafts: uc}, false), middleware.NewSecurityHandler(DefaultRequestBodyLimit, nil, nil))
			require.NoError(t, err)
			req := httptest.NewRequest(http.MethodGet, "/problems/"+id.String()+"/draft/objects/"+objectID.String(), nil)
			req = req.WithContext(accessmodel.WithUser(req.Context(), accessmodel.User{Id: actor, Role: accessmodel.UserRoleUser}))
			res := httptest.NewRecorder()
			server.ServeHTTP(res, req)
			require.Equal(t, http.StatusOK, res.Code, res.Body.String())
			require.Equal(t, tc.contentType, res.Header().Get("Content-Type"))
			require.Equal(t, statementAssetPolicy, res.Header().Get("Content-Security-Policy"))
			require.Equal(t, tc.body, res.Body.String())
		})
	}
}
