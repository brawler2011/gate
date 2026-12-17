package statement

import (
	"regexp"
	"strings"
)

// Headings of olymp.sty, Polygon and ICPC statements, and of pandoc's LaTeX from ICPC Markdown; the first group names the section.
// BAPC statements wrap the input and output sections in environments instead.
var sectionHeading = regexp.MustCompile(`(?i)\\(InputFile|OutputFile|Interaction|Scoring|Examples?|Notes?|Explanations?)\b|\\(?:sub)*section\*?\{\s*(Input|Output|Interaction|Scoring|Examples?|Samples?|Sample input|Notes?|Explanations?)\s*\}(?:\\label\{[^}]*\})?|\\begin\{example\}|\\begin\{(Input|Output)\}`)

var sectionEnd = regexp.MustCompile(`\\end\{(?:Input|Output)\}`)

var sectionNames = map[string]string{
	"inputfile": "input", "input": "input", "outputfile": "output", "output": "output",
	"interaction": "interaction", "scoring": "scoring", "note": "notes", "notes": "notes", "explanation": "notes", "explanations": "notes",
}

// SplitTeX splits a whole-problem LaTeX statement into sections; examples are left out because samples come from tests.
func SplitTeX(tex string) map[string]string {
	content := dropSectionEnds(body(tex))
	sections := map[string]string{}
	current, start := "legend", 0
	add := func(end int) {
		if text := strings.TrimSpace(content[start:end]); text != "" && current != "" {
			if sections[current] != "" {
				text = sections[current] + "\n\n" + text
			}
			sections[current] = text
		}
	}
	texCodeSpans(content, func(spanStart, spanEnd int) bool {
		for _, m := range sectionHeading.FindAllStringSubmatchIndex(content[spanStart:spanEnd], -1) {
			add(spanStart + m[0])
			name := ""
			switch {
			case m[2] >= 0:
				name = content[spanStart+m[2] : spanStart+m[3]]
			case m[4] >= 0:
				name = content[spanStart+m[4] : spanStart+m[5]]
			case m[6] >= 0:
				name = content[spanStart+m[6] : spanStart+m[7]]
			}
			// Unknown names are examples, which are dropped.
			current, start = sectionNames[strings.ToLower(name)], spanStart+m[1]
		}
		return true
	})
	add(len(content))
	return sections
}

func dropSectionEnds(tex string) string {
	var b strings.Builder
	b.Grow(len(tex))
	last := 0
	texCodeSpans(tex, func(start, end int) bool {
		for _, m := range sectionEnd.FindAllStringIndex(tex[start:end], -1) {
			b.WriteString(tex[last : start+m[0]])
			last = start + m[1]
		}
		return true
	})
	b.WriteString(tex[last:])
	return b.String()
}

func indexCode(tex, sub string) int {
	found := -1
	texCodeSpans(tex, func(start, end int) bool {
		if idx := strings.Index(tex[start:end], sub); idx >= 0 {
			found = start + idx
			return false
		}
		return true
	})
	return found
}

// body drops the olymp.sty problem header or ICPC's \problemname.
func body(tex string) string {
	start := indexCode(tex, "\\begin{problem}")
	if start == -1 {
		for {
			i := indexCode(tex, "\\problemname{")
			if i == -1 {
				return tex
			}
			end := closingBrace(tex, i+len("\\problemname{"))
			if end == -1 {
				return tex
			}
			tex = tex[:i] + tex[end+1:]
		}
	}
	content := tex[start+len("\\begin{problem}"):]
	for range 5 {
		open := indexCode(content, "{")
		if open == -1 {
			return ""
		}
		end := closingBrace(content, open+1)
		if end == -1 {
			return ""
		}
		content = content[end+1:]
	}
	if end := indexCode(content, "\\end{problem}"); end != -1 {
		content = content[:end]
	}
	return content
}

// graphicx tries these extensions after the name as given.
var imageExtensions = []string{"", ".pdf", ".png", ".jpg", ".jpeg"}

// ImageFile finds the file \includegraphics{ref} shows among those exists reports.
func ImageFile(ref string, exists func(name string) bool) (string, bool) {
	for _, ext := range imageExtensions {
		if exists(ref + ext) {
			return ref + ext, true
		}
	}
	return "", false
}
