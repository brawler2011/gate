package statement

import (
	"regexp"
	"strings"
)

// imageRef is the file argument of \includegraphics and \illustration.
var imageRef = regexp.MustCompile(`(\\includegraphics\s*(?:\[[^\]]*\]\s*)?|\\illustration\s*\{[^{}]*\}\s*)\{([^{}]*)\}`)

// RenameImages points image references found in refs at their new names.
func RenameImages(text string, refs map[string]string) string {
	return imageRef.ReplaceAllStringFunc(text, func(m string) string {
		parts := imageRef.FindStringSubmatch(m)
		if name, ok := refs[strings.TrimSpace(parts[2])]; ok {
			return parts[1] + "{" + name + "}"
		}
		return m
	})
}

// ImageRefs lists the images a LaTeX text shows, leaving out comments and macro parameters such as #1.
func ImageRefs(text string) []string {
	var refs []string
	for _, m := range imageRef.FindAllStringSubmatch(uncommented(text), -1) {
		if ref := strings.TrimSpace(m[2]); !strings.Contains(ref, "#") {
			refs = append(refs, ref)
		}
	}
	return refs
}

// uncommented drops each % that an even number of backslashes precedes, with the rest of its line.
func uncommented(text string) string {
	var b strings.Builder
	for line := range strings.Lines(text) {
		slashes := 0
		for i := 0; i < len(line); i++ {
			switch {
			case line[i] == '\\':
				slashes++
				continue
			case line[i] == '%' && slashes%2 == 0:
				line = line[:i] + "\n"
			}
			slashes = 0
		}
		b.WriteString(line)
	}
	return b.String()
}
