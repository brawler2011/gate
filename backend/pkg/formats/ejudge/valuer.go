package ejudge

import (
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/brawler2011/gate/backend/pkg"
	"github.com/brawler2011/gate/backend/pkg/formats/spec"
	"github.com/brawler2011/gate/backend/pkg/points"
)

// valuer turns the groups of gvaluer's valuer.cfg into Gate groups; other valuers are programs Gate cannot run.
func (p *problem) valuer(result *spec.Problem, cmd string) error {
	// gvaluer reads valuer.cfg from the problem directory, or beside itself without the advanced layout.
	var config string
	if p.c.advanced {
		dir, err := p.dir()
		if err != nil {
			return err
		}
		config = path.Join(dir, "valuer.cfg")
	} else {
		full, err := p.command(cmd)
		if err != nil {
			return err
		}
		config = path.Join(path.Dir(full), "valuer.cfg")
	}
	if path.Base(cmd) != "gvaluer" || !spec.IsRegularFile(p.c.fsys, config) {
		return p.fail(pkg.ErrUnsupported, p.c.config, cmd, "valuer_cmd %s scores by a program: Gate imports only gvaluer with valuer.cfg", cmd)
	}
	data, err := spec.ReadFile(p.c.fsys, config)
	if err != nil {
		return err
	}
	groups, err := parseValuer(string(data))
	if err != nil {
		return p.fail(pkg.ErrPackageSyntax, config, "", "%s: %v", config, err)
	}
	tests := result.Testset.Tests
	root := spec.Group{}
	next := 1
	for _, g := range groups {
		if g.first != next || g.last > len(tests) {
			return p.fail(pkg.ErrPackageLayout, config, g.name, "group %s covers tests %d-%d, but tests %d-%d come next", g.name, g.first, g.last, next, len(tests))
		}
		next = g.last + 1
		group := spec.Group{Name: g.name, Requires: g.requires, Aggregate: "sum"}
		if g.offline {
			group.Feedback = "none"
		}
		worth := points.Value(g.testScore) * points.Unit
		switch {
		case g.testScore < 0:
			// The group scores only when every test passes.
			group.Aggregate, group.StopOnFailure, worth = "min", !g.testAll, points.Value(g.score)*points.Unit
		case g.lowest:
			group.Aggregate = "min"
		}
		for i := g.first; i <= g.last; i++ {
			t := tests[i-1]
			t.Points = worth
			group.Tests = append(group.Tests, t)
		}
		root.Groups = append(root.Groups, group)
	}
	if next <= len(tests) {
		return p.fail(pkg.ErrPackageLayout, config, strconv.Itoa(next), "test %d is in no group of %s", next, config)
	}
	result.Testset = root
	result.Grading = spec.GradingPoints
	return nil
}

type valuerGroup struct {
	name                     string
	first, last              int
	score                    int
	testScore                int
	requires                 []string
	offline, lowest, testAll bool
}

// valuerIgnored only affect messages, marks or statuses, not scores.
var valuerIgnored = []string{"sets_marked", "sets_marked_if_passed", "stat_to_judges", "stat_to_users", "user_status"}

// parseValuer reads gvaluer's grammar: an optional global block, then groups of directives ending in semicolons.
func parseValuer(text string) ([]valuerGroup, error) {
	tokens, err := valuerTokens(text)
	if err != nil {
		return nil, err
	}
	i := 0
	peek := func() string {
		if i < len(tokens) {
			return tokens[i]
		}
		return ""
	}
	take := func() string {
		t := peek()
		i++
		return t
	}
	expect := func(want string) error {
		if got := take(); got != want {
			return fmt.Errorf("%q expected, got %q", want, got)
		}
		return nil
	}
	// statement reads the tokens of a directive up to its semicolon.
	statement := func() ([]string, error) {
		var args []string
		for peek() != ";" {
			if peek() == "" || peek() == "}" {
				return nil, fmt.Errorf("';' expected")
			}
			args = append(args, take())
		}
		i++
		return args, nil
	}
	number := func(s string) (int, error) {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 {
			return 0, fmt.Errorf("number expected, got %q", s)
		}
		return n, nil
	}
	if peek() == "global" {
		i++
		if err := expect("{"); err != nil {
			return nil, err
		}
		for peek() != "}" {
			if peek() == "" {
				return nil, fmt.Errorf("'}' expected")
			}
			if _, err := statement(); err != nil {
				return nil, err
			}
		}
		i++
	}
	var groups []valuerGroup
	for peek() != "" {
		if err := expect("group"); err != nil {
			return nil, err
		}
		g := valuerGroup{name: take(), testScore: -1}
		if err := expect("{"); err != nil {
			return nil, err
		}
		for peek() != "}" {
			directive := take()
			args, err := statement()
			if err != nil {
				return nil, err
			}
			switch directive {
			case "tests":
				first, last := "", ""
				switch {
				case len(args) == 1:
					first, last = args[0], args[0]
				case len(args) == 3 && args[1] == "-":
					first, last = args[0], args[2]
				default:
					return nil, fmt.Errorf("group %s: tests expects N or N-M", g.name)
				}
				if g.first, err = number(first); err != nil {
					return nil, err
				}
				if g.last, err = number(last); err != nil {
					return nil, err
				}
				if g.first == 0 || g.last < g.first {
					return nil, fmt.Errorf("group %s: invalid tests %s-%s", g.name, first, last)
				}
			case "score", "test_score":
				if len(args) != 1 {
					return nil, fmt.Errorf("group %s: %s expects a number", g.name, directive)
				}
				n, err := number(args[0])
				if err != nil {
					return nil, err
				}
				if directive == "score" {
					g.score = n
				} else {
					g.testScore = n
				}
			case "requires":
				for _, a := range args {
					if a != "," {
						g.requires = append(g.requires, a)
					}
				}
			case "offline":
				g.offline = true
			case "use_lowest_test_score":
				g.lowest = true
			case "test_all":
				g.testAll = true
			default:
				if !slices.Contains(valuerIgnored, directive) {
					return nil, fmt.Errorf("group %s: %s has no Gate counterpart", g.name, directive)
				}
			}
		}
		i++
		if g.first == 0 {
			return nil, fmt.Errorf("group %s has no tests", g.name)
		}
		if g.lowest && g.testScore < 0 {
			return nil, fmt.Errorf("group %s: use_lowest_test_score needs test_score", g.name)
		}
		for _, r := range g.requires {
			if !slices.ContainsFunc(groups, func(o valuerGroup) bool { return o.name == r }) {
				return nil, fmt.Errorf("group %s requires group %s, which does not come before it", g.name, r)
			}
		}
		groups = append(groups, g)
	}
	if len(groups) == 0 {
		return nil, fmt.Errorf("no groups")
	}
	slices.SortStableFunc(groups, func(a, b valuerGroup) int { return a.first - b.first })
	return groups, nil
}

func valuerTokens(text string) ([]string, error) {
	var tokens []string
	runes := []rune(text)
	for i := 0; i < len(runes); {
		r := runes[i]
		switch {
		case unicode.IsSpace(r):
			i++
		case r == '#':
			for i < len(runes) && runes[i] != '\n' {
				i++
			}
		case strings.ContainsRune(";{}-,", r):
			tokens = append(tokens, string(r))
			i++
		case r == '_' || r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			start := i
			for i < len(runes) && (runes[i] == '_' || runes[i] < unicode.MaxASCII && (unicode.IsLetter(runes[i]) || unicode.IsDigit(runes[i]))) {
				i++
			}
			tokens = append(tokens, string(runes[start:i]))
		default:
			return nil, fmt.Errorf("invalid character %q", r)
		}
	}
	return tokens, nil
}
