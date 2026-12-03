package ejudge

import (
	"bytes"
	"encoding/xml"
	"io"
	"io/fs"
	"strings"

	"github.com/brawler2011/gate/backend/pkg"
	"github.com/brawler2011/gate/backend/pkg/formats/spec"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/text/encoding/htmlindex"
)

func charset(label string, input io.Reader) (io.Reader, error) {
	enc, err := htmlindex.Get(label)
	if err != nil {
		return nil, spec.Fail(pkg.ErrUnsupported, "", label, "unsupported encoding %s", label)
	}
	return enc.NewDecoder().Reader(input), nil
}

type statementXML struct {
	Statements []struct {
		Language     string   `xml:"language,attr"`
		Title        innerXML `xml:"title"`
		Description  innerXML `xml:"description"`
		InputFormat  innerXML `xml:"input_format"`
		OutputFormat innerXML `xml:"output_format"`
		Notes        innerXML `xml:"notes"`
	} `xml:"statement"`
	Examples []struct {
		Input  string `xml:"input"`
		Output string `xml:"output"`
	} `xml:"examples>example"`
}

type innerXML struct {
	Text string `xml:",innerxml"`
}

type parsedStatement struct {
	spec.Statement
	// images are the sources of the statement's img tags, relative to its file.
	images []string
}

// images are the sources of an HTML fragment's img tags.
func images(fragment string) []string {
	var sources []string
	z := html.NewTokenizer(strings.NewReader(fragment))
	for {
		switch z.Next() {
		case html.ErrorToken:
			return sources
		case html.StartTagToken, html.SelfClosingTagToken:
			if t := z.Token(); t.DataAtom == atom.Img {
				for _, a := range t.Attr {
					if a.Key == "src" && a.Val != "" {
						sources = append(sources, a.Val)
					}
				}
			}
		}
	}
}

// readStatement reads an ejudge XML statement: HTML sections per language, and the examples' inputs.
func readStatement(fsys fs.FS, name string) ([]parsedStatement, []string, error) {
	data, err := spec.ReadFile(fsys, name)
	if err != nil {
		return nil, nil, err
	}
	var doc statementXML
	d := xml.NewDecoder(bytes.NewReader(data))
	// Statements are HTML, so they use its named entities.
	d.Entity = xml.HTMLEntity
	d.CharsetReader = charset
	if err := d.Decode(&doc); err != nil {
		return nil, nil, spec.Fail(pkg.ErrPackageSyntax, name, "", "parse %s: %v", name, err)
	}
	var result []parsedStatement
	for _, s := range doc.Statements {
		language, _, _ := strings.Cut(s.Language, "_")
		st := parsedStatement{Statement: spec.Statement{Language: strings.ToLower(language), Title: strings.TrimSpace(s.Title.Text), Fragments: map[string]string{}}}
		if st.Language == "" {
			st.Language = "ru"
		}
		for section, text := range map[string]string{"legend": s.Description.Text, "input": s.InputFormat.Text, "output": s.OutputFormat.Text, "notes": s.Notes.Text} {
			if text = strings.TrimSpace(text); text != "" {
				st.Fragments[section] = text
				st.images = append(st.images, images(text)...)
			}
		}
		if len(st.Fragments) > 0 {
			result = append(result, st)
		}
	}
	examples := make([]string, len(doc.Examples))
	for i, e := range doc.Examples {
		examples[i] = normalize(strings.TrimLeft(e.Input, "\r\n"))
	}
	return result, examples, nil
}
