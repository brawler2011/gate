package problemsmodel

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/google/uuid"
)

// GenerationKey excludes the environment so Gate updates cannot replace saved inputs.
func (d *Draft) GenerationKey(in DraftInput, digests map[uuid.UUID]string) (string, error) {
	type step struct {
		Name, Language, Source string
		Args                   []string
	}
	type library struct {
		Name, Kind, Content string
	}
	recipe := struct {
		Steps   []step
		Library []library
	}{Steps: []step{}, Library: []library{}}
	for _, s := range in.Steps {
		g := d.Generator(s.Generator)
		if g == nil {
			return "", fmt.Errorf("unknown generator %q", s.Generator)
		}
		args := append([]string{}, s.Args...)
		recipe.Steps = append(recipe.Steps, step{g.Name, g.Language, g.Source, args})
	}
	for _, f := range d.Library {
		entry := library{Name: f.Name, Kind: "text", Content: f.Content}
		switch {
		case f.AutoUpdate:
			entry.Kind, entry.Content = "system", ""
		case f.ObjectID != nil:
			entry.Kind, entry.Content = "binary", digests[*f.ObjectID]
			if entry.Content == "" {
				return "", fmt.Errorf("library %q has no content digest", f.Name)
			}
		}
		recipe.Library = append(recipe.Library, entry)
	}
	slices.SortFunc(recipe.Library, func(a, b library) int {
		return cmp.Compare(a.Name, b.Name)
	})
	data, err := json.Marshal(recipe)
	if err != nil {
		return "", fmt.Errorf("encode generation recipe: %w", err)
	}
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:]), nil
}

// ReconcileInputs accepts saved inputs only from the current draft, never from a caller's key.
func (d *Draft) ReconcileInputs(previous Draft, digests map[uuid.UUID]string) error {
	old := make(map[uuid.UUID]DraftInput, len(previous.Tests))
	resetRuns := map[string]bool{}
	for _, t := range previous.Tests {
		old[t.ID] = t.Input
	}
	for _, t := range d.Tests {
		p := old[t.ID]
		if p.Mode == "generator" && p.File != "" && p.ObjectID != nil && t.Input.Mode == "generator" && t.Input.ObjectID == nil {
			resetRuns[p.Key] = true
		}
	}
	for i := range d.Tests {
		t := &d.Tests[i]
		in, p := &t.Input, old[t.ID]
		if in.Mode != "generator" {
			in.Key = ""
			continue
		}
		key, err := d.GenerationKey(*in, digests)
		if err != nil {
			return err
		}
		if in.ObjectID != nil && p.Mode == "generator" && p.ObjectID != nil && *in.ObjectID == *p.ObjectID && p.Key == key && p.File == in.File && (p.File == "" || !resetRuns[p.Key]) {
			in.Key = p.Key
		} else {
			in.ObjectID, in.Key = nil, ""
		}
	}
	return nil
}
