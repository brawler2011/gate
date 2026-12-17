package statement

import (
	"regexp"
	"strings"
)

// imageRef is the file argument of \includegraphics and \illustration.
var imageRef = regexp.MustCompile(`(\\includegraphics\s*(?:\[[^\]]*\]\s*)?|\\illustration\s*\{[^{}]*\}\s*)\{([^{}]*)\}`)

// RenameImages points image references found in refs at their new names, leaving comments untouched.
func RenameImages(text string, refs map[string]string) string {
	return replaceImageRefs(text, func(ref string) (string, bool) {
		name, ok := refs[ref]
		return name, ok
	})
}

// ReplaceImageExt rewrites image references ending in fromExt (case-insensitive) to toExt, leaving comments untouched.
func ReplaceImageExt(text, fromExt, toExt string) string {
	return replaceImageRefs(text, func(ref string) (string, bool) {
		if len(ref) > len(fromExt) && strings.EqualFold(ref[len(ref)-len(fromExt):], fromExt) {
			return ref[:len(ref)-len(fromExt)] + toExt, true
		}
		return "", false
	})
}

func replaceImageRefs(text string, rewrite func(ref string) (string, bool)) string {
	var b strings.Builder
	for line := range strings.Lines(text) {
		code, comment := splitComment(line)
		replaced := imageRef.ReplaceAllStringFunc(code, func(m string) string {
			parts := imageRef.FindStringSubmatch(m)
			if name, ok := rewrite(strings.TrimSpace(parts[2])); ok {
				return parts[1] + "{" + name + "}"
			}
			return m
		})
		b.WriteString(replaced)
		b.WriteString(comment)
	}
	return b.String()
}

// splitComment splits a LaTeX line at the first unescaped '%'.
func splitComment(line string) (code, comment string) {
	slashes := 0
	for i := 0; i < len(line); i++ {
		switch {
		case line[i] == '\\':
			slashes++
			continue
		case line[i] == '%' && slashes%2 == 0:
			return line[:i], line[i:]
		}
		slashes = 0
	}
	return line, ""
}

// ImageRefs lists the images a LaTeX text shows, leaving out comments and macro parameters such as #1.
func ImageRefs(text string) []string {
	var refs []string
	for _, m := range imageRef.FindAllStringSubmatch(Uncommented(text), -1) {
		if ref := strings.TrimSpace(m[2]); !strings.Contains(ref, "#") {
			refs = append(refs, ref)
		}
	}
	return refs
}

// Uncommented drops each % that an even number of backslashes precedes, with the rest of its line.
func Uncommented(text string) string {
	var b strings.Builder
	for line := range strings.Lines(text) {
		code, comment := splitComment(line)
		b.WriteString(code)
		if comment != "" {
			b.WriteByte('\n')
		}
	}
	return b.String()
}
