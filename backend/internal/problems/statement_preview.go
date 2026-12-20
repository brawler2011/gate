package problems

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"uuid"

	model "github.com/brawler2011/gate/backend/internal/problems/model"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/brawler2011/gate/backend/pkg/statement"
)

// GetStatement reads the saved draft under ProblemRead, including only samples visible in the statement.
func (uc *DraftUseCase) GetStatement(ctx context.Context, id uuid.UUID, language string) (model.SavedStatement, error) {
	d, err := uc.GetDraft(ctx, id)
	if err != nil {
		return model.SavedStatement{}, err
	}
	if len(d.Statements) == 0 {
		return model.SavedStatement{}, pkg.Wrap(pkg.ErrNotFound, nil, "draft has no statement")
	}
	if language == "" {
		language = d.Statements[0].Language
	}
	st := d.Statement(language)
	if st == nil {
		languages := make([]string, 0, len(d.Statements))
		for _, s := range d.Statements {
			languages = append(languages, s.Language)
		}
		return model.SavedStatement{}, pkg.Wrap(pkg.ErrNotFound, nil, fmt.Sprintf("available statement languages: %v", languages))
	}
	saved := *st
	if saved.Title == "" {
		saved.Title = d.Title
	}
	samples, pending, err := uc.previewSamples(ctx, d)
	if err != nil {
		return model.SavedStatement{}, err
	}
	return model.SavedStatement{
		DraftStatement: saved, Revision: d.Revision, Samples: samples, PendingSamples: pending,
		PrintedLimits: model.PrintedLimits{TimeLimitMs: d.TimeLimitMs, MemoryLimitMb: d.MemoryLimitMb, InputFile: d.InputFile, OutputFile: d.OutputFile},
	}, nil
}

// PreviewStatement typesets an edited statement of the draft as the site shows it.
func (uc *DraftUseCase) PreviewStatement(ctx context.Context, id uuid.UUID, s model.DraftStatement) (model.StatementPreview, error) {
	d, err := uc.preview(ctx, id, s)
	if err != nil {
		return model.StatementPreview{}, err
	}
	html, err := statement.HTML(ctx, uc.Typeset, s.SiteSections(), d.HasAsset)
	if err != nil {
		return model.StatementPreview{}, previewError(err)
	}
	samples, pending, err := uc.previewSamples(ctx, d)
	return model.StatementPreview{HTML: html, Samples: samples, PendingSamples: pending}, err
}

// PreviewStatementPDF typesets an edited statement of the draft as builds print it, with the samples known before a build.
func (uc *DraftUseCase) PreviewStatementPDF(ctx context.Context, id uuid.UUID, s model.DraftStatement) ([]byte, error) {
	d, err := uc.preview(ctx, id, s)
	if err != nil {
		return nil, err
	}
	if s.PDF != "" {
		for _, a := range d.Assets {
			if a.Name == s.PDF {
				return uc.readObject(ctx, a.ObjectID)
			}
		}
		return nil, pkg.AtField("/pdf", pkg.Invalid(pkg.ErrUnknown, fmt.Sprintf("statement PDF %q is not among the draft's assets", s.PDF), map[string]any{"value": s.PDF}))
	}
	samples, _, err := uc.previewSamples(ctx, d)
	if err != nil {
		return nil, err
	}
	files := statement.Files(s.Language)
	for _, a := range d.Assets {
		if files["assets/"+a.Name], err = uc.readObject(ctx, a.ObjectID); err != nil {
			return nil, err
		}
	}
	limits := model.PrintedLimits{TimeLimitMs: d.TimeLimitMs, MemoryLimitMb: d.MemoryLimitMb, InputFile: d.InputFile, OutputFile: d.OutputFile}
	doc := statement.NewDocument(statement.Contest{Title: d.Title, Language: s.Language, Problems: []statement.Problem{model.PrintedProblem(d.Title, limits, s, samples)}})
	pdf, err := uc.Typeset.PDF(ctx, doc.Source, files)
	return pdf, previewError(doc.Explain(err))
}

func (uc *DraftUseCase) preview(ctx context.Context, id uuid.UUID, s model.DraftStatement) (model.Draft, error) {
	if !slices.Contains(statement.Languages, s.Language) {
		return model.Draft{}, pkg.AtField("/language", pkg.Invalid(pkg.ErrUnknown, fmt.Sprintf("statements cannot be written in %q", s.Language), map[string]any{"value": s.Language}))
	}
	if _, err := uc.authorize(ctx, id, false); err != nil {
		return model.Draft{}, err
	}
	for _, section := range s.SiteSections() {
		if len(section.Text) > int(uc.DraftQuotas.FileBytes) {
			return model.Draft{}, pkg.ErrPayloadTooLarge
		}
	}
	return uc.Repo.GetDraft(ctx, id)
}

// previewSamples are the draft's samples whose files exist without a build; pending counts the others.
func (uc *DraftUseCase) previewSamples(ctx context.Context, d model.Draft) ([]model.Sample, int, error) {
	samples, pending := []model.Sample{}, 0
	for _, t := range d.Tests {
		sample, err := d.StatementSample(t, func(answer bool) (io.ReadCloser, error) {
			id := t.Input.ObjectID
			if answer {
				id = t.Answer.ObjectID
			}
			if id == nil {
				return nil, model.ErrSampleNotBuilt
			}
			r, _, err := uc.openObject(ctx, *id)
			return r, err
		})
		switch {
		case errors.Is(err, model.ErrSampleNotBuilt):
			pending++
		case err != nil:
			return nil, 0, err
		case sample != nil:
			samples = append(samples, *sample)
		}
	}
	return samples, pending, nil
}

func (uc *DraftUseCase) openObject(ctx context.Context, id uuid.UUID) (io.ReadCloser, int64, error) {
	o, err := uc.Repo.GetObject(ctx, id)
	if err != nil {
		return nil, 0, err
	}
	r, _, err := uc.Store.DownloadFile(ctx, uc.Bucket, o.Key, nil)
	return r, o.Size, err
}

func (uc *DraftUseCase) readObject(ctx context.Context, id uuid.UUID) ([]byte, error) {
	r, size, err := uc.openObject(ctx, id)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, size))
	if err != nil {
		return nil, fmt.Errorf("read object %s: %w", id, err)
	}
	return data, nil
}

func previewError(err error) error {
	if e, ok := errors.AsType[*statement.Error](err); ok {
		return pkg.Invalid(pkg.ErrFormat, e.Error(), map[string]any{"value": e.Section})
	}
	return err
}
