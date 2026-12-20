package problemsmodel

import (
	"slices"
	"strings"

	"github.com/brawler2011/gate/backend/pkg/statement"
)

// BuiltStatement is a draft statement with the HTML its build made of each nonempty section.
type BuiltStatement struct {
	DraftStatement
	HTML map[string]string `json:"html"`
}

type SavedStatement struct {
	DraftStatement
	PrintedLimits
	Revision       int64
	Samples        []Sample
	PendingSamples int
}

// StatementPreview is an edited statement as the site shows it, with the samples known before a build.
type StatementPreview struct {
	HTML    map[string]string
	Samples []Sample
	// PendingSamples need files only the build makes.
	PendingSamples int
}

// StatementPDF is a statement compiled for print, stored as its own object.
type StatementPDF struct {
	Language string
	Object   StoredObject
}

// Sections lists the statement's sections in statement.Order.
func (s *DraftStatement) Sections() []statement.Section {
	sections := make([]statement.Section, 0, len(statement.Order))
	for _, name := range statement.Order {
		sections = append(sections, statement.Section{Name: name, Text: *s.Section(name)})
	}
	return sections
}

// SiteSections are the sections the site shows: the printed ones and the tutorial.
func (s *DraftStatement) SiteSections() []statement.Section {
	if s.PDF != "" {
		if strings.TrimSpace(s.Tutorial) == "" {
			return nil
		}
		return []statement.Section{{Name: "tutorial", Text: s.Tutorial}}
	}
	return append(s.Sections(), statement.Section{Name: "tutorial", Text: s.Tutorial})
}

// PrintedProblem lays out a statement for olymp.sty; images are under the assets directory.
func PrintedProblem(title string, limits PrintedLimits, s DraftStatement, samples []Sample) statement.Problem {
	if s.Title != "" {
		title = s.Title
	}
	p := statement.Problem{Title: title, TimeLimitMs: limits.TimeLimitMs, MemoryLimitMb: limits.MemoryLimitMb, InputFile: limits.InputFile, OutputFile: limits.OutputFile, Sections: s.Sections(), PDF: s.PDF, Assets: "assets"}
	for _, sample := range samples {
		p.Samples = append(p.Samples, statement.Sample{Input: sample.Input, Output: sample.Output})
	}
	return p
}

type PrintedLimits struct {
	TimeLimitMs           *int
	MemoryLimitMb         int
	InputFile, OutputFile string
}

func (d *Draft) HasAsset(name string) bool {
	return slices.ContainsFunc(d.Assets, func(a DraftAsset) bool { return a.Name == name })
}
