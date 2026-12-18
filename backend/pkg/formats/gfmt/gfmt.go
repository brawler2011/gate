package gfmt

import (
	"path/filepath"
	"strings"
)

// FormatVersion is the gfmt specification version required in problem.yaml.
const FormatVersion = "1.0"

func TestOutputNames(name string) []string {
	var candidates []string
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)

	if ext == ".out" || ext == ".ans" || ext == ".a" || ext == ".output" {
		candidates = append(candidates, name)
	}
	if stem != "" {
		candidates = append(candidates, stem+".out", stem+".ans", stem+".a", stem+".output")
	}
	candidates = append(candidates, name+".out", name+".ans", name+".a", name+".output")

	return candidates
}
