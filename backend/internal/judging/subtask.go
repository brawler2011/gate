package judging

import (
	"github.com/brawler2011/gate/backend/pkg/formats/gfmt"
)

// subtaskTracker tracks failed and decided subtask groups during points judging
// so tests that can no longer change any group's score or pass state are skipped.
type subtaskTracker struct {
	parent           map[*gfmt.Group]*gfmt.Group
	byName           map[string]*gfmt.Group
	dependents       map[*gfmt.Group][]*gfmt.Group
	failed           map[*gfmt.Group]bool
	firstFailedChild map[*gfmt.Group]*gfmt.Group // nil means a direct test of the group failed first
	zeroed           map[*gfmt.Group]bool
}

func newSubtaskTracker(p *gfmt.Problem) *subtaskTracker {
	t := &subtaskTracker{
		parent:           map[*gfmt.Group]*gfmt.Group{},
		byName:           map[string]*gfmt.Group{},
		dependents:       map[*gfmt.Group][]*gfmt.Group{},
		failed:           map[*gfmt.Group]bool{},
		firstFailedChild: map[*gfmt.Group]*gfmt.Group{},
		zeroed:           map[*gfmt.Group]bool{},
	}
	var index func(g, parent *gfmt.Group)
	index = func(g, parent *gfmt.Group) {
		if parent != nil {
			t.parent[g] = parent
		}
		if g.Name != "" {
			t.byName[g.Name] = g
		}
		for i := range g.Groups {
			index(&g.Groups[i], g)
		}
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
	if !isOK(r.Verdict) {
		var child *gfmt.Group
		for a := g; a != nil; a = t.parent[a] {
			if !t.failed[a] {
				t.failed[a] = true
				t.firstFailedChild[a] = child
			}
			child = a
		}
	}
	if r.Points == 0 {
		for a := g; a != nil && a.Aggregate == "min"; a = t.parent[a] {
			t.zeroed[a] = true
		}
	}
}

// Skip reports whether a test directly in g can no longer affect the submission's score.
func (t *subtaskTracker) Skip(g *gfmt.Group) bool {
	if !t.decided(g) {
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

func (t *subtaskTracker) decided(g *gfmt.Group) bool {
	var child *gfmt.Group
	for a := g; a != nil; a = t.parent[a] {
		// StopOnFailure drops later items of a, but a subgroup that failed still finishes its own score.
		if a.StopOnFailure && t.failed[a] && (child == nil || t.firstFailedChild[a] != child) {
			return true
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
		if !t.decided(dep) || t.hasActiveDependent(dep, seen) {
			return true
		}
	}
	return false
}
