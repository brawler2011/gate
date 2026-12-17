package judging

import (
	"math"

	"github.com/brawler2011/gate/backend/pkg/formats/gfmt"
	"github.com/brawler2011/gate/backend/pkg/sandbox"
)

// subtaskTracker tracks failed and decided subtask groups during points judging
// so tests that can no longer change any group's score or pass state are skipped.
type subtaskTracker struct {
	parent         map[*gfmt.Group]*gfmt.Group
	byName         map[string]*gfmt.Group
	dependents     map[*gfmt.Group][]*gfmt.Group
	first          map[*gfmt.Group]int
	failed         map[*gfmt.Group]bool
	firstFailedOrd map[*gfmt.Group]int // minimum item first-ordinal that failed in a group
	zeroed         map[*gfmt.Group]bool
}

func newSubtaskTracker(p *gfmt.Problem) *subtaskTracker {
	t := &subtaskTracker{
		parent:         map[*gfmt.Group]*gfmt.Group{},
		byName:         map[string]*gfmt.Group{},
		dependents:     map[*gfmt.Group][]*gfmt.Group{},
		first:          map[*gfmt.Group]int{},
		failed:         map[*gfmt.Group]bool{},
		firstFailedOrd: map[*gfmt.Group]int{},
		zeroed:         map[*gfmt.Group]bool{},
	}
	var index func(g, parent *gfmt.Group) int
	index = func(g, parent *gfmt.Group) int {
		if parent != nil {
			t.parent[g] = parent
		}
		if g.Name != "" {
			t.byName[g.Name] = g
		}
		minOrd := math.MaxInt
		for _, test := range g.Tests {
			minOrd = min(minOrd, test.Ordinal)
		}
		for i := range g.Groups {
			minOrd = min(minOrd, index(&g.Groups[i], g))
		}
		t.first[g] = minOrd
		return minOrd
	}
	index(&p.Testset, nil)
	for g := range p.Testset.All() {
		for _, name := range g.Requires {
			if req := t.byName[name]; req != nil {
				t.dependents[req] = append(t.dependents[req], g)
			}
		}
	}
	return t
}

// Record updates group failure and zero-score state after a test in g finishes.
func (t *subtaskTracker) Record(g *gfmt.Group, r TestResult) {
	if r.Verdict != sandbox.StatusOK {
		var child *gfmt.Group
		for a := g; a != nil; a = t.parent[a] {
			itemOrd := r.TestNumber
			if child != nil {
				itemOrd = t.first[child]
			}
			if !t.failed[a] || itemOrd < t.firstFailedOrd[a] {
				t.firstFailedOrd[a] = itemOrd
			}
			t.failed[a] = true
			child = a
		}
		if r.Points == 0 {
			for a := g; a != nil && a.Aggregate == "min"; a = t.parent[a] {
				t.zeroed[a] = true
			}
		}
	}
}

// Skip reports whether a test with ordinal directly in g can no longer affect the submission's score.
func (t *subtaskTracker) Skip(g *gfmt.Group, ordinal int) bool {
	if !t.decided(g, ordinal) {
		return false
	}
	// Keep running if an active external group still needs to know whether g (or an unfailed ancestor) passes completely.
	for a := g; a != nil && !t.failed[a]; a = t.parent[a] {
		if t.hasActiveDependent(a, map[*gfmt.Group]bool{}) {
			return false
		}
	}
	return true
}

func (t *subtaskTracker) decided(g *gfmt.Group, ordinal int) bool {
	var child *gfmt.Group
	for a := g; a != nil; a = t.parent[a] {
		// Grade orders a group's items by their first test ordinal; StopOnFailure drops only items after the failed one.
		if a.StopOnFailure && t.failed[a] {
			itemOrd := ordinal
			if child != nil {
				itemOrd = t.first[child]
			}
			if itemOrd > t.firstFailedOrd[a] {
				return true
			}
		}
		if a.Aggregate == "min" && t.zeroed[a] {
			return true
		}
		if !t.canMeet(a, map[*gfmt.Group]bool{}) {
			return true
		}
		child = a
	}
	return false
}

func (t *subtaskTracker) canMeet(g *gfmt.Group, seen map[*gfmt.Group]bool) bool {
	if seen[g] {
		return true
	}
	seen[g] = true
	for _, name := range g.Requires {
		req := t.byName[name]
		if req == nil {
			continue
		}
		if t.failed[req] || !t.canMeet(req, seen) {
			return false
		}
	}
	return true
}

func (t *subtaskTracker) hasActiveDependent(g *gfmt.Group, seen map[*gfmt.Group]bool) bool {
	for _, dep := range t.dependents[g] {
		if seen[dep] {
			continue
		}
		seen[dep] = true
		if !t.decided(dep, t.first[dep]) || t.hasActiveDependent(dep, seen) {
			return true
		}
	}
	return false
}
