package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"uuid"

	api "github.com/brawler2011/gate/backend/contracts/core/v1"
	"github.com/brawler2011/gate/backend/pkg/formats/gfmt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func run(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var output bytes.Buffer
	c := command()
	c.SetArgs(args)
	c.SetOut(&output)
	c.SetErr(&output)
	err := c.ExecuteContext(t.Context())
	return output.String(), err
}

func success(t *testing.T, args ...string) string {
	t.Helper()
	out, err := run(t, args...)
	require.NoError(t, err, out)
	return out
}

func server(t *testing.T, mux *http.ServeMux) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("AppData", dir)
	mux.HandleFunc("GET /api/users/me", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(&api.GetUserResponseModel{User: api.UserModel{Kind: api.UserKindPersonal, Username: "alice", ID: uuid.New()}})
	})
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer gate_test" {
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(&api.Problem{Status: 403, Code: "forbidden", Title: "Invalid credentials"})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(s.Close)
	success(t, "auth", "login", "--url", s.URL+"/", "--token", "gate_test")
	return s.URL
}

func TestAuth(t *testing.T) {
	url := server(t, http.NewServeMux())
	dir, err := os.UserConfigDir()
	require.NoError(t, err)
	file := filepath.Join(dir, "gate", "config.yaml")
	info, err := os.Stat(file)
	require.NoError(t, err)
	require.Equal(t, fs.FileMode(0600), info.Mode().Perm())
	_, err = run(t, "auth", "login", "--url", url, "--token", "gate_invalid")
	require.Error(t, err)
	out := success(t, "auth", "status")
	require.Contains(t, out, "alice")
	require.Contains(t, out, url)
	require.Contains(t, out, file)
	require.NotContains(t, out, "gate_test")
	success(t, "auth", "logout")
	require.NoFileExists(t, file)
	_, err = run(t, "auth", "status")
	require.Error(t, err)
}

func TestInitValidate(t *testing.T) {
	dir := t.TempDir()
	success(t, "problem", "init", dir)
	p, err := gfmt.Read(os.DirFS(dir))
	require.NoError(t, err)
	require.NotEmpty(t, p.MainSolution)
	require.JSONEq(t, `{"valid":true}`, success(t, "problem", "validate", dir, "--json"))
	require.NoError(t, os.Remove(filepath.Join(dir, p.MainSolution)))
	out, err := run(t, "problem", "validate", "--json", dir)
	require.Error(t, err)
	require.JSONEq(t, `{"valid":false,"error":"problem.yaml: missing file solutions/main.cpp"}`, out)
	_, err = run(t, "problem", "init", dir)
	require.ErrorContains(t, err, "--force")
	require.NoFileExists(t, filepath.Join(dir, p.MainSolution))
	success(t, "problem", "init", dir, "--force")
	success(t, "problem", "validate", dir)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "problem.yaml"), []byte("format_version: 2"), 0600))
	_, err = run(t, "problem", "validate", dir)
	require.ErrorContains(t, err, "unsupported gfmt")
}

func draft(id uuid.UUID, revision int64) *api.ProblemDraft {
	d := &api.ProblemDraft{ProblemID: id, Revision: revision, Title: "A + B", Type: "standard", Grading: "pass-fail", MemoryLimitMB: 256, Testset: api.ProblemDraftGroup{Aggregate: "sum", Feedback: "complete"}}
	d.TimeLimitMs.SetTo(1000)
	d.TimeRule.SetToNull()
	d.Checker.SetToNull()
	d.Interactor.SetToNull()
	d.MainSolution.SetToNull()
	d.MaxScore.SetToNull()
	return d
}

func TestPullEditPush(t *testing.T) {
	source := t.TempDir()
	success(t, "problem", "init", source)
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	require.NoError(t, writer.AddFS(os.DirFS(source)))
	require.NoError(t, writer.Close())
	id := uuid.New()
	base := "/api/problems/" + id.String() + "/draft"
	mux := http.NewServeMux()
	var revision atomic.Int64
	revision.Store(7)
	mux.HandleFunc("GET "+base, func(w http.ResponseWriter, _ *http.Request) {
		assert.NoError(t, json.NewEncoder(w).Encode(draft(id, revision.Load())))
	})
	mux.HandleFunc("GET "+base+"/export", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/zip")
		_, _ = w.Write(archive.Bytes())
	})
	const edit = "Compute a different sum."
	mux.HandleFunc("PUT "+base+"/import", func(w http.ResponseWriter, r *http.Request) {
		f, header, err := r.FormFile("package")
		if !assert.NoError(t, err) {
			return
		}
		defer f.Close()
		z, err := zip.NewReader(f, header.Size)
		if !assert.NoError(t, err) {
			return
		}
		data, err := fs.ReadFile(z, "statements/en/legend.tex")
		assert.NoError(t, err)
		assert.Equal(t, edit, string(data))
		for _, name := range []string{".gate.yaml", ".git/config", "tests/.DS_Store"} {
			_, err := fs.Stat(z, name)
			assert.ErrorIs(t, err, fs.ErrNotExist)
		}
		expected, err := strconv.ParseInt(r.URL.Query().Get("expected_revision"), 10, 64)
		if !assert.NoError(t, err) {
			return
		}
		if !revision.CompareAndSwap(expected, expected+1) {
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusConflict)
			_ = json.NewEncoder(w).Encode(&api.Problem{Status: 409, Code: "stale_revision", Title: "Stale revision"})
			return
		}
		assert.NoError(t, json.NewEncoder(w).Encode(draft(id, revision.Load())))
	})
	url := server(t, mux)
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, ".git"), 0700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".git/config"), []byte("private"), 0600))
	_, err := run(t, "problem", "pull", id.String(), dir)
	require.ErrorContains(t, err, "--force")
	success(t, "problem", "pull", id.String(), dir, "--force")
	require.FileExists(t, filepath.Join(dir, ".git/config"))
	checkLink := func(rev int64) {
		t.Helper()
		got, err := readLink(dir)
		require.NoError(t, err)
		require.Equal(t, link{url, id, rev}, got)
	}
	checkLink(7)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "statements/en/legend.tex"), []byte(edit), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "tests/.DS_Store"), nil, 0600))
	success(t, "problem", "push", dir)
	checkLink(8)
	revision.Store(10)
	_, err = run(t, "problem", "push", dir)
	require.ErrorContains(t, err, "gate problem pull")
	require.ErrorContains(t, err, "--force")
	checkLink(8)
	success(t, "problem", "push", "--force", dir)
	checkLink(11)
	revision.Store(12)
	success(t, "problem", "pull", dir)
	checkLink(12)
	fresh := t.TempDir()
	success(t, "problem", "init", fresh)
	require.NoError(t, os.WriteFile(filepath.Join(fresh, "statements/en/legend.tex"), []byte(edit), 0600))
	success(t, "problem", "push", fresh, "--problem-id", id.String())
	linked, err := readLink(fresh)
	require.NoError(t, err)
	require.Equal(t, link{url, id, 13}, linked)
}

func TestBuild(t *testing.T) {
	for _, state := range []api.ProblemBuildState{"succeeded", "failed", "cancelled"} {
		t.Run(string(state), func(t *testing.T) {
			id, buildID := uuid.New(), uuid.New()
			mux := http.NewServeMux()
			var polls atomic.Int32
			base := "/api/problems/" + id.String()
			mux.HandleFunc("POST "+base+"/packages/build", func(w http.ResponseWriter, r *http.Request) {
				var req api.BuildProblemPackageReq
				assert.NoError(t, json.NewDecoder(r.Body).Decode(&req))
				assert.Equal(t, int64(7), req.ExpectedRevision)
				w.WriteHeader(http.StatusAccepted)
				_ = json.NewEncoder(w).Encode(&api.ProblemBuildAccepted{BuildID: buildID})
			})
			mux.HandleFunc("GET "+base+"/builds/"+buildID.String(), func(w http.ResponseWriter, _ *http.Request) {
				b := &api.ProblemBuild{ID: buildID, ProblemID: id, State: state}
				b.Diagnostic.SetToNull()
				b.FinishedAt.SetToNull()
				b.ProgramTests = []api.ProblemBuildProgramTest{{ID: uuid.New(), Verdict: "valid", Points: api.NilFloat64{Null: true}}}
				if polls.Add(1) == 1 {
					b.State = "running"
				} else if state == "failed" {
					assert.NoError(t, json.Unmarshal([]byte(`{"stage":"validator","test":4,"kind":"author","message":"unexpected EOF","truncated":true}`), &b.Diagnostic))
				}
				assert.NoError(t, json.NewEncoder(w).Encode(b))
			})
			dir := t.TempDir()
			require.NoError(t, saveYAML(filepath.Join(dir, linkFile), link{server(t, mux), id, 7}))
			out := success(t, "problem", "build", dir, "--watch=false")
			require.Contains(t, out, buildID.String())
			require.Zero(t, polls.Load())
			out, err := run(t, "problem", "build", dir, "--watch")
			require.Contains(t, out, "running")
			require.Contains(t, out, "Program tests completed: 1")
			switch state {
			case "succeeded":
				require.NoError(t, err)
				require.Contains(t, out, "succeeded")
			case "failed":
				require.ErrorContains(t, err, "validator test 4 (author): unexpected EOF [truncated]")
			case "cancelled":
				require.ErrorContains(t, err, "cancelled")
			}
		})
	}
}

func TestPreview(t *testing.T) {
	id := uuid.New()
	mux := http.NewServeMux()
	base := "/api/problems/" + id.String() + "/draft/statement-preview"
	mux.HandleFunc("POST "+base, func(w http.ResponseWriter, r *http.Request) {
		var s api.ProblemDraftStatement
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&s))
		assert.Equal(t, "fr", s.Language)
		assert.Equal(t, "Addition", s.Legend)
		_ = json.NewEncoder(w).Encode(&api.StatementPreview{HTML: api.StatementPreviewHTML{"legend": "<p>Addition</p>"}, Samples: []api.ProblemSampleModel{{Input: "<x>", Output: "3"}}})
	})
	mux.HandleFunc("POST "+base+".pdf", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/pdf")
		fmt.Fprint(w, "%PDF-test")
	})
	dir := t.TempDir()
	success(t, "problem", "init", dir)
	require.NoError(t, saveYAML(filepath.Join(dir, linkFile), link{server(t, mux), id, 2}))
	require.NoError(t, os.Mkdir(filepath.Join(dir, "statements/fr"), 0700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "statements/fr/legend.tex"), []byte("Addition"), 0600))
	out := success(t, "problem", "preview", dir, "--lang", "fr")
	require.Contains(t, out, "<p>Addition</p>")
	require.Contains(t, out, "&lt;x&gt;")
	path := filepath.Join(t.TempDir(), "preview.pdf")
	out = success(t, "problem", "preview", dir, "--format", "pdf", "--output", path)
	require.Contains(t, out, fmt.Sprintf("Wrote %s (%d bytes)", path, len("%PDF-test")))
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "%PDF-test", string(data))
}

func TestPullRejectsChangedSnapshot(t *testing.T) {
	id := uuid.New()
	base := "/api/problems/" + id.String() + "/draft"
	mux := http.NewServeMux()
	var revision atomic.Int64
	revision.Store(1)
	mux.HandleFunc("GET "+base, func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(draft(id, revision.Load()))
	})
	mux.HandleFunc("GET "+base+"/export", func(w http.ResponseWriter, _ *http.Request) {
		revision.Add(1)
		w.Header().Set("Content-Type", "application/zip")
	})
	dir := t.TempDir()
	success(t, "problem", "init", dir)
	require.NoError(t, saveYAML(filepath.Join(dir, linkFile), link{server(t, mux), id, 1}))
	_, err := run(t, "problem", "pull", dir)
	require.ErrorContains(t, err, "draft changed")
	success(t, "problem", "validate", dir)
	l, err := readLink(dir)
	require.NoError(t, err)
	require.Equal(t, int64(1), l.Revision)
}

func TestPullRejectsUnsafeArchive(t *testing.T) {
	dir := t.TempDir()
	success(t, "problem", "init", dir)
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	for _, name := range []string{"problem.yaml", "../escaped"} {
		file, err := writer.Create(name)
		require.NoError(t, err)
		_, err = file.Write([]byte("format_version: 1.0"))
		require.NoError(t, err)
	}
	require.NoError(t, writer.Close())
	require.Error(t, unpack(dir, bytes.NewReader(archive.Bytes()), link{}, true))
	require.NoFileExists(t, filepath.Join(dir, "escaped"))
	success(t, "problem", "validate", dir)
}

func TestVersion(t *testing.T) {
	origVersion, origCommit, origDate := version, commit, date
	t.Cleanup(func() {
		version, commit, date = origVersion, origCommit, origDate
	})

	version, commit, date = "dev", "", ""
	require.Equal(t, "gate version dev\n", success(t, "version"))
	require.Equal(t, "gate version dev\n", success(t, "--version"))

	version, commit, date = "1.2.3", "abc1234", "2026-12-19T20:00:00Z"
	want := "gate version 1.2.3 (commit abc1234, built 2026-12-19T20:00:00Z)\n"
	require.Equal(t, want, success(t, "version"))
	require.Equal(t, want, success(t, "--version"))
}
