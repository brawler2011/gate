package ejudge

import (
	"fmt"
	"io/fs"
	"regexp"
	"strconv"
	"strings"

	"github.com/brawler2011/gate/backend/pkg"
	"github.com/brawler2011/gate/backend/pkg/formats/spec"
)

// section is a [name] block of serve.cfg or problem.cfg; keys before the first header form the global section.
type section struct {
	name   string
	values map[string][]string
}

func (s section) get(key string) (string, bool) {
	v, ok := s.values[key]
	if !ok {
		return "", false
	}
	return v[len(v)-1], true
}

func readConfig(fsys fs.FS, name string) ([]section, error) {
	data, err := spec.ReadFile(fsys, name)
	if err != nil {
		return nil, err
	}
	text, _, err := spec.DecodeText(data, "")
	if err != nil {
		return nil, err
	}
	sections := []section{{values: map[string][]string{}}}
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		if line[0] == '[' {
			end := strings.IndexByte(line, ']')
			if end < 0 {
				return nil, spec.Fail(pkg.ErrPackageSyntax, name, line, "%s:%d: unterminated section header", name, i+1)
			}
			sections = append(sections, section{name: strings.TrimSpace(line[1:end]), values: map[string][]string{}})
			continue
		}
		key, raw, found := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		// A bare key turns a flag on.
		value := "1"
		if found {
			if value, err = unquote(strings.TrimSpace(raw)); err != nil {
				return nil, spec.Fail(pkg.ErrPackageSyntax, name, line, "%s:%d: %v", name, i+1, err)
			}
		}
		s := &sections[len(sections)-1]
		s.values[key] = append(s.values[key], value)
	}
	return sections, nil
}

func unquote(value string) (string, error) {
	if !strings.HasPrefix(value, "\"") {
		// Unquoted values may carry trailing comments.
		if i := strings.Index(value, " #"); i >= 0 {
			value = strings.TrimSpace(value[:i])
		}
		return value, nil
	}
	var b strings.Builder
	escaped := false
	for i, r := range value[1:] {
		switch {
		case escaped:
			switch r {
			case 'n':
				b.WriteRune('\n')
			case 't':
				b.WriteRune('\t')
			default:
				b.WriteRune(r)
			}
			escaped = false
		case r == '\\':
			escaped = true
		case r == '"':
			if rest := strings.TrimSpace(value[i+2:]); rest != "" && rest[0] != '#' {
				return "", fmt.Errorf("text after closing quote: %s", rest)
			}
			return b.String(), nil
		default:
			b.WriteRune(r)
		}
	}
	return "", fmt.Errorf("unterminated quoted value %s", value)
}

// flag reads a boolean: a bare key or a nonzero number is on.
func flag(value string) bool {
	n, err := strconv.Atoi(value)
	return err != nil || n != 0
}

// problemSubst matches ejudge's %Ps-style substitutions; l and u lower or upper the result.
var problemSubst = regexp.MustCompile(`%([lu]?)P([isSlL])`)
