package problems

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/access"
	"github.com/brawler2011/gate/backend/internal/access/accesstest"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	"github.com/brawler2011/gate/backend/internal/problems/archive"
	model "github.com/brawler2011/gate/backend/internal/problems/model"
	"github.com/brawler2011/gate/backend/internal/templates"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/brawler2011/gate/backend/pkg/formats/gfmt"
	"github.com/brawler2011/gate/backend/pkg/formats/spec"
	"github.com/brawler2011/gate/backend/pkg/points"
	"github.com/brawler2011/gate/backend/pkg/ziputil"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// Importing an exported draft gives the same draft apart from identifiers.
func TestExportRoundTrip(t *testing.T) {
	archives := map[string][]byte{}
	for _, template := range templates.ListBuiltinTemplates() {
		data, err := templates.GetBuiltinTemplateZip(template.ID)
		require.NoError(t, err)
		archives[template.ID] = data
	}
	packages, err := filepath.Glob("../../pkg/testdata/*/*")
	require.NoError(t, err)
	for _, dir := range packages {
		name := filepath.Base(filepath.Dir(dir)) + "/" + filepath.Base(dir)
		if name == "ejudge/contest" {
			continue // several problems, which TestEjudgeContestImport imports
		}
		archives[name] = zipDir(t, dir)
	}
	uc := newImportUseCase(t)
	for name, data := range archives {
		t.Run(name, func(t *testing.T) {
			first, err := uc.parseImport(context.Background(), bytes.NewReader(data), uuid.New())
			require.NoError(t, err)
			defer first.Close()
			first.draft.Tags = []string{"tree-dp", "bfs"}
			first.draft.Difficulty = new(1400)
			first.draft.Origin = &spec.Origin{Name: "Example", ID: "01", URL: "https://example.org/1"}
			second, err := uc.parseImport(context.Background(), bytes.NewReader(writeArchive(t, first, nil)), uuid.New())
			require.NoError(t, err)
			defer second.Close()
			require.Equal(t, first.draft.Metadata, second.draft.Metadata)
			require.Equal(t, normalized(first), normalized(second))
		})
	}
}

// A built package passes the judge's check and imports back as the draft, generated tests included.
func TestBuiltPackageImportsBackAsDraft(t *testing.T) {
	packages, err := filepath.Glob("../../pkg/testdata/*/*")
	require.NoError(t, err)
	for _, dir := range packages {
		name := filepath.Base(filepath.Dir(dir)) + "/" + filepath.Base(dir)
		if name == "ejudge/contest" {
			continue // several problems, which TestEjudgeContestImport imports
		}
		t.Run(name, func(t *testing.T) {
			plan, err := importDir(t, dir, nil)
			require.NoError(t, err)
			defer plan.Close()
			files := t.TempDir()
			built := map[uuid.UUID]archive.BuiltTest{}
			// Builds keep manual inputs and provided answers as they are and produce the rest.
			materialize := func(path string, object *uuid.UUID, produced string) {
				data := []byte(produced)
				if object != nil {
					r, err := plan.open(*object)
					require.NoError(t, err)
					data, err = io.ReadAll(r)
					require.NoError(t, err)
					require.NoError(t, r.Close())
				}
				require.NoError(t, os.WriteFile(path, data, 0o600))
			}
			for _, test := range plan.draft.Tests {
				local := archive.BuiltTest{Input: filepath.Join(files, test.ID.String()+".in"), Answer: filepath.Join(files, test.ID.String()+".ans")}
				materialize(local.Input, test.Input.ObjectID, "generated input\n")
				materialize(local.Answer, test.Answer.ObjectID, "generated answer\n")
				built[test.ID] = local
			}
			if plan.draft.TimeLimitMs == nil {
				plan.draft.TimeLimitMs = new(1000) // as the build derives it
			}
			data := writeArchive(t, plan, built)
			z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
			require.NoError(t, err)
			tree := t.TempDir()
			require.NoError(t, ziputil.ExtractZipLimited(z, tree, 1<<30, 10000))
			_, err = gfmt.OpenBuilt(tree)
			require.NoError(t, err)
			again, err := newImportUseCase(t).parseImport(context.Background(), bytes.NewReader(data), uuid.New())
			require.NoError(t, err)
			defer again.Close()
			expected, actual := normalized(plan), normalized(again)
			for i, test := range plan.draft.Tests {
				if test.Input.Mode != "generator" || test.Input.ObjectID != nil {
					continue
				}
				require.NotNil(t, again.draft.Tests[i].Input.ObjectID)
				r, err := again.open(*again.draft.Tests[i].Input.ObjectID)
				require.NoError(t, err)
				input, err := io.ReadAll(r)
				require.NoError(t, err)
				require.NoError(t, r.Close())
				require.Equal(t, "generated input\n", string(input))
				require.NotEmpty(t, actual.Tests[i].Input.Key)
				expected.Tests[i].Input.ObjectID = actual.Tests[i].Input.ObjectID
				expected.Tests[i].Input.Key = actual.Tests[i].Input.Key
			}
			require.Equal(t, expected, actual)
		})
	}
}

// Tests sharing an object share one archive file, so a package unpacks no larger than its build, and stay shared on import.
func TestArchiveWritesSharedTestFilesOnce(t *testing.T) {
	plan, err := importDir(t, "../../pkg/testdata/gfmt/a-plus-b", nil)
	require.NoError(t, err)
	defer plan.Close()
	var manual []int
	for i, test := range plan.draft.Tests {
		if test.Input.Mode == "manual" {
			manual = append(manual, i)
		}
	}
	require.GreaterOrEqual(t, len(manual), 2)
	first, second := &plan.draft.Tests[manual[0]], &plan.draft.Tests[manual[1]]
	second.Input = first.Input
	dir := t.TempDir()
	built := map[uuid.UUID]archive.BuiltTest{}
	for _, test := range plan.draft.Tests {
		local := archive.BuiltTest{Input: filepath.Join(dir, test.ID.String()+".in"), Answer: filepath.Join(dir, test.ID.String()+".ans")}
		require.NoError(t, os.WriteFile(local.Input, []byte(test.ID.String()), 0o600))
		require.NoError(t, os.WriteFile(local.Answer, []byte(test.ID.String()), 0o600))
		built[test.ID] = local
	}
	// A build keeps a shared object as one file.
	built[second.ID] = archive.BuiltTest{Input: built[first.ID].Input, Answer: built[second.ID].Answer}
	for name, built := range map[string]map[uuid.UUID]archive.BuiltTest{"export": nil, "built": built} {
		t.Run(name, func(t *testing.T) {
			data := writeArchive(t, plan, built)
			z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
			require.NoError(t, err)
			written := map[string]bool{}
			for _, f := range z.File {
				written[f.Name] = true
			}
			var manifest gfmt.Problem
			r, err := z.Open("problem.yaml")
			require.NoError(t, err)
			require.NoError(t, yaml.NewDecoder(r).Decode(&manifest))
			referenced := map[string]bool{}
			inputs := map[int]string{}
			for g := range manifest.Testset.All() {
				for _, test := range g.Tests {
					inputs[test.Ordinal] = test.Input
					for _, f := range []string{test.Input, test.Answer} {
						if f != "" {
							referenced["tests/"+f] = true
						}
					}
				}
			}
			require.Equal(t, inputs[first.Ordinal], inputs[second.Ordinal])
			for f := range written {
				if strings.HasPrefix(f, "tests/") && !strings.HasPrefix(f, "tests/checker/") && !strings.HasPrefix(f, "tests/validators/") {
					require.True(t, referenced[f], "%s is written but no test refers to it", f)
				}
			}
			again, err := newImportUseCase(t).parseImport(context.Background(), bytes.NewReader(data), uuid.New())
			require.NoError(t, err)
			defer again.Close()
			require.Equal(t, *again.draft.Tests[manual[0]].Input.ObjectID, *again.draft.Tests[manual[1]].Input.ObjectID)
		})
	}
}

// Every draft field survives the round trip, including ones no fixture sets.
func TestExportRoundTripKeepsDraftDetails(t *testing.T) {
	plan, err := importDir(t, "../../pkg/testdata/gfmt/subtasks-groups", nil)
	require.NoError(t, err)
	defer plan.Close()
	d := &plan.draft
	d.Library["util.h"] = model.DraftLibraryFile{Content: "#pragma once\n"}
	d.InputFile, d.OutputFile = "input.txt", "output.txt"
	object := *d.Tests[0].Input.ObjectID
	half := points.Value(50)
	d.Checker = &model.DraftChecker{DraftProgram: model.DraftProgram{Language: "cpp17"}, DraftJury: model.DraftJury{}, Standard: "wcmp", Tests: []model.DraftCheckerTest{
		{ID: uuid.New(), Input: object, Output: object, Answer: object, Verdict: "OK"},
		{ID: uuid.New(), Input: object, Output: object, Answer: object, Verdict: "POINTS", Points: &half},
	}}
	d.Generators = append(d.Generators, model.DraftNamedProgram{Name: "gen", DraftProgram: model.DraftProgram{Language: "python3", Source: "print(1)\n",
		Files: model.DraftFiles{"util.h": {Content: "// own\n"}, "gen.h": {Content: "// only here\n"}, "testlib.h": {AutoUpdate: true}}}})
	d.Validators = append(d.Validators, model.DraftValidator{DraftNamedProgram: model.DraftNamedProgram{Name: "second", DraftProgram: model.DraftProgram{Language: "python3", Source: "pass\n"}}, DraftJury: model.DraftJury{Adapter: "icpc-validator", Args: []string{"--max", "9"}},
		Groups: []uuid.UUID{d.Testset.Groups[1].ID}, Tests: []model.DraftValidatorTest{{ID: uuid.New(), Input: object, Valid: true, Group: "a b"}, {ID: uuid.New(), Input: object}}})
	gen, other := "gen", d.Solutions[1].Name
	partial := points.Value(5)
	d.Solutions[0].Verdicts = []string{"TLE", "OK"}
	d.Solutions[1].Verdicts, d.Solutions[1].Points = []string{"WA"}, &partial
	d.Solutions = append(d.Solutions, model.DraftSolution{DraftNamedProgram: model.DraftNamedProgram{Name: "slow", DraftProgram: model.DraftProgram{Language: "python3", Source: "pass\n"}}, Verdicts: []string{}})
	d.Validators[0].Groups = []uuid.UUID{d.Testset.Groups[0].ID}
	first, second := &d.Testset.Groups[0], &d.Testset.Groups[1]
	first.Requires, first.Feedback = []uuid.UUID{second.ID}, "icpc"
	second.ValidatorArgs = []string{"--n", "5"}
	second.Groups = []model.DraftGroup{{ID: uuid.New(), Name: "nested", Aggregate: "avg", StopOnFailure: true, Feedback: "points"}}
	d.Tests = append(d.Tests, model.DraftTest{ID: uuid.New(), Ordinal: 3, GroupID: second.Groups[0].ID, Points: 5, Sample: true,
		Input:  model.DraftInput{Mode: "generator", Steps: []model.DraftStep{{Generator: gen, Args: []string{"", "it's", "a b", "$x", "-n=1"}}}},
		Answer: model.DraftAnswer{Mode: "generated", Solution: &other}})
	// Interleave the groups' tests.
	d.Tests[0].Ordinal, d.Tests[1].Ordinal = 2, 1
	d.Tests[0], d.Tests[1] = d.Tests[1], d.Tests[0]
	require.NoError(t, d.ComputeScores())
	require.NoError(t, d.Validate(importQuotas))

	require.Equal(t, normalized(plan), normalized(exportAndImport(t, plan)))
}

// Ungrouped Polygon tests stay in the unnamed testset, so validators get no --group after a round trip.
func TestExportRoundTripKeepsUngroupedTestsInTestset(t *testing.T) {
	plan, err := importDir(t, "../../pkg/testdata/polygon/a-plus-b", nil)
	require.NoError(t, err)
	defer plan.Close()
	for _, d := range []model.Draft{plan.draft, exportAndImport(t, plan).draft} {
		require.Empty(t, d.Testset.Groups)
		require.Equal(t, d.Testset.ID, d.Tests[0].GroupID)
	}
}

// Library files survive even when no judge program selects them yet.
func TestExportRoundTripKeepsLibraryWithoutJudgePrograms(t *testing.T) {
	plan, err := importDir(t, "../../pkg/testdata/gfmt/subtasks-groups", nil)
	require.NoError(t, err)
	defer plan.Close()
	plan.draft.Checker, plan.draft.Validators = nil, nil
	plan.draft.Library["util.h"] = model.DraftLibraryFile{Content: "#pragma once\n"}
	require.NoError(t, plan.draft.Validate(importQuotas))
	require.Equal(t, normalized(plan), normalized(exportAndImport(t, plan)))
}

// A saved draft round-trips although the editor sent sections with edge whitespace.
func TestExportRoundTripKeepsSavedStatements(t *testing.T) {
	plan, err := importDir(t, "../../pkg/testdata/gfmt/a-plus-b", nil)
	require.NoError(t, err)
	defer plan.Close()
	repo := &savingRepo{}
	uc := &DraftUseCase{Repo: repo, Problems: singleProblem{uuid.New()}, Access: ownedProblems{}}
	ctx := accessmodel.WithUser(context.Background(), accessmodel.User{Id: uuid.New(), Role: accessmodel.UserRoleUser})
	plan.draft.Statements[0].Legend = "    indented code\n\nText\n"
	_, err = uc.SaveDraft(ctx, plan.draft.ProblemID, plan.draft.Revision, plan.draft)
	require.NoError(t, err)
	plan.draft = repo.saved[0]
	require.Equal(t, "    indented code\n\nText", plan.draft.Statements[0].Legend)
	require.Equal(t, normalized(plan), normalized(exportAndImport(t, plan)))
}

func writeArchive(t *testing.T, plan *draftImport, built map[uuid.UUID]archive.BuiltTest) []byte {
	t.Helper()
	p, err := archive.Layout(plan.draft, newImportUseCase(t).Languages, built)
	require.NoError(t, err)
	var out bytes.Buffer
	_, err = p.Write(&out, plan.open)
	require.NoError(t, err)
	return out.Bytes()
}

func exportAndImport(t *testing.T, plan *draftImport) *draftImport {
	t.Helper()
	again, err := newImportUseCase(t).parseImport(context.Background(), bytes.NewReader(writeArchive(t, plan, nil)), uuid.New())
	require.NoError(t, err)
	t.Cleanup(again.Close)
	return again
}

// The export accepts exactly the archives the import can extract.
func TestExportRespectsImportLimits(t *testing.T) {
	plan, err := importDir(t, "../../pkg/testdata/gfmt/a-plus-b", nil)
	require.NoError(t, err)
	defer plan.Close()
	export := func(uc *DraftUseCase) (*os.File, error) {
		f, err := os.CreateTemp(t.TempDir(), "export-")
		require.NoError(t, err)
		t.Cleanup(func() { _ = f.Close() })
		return f, writeExport(f, plan.draft, uc.Languages, uc.BuildOptions.Limits, plan.open)
	}
	uc := newImportUseCase(t)
	f, err := export(uc)
	require.NoError(t, err)
	archive, err := os.ReadFile(f.Name())
	require.NoError(t, err)
	// Find the smallest file count the import accepts.
	for uc.BuildOptions.Limits.FileCount = 1; ; uc.BuildOptions.Limits.FileCount++ {
		again, err := uc.parseImport(context.Background(), bytes.NewReader(archive), uuid.New())
		if err == nil {
			again.Close()
			break
		}
	}
	_, err = export(uc)
	require.NoError(t, err)
	uc.BuildOptions.Limits.FileCount--
	_, err = export(uc)
	require.ErrorIs(t, err, pkg.ErrPayloadTooLarge)

	uc = newImportUseCase(t)
	uc.BuildOptions.Limits.DiskBytes = 1024
	_, err = export(uc)
	require.ErrorIs(t, err, pkg.ErrPayloadTooLarge)
}

func zipDir(t *testing.T, dir string) []byte {
	var archive bytes.Buffer
	w := zip.NewWriter(&archive)
	require.NoError(t, w.AddFS(os.DirFS(dir)))
	require.NoError(t, w.Close())
	return archive.Bytes()
}

func (i *draftImport) open(oid uuid.UUID) (io.ReadCloser, error) {
	for _, o := range i.objects {
		if o.id == oid {
			f, err := os.Open(o.path)
			if err != nil {
				return nil, fmt.Errorf("open: %w", err)
			}
			return f, nil
		}
	}
	return nil, os.ErrNotExist
}

func clonePointer[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

// normalized replaces identifiers with ordinals and object IDs with content hashes.
func normalized(i *draftImport) model.Draft {
	d := i.draft
	d.ProblemID, d.Revision = uuid.Nil(), 0
	stableID := func(key string) uuid.UUID {
		sum := sha256.Sum256([]byte(key))
		return uuid.UUID(sum[:16])
	}
	hashes := map[uuid.UUID]uuid.UUID{}
	for _, o := range i.objects {
		hashes[o.id] = stableID(o.spec.SHA256)
	}
	groups := map[uuid.UUID]uuid.UUID{}
	n := 0
	for g := range d.Testset.All() {
		n++
		groups[g.ID] = stableID(strconv.Itoa(n))
	}
	var clone func(model.DraftGroup) model.DraftGroup
	clone = func(g model.DraftGroup) model.DraftGroup {
		g.ID = groups[g.ID]
		requires := make([]uuid.UUID, len(g.Requires))
		for k, id := range g.Requires {
			requires[k] = groups[id]
		}
		g.Requires = requires
		children := make([]model.DraftGroup, len(g.Groups))
		for k, child := range g.Groups {
			children[k] = clone(child)
		}
		g.Groups = children
		return g
	}
	d.Testset = clone(d.Testset)
	d.Tests = append([]model.DraftTest(nil), d.Tests...)
	for n := range d.Tests {
		t := &d.Tests[n]
		t.ID, t.GroupID = uuid.Nil(), groups[t.GroupID]
		t.Input.ObjectID, t.Answer.ObjectID = clonePointer(t.Input.ObjectID), clonePointer(t.Answer.ObjectID)
	}
	d.Assets = slices.Clone(d.Assets)
	if d.Checker != nil {
		checker := *d.Checker
		checker.Tests = slices.Clone(checker.Tests)
		for n := range checker.Tests {
			checker.Tests[n].ID = uuid.Nil()
		}
		d.Checker = &checker
	}
	d.Validators = slices.Clone(d.Validators)
	for n := range d.Validators {
		d.Validators[n].Tests = slices.Clone(d.Validators[n].Tests)
		for k := range d.Validators[n].Tests {
			d.Validators[n].Tests[k].ID = uuid.Nil()
		}
	}
	d.EachObject(func(_ string, id *uuid.UUID) { *id = hashes[*id] })
	d.Normalize()
	// Re-import lists programs in file name order.
	d.Validators = slices.SortedFunc(slices.Values(d.Validators), func(a, b model.DraftValidator) int { return strings.Compare(a.Name, b.Name) })
	for n := range d.Validators {
		v := &d.Validators[n]
		ids := make([]uuid.UUID, len(v.Groups))
		for k, id := range v.Groups {
			ids[k] = groups[id]
		}
		v.Groups = ids
	}
	d.Generators = slices.SortedFunc(slices.Values(d.Generators), func(a, b model.DraftNamedProgram) int { return strings.Compare(a.Name, b.Name) })
	d.Solutions = slices.SortedFunc(slices.Values(d.Solutions), func(a, b model.DraftSolution) int { return strings.Compare(a.Name, b.Name) })
	d.Assets = append([]model.DraftAsset(nil), d.Assets...)
	for n := range d.Assets {
		d.Assets[n].ObjectID = hashes[d.Assets[n].ObjectID]
	}
	return d
}

type savingRepo struct {
	DraftRepository
	saved []model.Draft
}

func (r *savingRepo) SaveDraft(_ context.Context, d model.Draft) (model.Draft, error) {
	r.saved = append(r.saved, d)
	return d, nil
}

type singleProblem struct{ org uuid.UUID }

func (p singleProblem) GetProblemById(_ context.Context, id uuid.UUID) (model.Problem, error) {
	return model.Problem{ID: id, OrganizationID: p.org}, nil
}

type ownedProblems struct{ accesstest.Loader }

func (ownedProblems) ProblemFacts(_ context.Context, _ uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]access.ProblemFacts, error) {
	facts := map[uuid.UUID]access.ProblemFacts{}
	for _, id := range ids {
		facts[id] = access.ProblemFacts{ID: id, Role: accessmodel.ProblemOwner}
	}
	return facts, nil
}
