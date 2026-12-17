package statement

import "strings"

// texCodeSpans calls fn for each contiguous [start, end) byte range of TeX code,
// skipping % comments, \verb[*]<d>...<d>, and verbatim/lstlisting/minted environments.
func texCodeSpans(s string, fn func(start, end int) bool) {
	spanStart := 0
	flush := func(end int) bool {
		if end > spanStart {
			if !fn(spanStart, end) {
				return false
			}
		}
		return true
	}
	for i := 0; i < len(s); {
		switch s[i] {
		case '%':
			if !flush(i) {
				return
			}
			nl := strings.IndexByte(s[i:], '\n')
			if nl < 0 {
				return
			}
			i += nl
			spanStart = i
		case '\\':
			if i+1 >= len(s) {
				i++
				continue
			}
			if !isASCIILetter(s[i+1]) {
				i += 2
				continue
			}
			j := i + 1
			for j < len(s) && isASCIILetter(s[j]) {
				j++
			}
			cmd := s[i+1 : j]
			if cmd == "verb" {
				end := skipVerb(s, j)
				if !flush(i) {
					return
				}
				i, spanStart = end, end
				continue
			}
			if cmd == "begin" {
				if end, ok := skipVerbatimEnv(s, j); ok {
					if !flush(i) {
						return
					}
					i, spanStart = end, end
					continue
				}
			}
			i = j
		default:
			i++
		}
	}
	flush(len(s))
}

func isASCIILetter(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func skipVerb(s string, i int) int {
	if i < len(s) && s[i] == '*' {
		i++
	}
	if i >= len(s) || s[i] == '\n' {
		return i
	}
	delim := s[i]
	i++
	for i < len(s) && s[i] != delim && s[i] != '\n' {
		i++
	}
	if i < len(s) && s[i] == delim {
		i++
	}
	return i
}

func skipVerbatimEnv(s string, i int) (int, bool) {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	if i >= len(s) || s[i] != '{' {
		return 0, false
	}
	closeBrace := strings.IndexByte(s[i+1:], '}')
	if closeBrace < 0 {
		return 0, false
	}
	env := strings.TrimSpace(s[i+1 : i+1+closeBrace])
	switch env {
	case "verbatim", "verbatim*", "lstlisting", "minted":
	default:
		return 0, false
	}
	endTag := "\\end{" + env + "}"
	after := i + 1 + closeBrace + 1
	if idx := strings.Index(s[after:], endTag); idx >= 0 {
		return after + idx + len(endTag), true
	}
	return len(s), true
}

// closingBrace finds the '}' matching the '{' immediately before from,
// respecting escaped characters and % comments.
func closingBrace(s string, from int) int {
	depth := 1
	for i := from; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '%':
			nl := strings.IndexByte(s[i:], '\n')
			if nl < 0 {
				return -1
			}
			i += nl
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// DropCommands removes each named LaTeX command (with an optional braced argument and trailing line break)
// from TeX code, leaving comments and verbatim blocks untouched.
func DropCommands(tex string, commands []string) string {
	if len(commands) == 0 {
		return tex
	}
	drop := make(map[string]struct{}, len(commands))
	for _, c := range commands {
		drop[c] = struct{}{}
	}
	var b strings.Builder
	b.Grow(len(tex))
	last := 0
	texCodeSpans(tex, func(start, end int) bool {
		for i := start; i < end; {
			if tex[i] != '\\' || i+1 >= end || !isASCIILetter(tex[i+1]) {
				i++
				continue
			}
			j := i + 1
			for j < end && isASCIILetter(tex[j]) {
				j++
			}
			if _, ok := drop[tex[i+1:j]]; !ok {
				i = j
				continue
			}
			k := j
			if k < len(tex) && tex[k] == '{' {
				if closeIdx := closingBrace(tex, k+1); closeIdx >= 0 {
					k = closeIdx + 1
				}
			}
			for k < len(tex) && (tex[k] == ' ' || tex[k] == '\t') {
				k++
			}
			if k < len(tex) && tex[k] == '\n' {
				k++
			}
			b.WriteString(tex[last:i])
			last = k
			i = k
		}
		return true
	})
	b.WriteString(tex[last:])
	return b.String()
}
