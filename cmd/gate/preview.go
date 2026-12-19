package main

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"html"
	"io"
	"os"

	api "github.com/brawler2011/gate/backend/contracts/core/v1"
	"github.com/brawler2011/gate/backend/pkg/formats/gfmt"
	"github.com/brawler2011/gate/backend/pkg/formats/spec"
	"github.com/spf13/cobra"
)

var sections = []string{"legend", "input", "output", "interaction", "scoring", "notes", "tutorial"}

func localStatement(dir, lang string) (*api.ProblemDraftStatement, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("open problem: %w", err)
	}
	defer root.Close()
	files := workspace{root.FS()}
	p, err := gfmt.Read(files)
	if err != nil {
		return nil, err
	}
	for _, s := range p.Statements {
		if lang != "" && s.Language != lang {
			continue
		}
		req := &api.ProblemDraftStatement{Language: s.Language, Title: cmp.Or(s.Title, p.Title)}
		if s.PDF != "" {
			req.Pdf.SetTo(s.PDF)
		}
		fields := map[string]*string{"legend": &req.Legend, "input": &req.Input, "output": &req.Output, "interaction": &req.Interaction, "scoring": &req.Scoring, "notes": &req.Notes, "tutorial": &req.Tutorial}
		for section, path := range s.Sections {
			field := fields[section]
			if field == nil {
				return nil, fmt.Errorf("%s: unknown statement section", path)
			}
			data, err := spec.ReadFile(files, path)
			if err != nil {
				return nil, err
			}
			*field = string(data)
		}
		return req, nil
	}
	return nil, fmt.Errorf("no local statement matching %q under statements/", lang)
}

func renderHTML(title string, p *api.StatementPreview) io.Reader {
	var b bytes.Buffer
	title = html.EscapeString(title)
	fmt.Fprintf(&b, "<!doctype html>\n<meta charset=\"utf-8\">\n<title>%s</title>\n<h1>%s</h1>\n", title, title)
	// The API sanitizes the section fragments. Sample files are plain text.
	for _, name := range sections {
		if fragment := p.HTML[name]; fragment != "" {
			if name != "legend" {
				fmt.Fprintf(&b, "<h2>%s</h2>\n", name)
			}
			fmt.Fprintln(&b, fragment)
		}
	}
	for i, s := range p.Samples {
		fmt.Fprintf(&b, "<h2>Sample %d</h2>\n<h3>Input</h3><pre>%s</pre>\n<h3>Output</h3><pre>%s</pre>\n", i+1, html.EscapeString(s.Input), html.EscapeString(s.Output))
	}
	if p.PendingSamples > 0 {
		fmt.Fprintf(&b, "<p>Pending samples: %d</p>\n", p.PendingSamples)
	}
	return &b
}

func (o *options) preview(cmd *cobra.Command, args []string) error {
	if o.format != "html" && o.format != "pdf" {
		return errors.New("--format must be html or pdf")
	}
	if o.format == "pdf" && o.output == "" {
		return errors.New("specify --output for PDF preview")
	}
	dir := directory(args)
	req, err := localStatement(dir, o.lang)
	if err != nil {
		return err
	}
	r, err := o.connect(dir)
	if err != nil {
		return err
	}
	var data io.Reader
	if o.format == "pdf" {
		pdf, err := r.PreviewProblemDraftStatementPdf(cmd.Context(), req, api.PreviewProblemDraftStatementPdfParams{ID: r.ID})
		if err != nil {
			return fmt.Errorf("render PDF: %w", err)
		}
		data = pdf.Data
	} else {
		p, err := r.PreviewProblemDraftStatement(cmd.Context(), req, api.PreviewProblemDraftStatementParams{ID: r.ID})
		if err != nil {
			return fmt.Errorf("render HTML: %w", err)
		}
		data = renderHTML(req.Title, p)
	}
	if o.output == "" {
		if _, err := io.Copy(cmd.OutOrStdout(), data); err != nil {
			return fmt.Errorf("write preview: %w", err)
		}
		return nil
	}
	f, err := os.OpenFile(o.output, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("create preview: %w", err)
	}
	n, err := io.Copy(f, data)
	if err = errors.Join(err, f.Close()); err != nil {
		return fmt.Errorf("write preview: %w", err)
	}
	fmt.Fprintf(cmd.OutOrStdout(), "Wrote %s (%d bytes)\n", o.output, n)
	return nil
}
