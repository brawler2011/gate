package problemsmodel

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestSavedInputsFollowAuthorRecipe(t *testing.T) {
	blob, input := uuid.New(), uuid.New()
	d := validDraft()
	d.Generators = []DraftNamedProgram{{Name: "gen", DraftProgram: DraftProgram{Language: "cpp17", Source: "source"}}, {Name: "filter", DraftProgram: DraftProgram{Language: "python3", Source: "filter"}}}
	d.Library = DraftFiles{"testlib.h": {AutoUpdate: true}, "lib.h": {Content: "library"}, "lib.jar": {ObjectID: &blob}}
	d.Generators[0].Files = DraftFiles{"gen.h": {Content: "own"}}
	d.Tests[0].Input = DraftInput{Mode: "generator", ObjectID: &input, Steps: []DraftStep{{Generator: "gen", Args: []string{"seed"}}, {Generator: "filter"}}, File: "a.in"}
	digests := map[uuid.UUID]string{blob: "binary contents"}
	key, err := d.GenerationKey(d.Tests[0].Input, digests)
	require.NoError(t, err)
	d.Tests[0].Input.Key = key
	for _, tc := range []struct {
		name string
		edit func(*Draft, map[uuid.UUID]string)
		keep bool
	}{
		{"title", func(d *Draft, _ map[uuid.UUID]string) { d.Title = "new title" }, true},
		{"system update", func(d *Draft, _ map[uuid.UUID]string) { d.Library["testlib.h"] = DraftLibraryFile{AutoUpdate: true} }, true},
		{"binary reimport", func(d *Draft, hashes map[uuid.UUID]string) {
			id := uuid.New()
			hashes[id] = hashes[blob]
			d.Library["lib.jar"] = DraftLibraryFile{ObjectID: &id}
		}, true},
		{"generator", func(d *Draft, _ map[uuid.UUID]string) { d.Generators[0].Source += "changed" }, false},
		{"pipeline", func(d *Draft, _ map[uuid.UUID]string) { d.Generators[1].Source += "changed" }, false},
		{"language", func(d *Draft, _ map[uuid.UUID]string) { d.Generators[0].Language = "cpp20" }, false},
		{"arguments", func(d *Draft, _ map[uuid.UUID]string) { d.Tests[0].Input.Steps[0].Args = []string{"new seed"} }, false},
		{"library", func(d *Draft, _ map[uuid.UUID]string) { d.Library["lib.h"] = DraftLibraryFile{Content: "changed"} }, false},
		{"generator file", func(d *Draft, _ map[uuid.UUID]string) { d.Generators[0].Files["gen.h"] = DraftLibraryFile{Content: "changed"} }, false},
		{"binary", func(_ *Draft, hashes map[uuid.UUID]string) { hashes[blob] = "new binary" }, false},
		{"file selector", func(d *Draft, _ map[uuid.UUID]string) { d.Tests[0].Input.File = "b.in" }, false},
		{"explicit regeneration", func(d *Draft, _ map[uuid.UUID]string) { d.Tests[0].Input.ObjectID = nil; d.Tests[0].Input.Key = "" }, false},
		{"forged object", func(d *Draft, _ map[uuid.UUID]string) { id := uuid.New(); d.Tests[0].Input.ObjectID = &id }, false},
		{"forged key", func(d *Draft, _ map[uuid.UUID]string) {
			d.Generators[0].Source += "changed"
			d.Tests[0].Input.Key, _ = d.GenerationKey(d.Tests[0].Input, digests)
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := json.Marshal(d)
			require.NoError(t, err)
			var next Draft
			require.NoError(t, json.Unmarshal(data, &next))
			hashes := map[uuid.UUID]string{blob: digests[blob]}
			tc.edit(&next, hashes)
			require.NoError(t, next.ReconcileInputs(d, hashes))
			if tc.keep {
				require.Equal(t, d.Tests[0].Input.ObjectID, next.Tests[0].Input.ObjectID)
				require.Equal(t, key, next.Tests[0].Input.Key)
			} else {
				require.Nil(t, next.Tests[0].Input.ObjectID)
				require.Empty(t, next.Tests[0].Input.Key)
			}
		})
	}
}
