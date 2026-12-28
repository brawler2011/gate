package problems

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/access"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	model "github.com/brawler2011/gate/backend/internal/problems/model"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/brawler2011/gate/backend/pkg/formats"
	"github.com/brawler2011/gate/backend/pkg/logging"
)

const (
	importWriteInterval = 500 * time.Millisecond
	importLease         = 30 * time.Second
)

// StartImport keeps the archive and converts it into new problems in the background.
func (uc *DraftUseCase) StartImport(ctx context.Context, org uuid.UUID, title, name string, reader io.Reader) (model.ProblemImport, error) {
	user, err := accessmodel.RequireUser(ctx)
	if err != nil {
		return model.ProblemImport{}, err
	}
	if org, err = uc.creationOrg(ctx, user.Id, org); err != nil {
		return model.ProblemImport{}, err
	}
	if _, err := access.Organization(ctx, uc.Access, org, accessmodel.OrganizationCreate); err != nil {
		return model.ProblemImport{}, err
	}
	root, err := os.MkdirTemp(uc.TempDir, "import-")
	if err != nil {
		return model.ProblemImport{}, fmt.Errorf("mkdirtemp: %w", err)
	}
	spoolCtx, cancel := context.WithTimeout(ctx, uc.UploadTTL)
	defer cancel()
	archive, err := uc.spool(spoolCtx, root, "asset", reader)
	if err != nil {
		_ = os.RemoveAll(root)
		return model.ProblemImport{}, err
	}
	imp := model.ProblemImport{ID: uuid.New(), OrganizationID: org, UserID: user.Id, ArchiveName: name, Status: model.ImportRunning, CreatedAt: time.Now(), Problems: []model.ImportedProblem{}}
	for _, stage := range model.ImportStages {
		imp.Stages = append(imp.Stages, model.ImportStage{Name: stage})
	}
	if err := uc.Repo.CreateImport(ctx, imp, time.Now().Add(importLease)); err != nil {
		_ = archive.file.Close()
		_ = os.RemoveAll(root)
		return model.ProblemImport{}, err
	}
	job, cancelJob := context.WithTimeout(context.WithoutCancel(ctx), uc.UploadTTL)
	go func() {
		defer cancelJob()
		uc.runImport(job, newImportProgress(imp), root, archive, strings.TrimSpace(title))
	}()
	return imp, nil
}

// GetImport shows an import to the user who started it.
func (uc *DraftUseCase) GetImport(ctx context.Context, id uuid.UUID) (model.ProblemImport, error) {
	user, err := accessmodel.RequireUser(ctx)
	if err != nil {
		return model.ProblemImport{}, err
	}
	imp, err := uc.Repo.GetImport(ctx, id)
	if err != nil {
		return model.ProblemImport{}, err
	}
	if imp.UserID != user.Id {
		return model.ProblemImport{}, pkg.ErrNotFound
	}
	return imp, nil
}

func (uc *DraftUseCase) runImport(ctx context.Context, p *importProgress, root string, archive spooledUpload, title string) {
	defer os.RemoveAll(root)
	defer archive.file.Close()
	stop := uc.recordImport(ctx, p)
	created, done, err := uc.importArchive(ctx, p, root, archive, title)
	// The transaction creating the problems is the only writer of the done import.
	stop()
	if err == nil {
		err = uc.withinOrgCreate(ctx, p.imp.OrganizationID, func(tx DraftTxStore) error {
			return tx.FinalizeCreate(ctx, p.imp.OrganizationID, p.imp.UserID, created, &done)
		})
	}
	if err == nil {
		return
	}
	if pkg.HTTPStatus(pkg.CodeOf(err)) >= 500 {
		logging.Component("problems").ErrorContext(ctx, "import failed", "import_id", p.imp.ID, "error", err)
	} else {
		logging.Component("problems").InfoContext(ctx, "import rejected the archive", "import_id", p.imp.ID, "error", err)
	}
	// The job's deadline may have passed, and the failure must still be recorded.
	write, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := uc.Repo.UpdateImport(write, p.fail(importError(err)), time.Now()); err != nil {
		logging.Component("problems").ErrorContext(ctx, "record failed import", "import_id", p.imp.ID, "error", err)
	}
}

func (uc *DraftUseCase) importArchive(ctx context.Context, p *importProgress, root string, archive spooledUpload, title string) ([]model.CreatedDraft, model.ProblemImport, error) {
	p.begin(model.StageExtract)
	packageRoot, err := uc.extractImport(root, archive)
	if err != nil {
		return nil, model.ProblemImport{}, err
	}
	p.begin(model.StageRead)
	problems, err := formats.ReadAll(packageRoot)
	if err != nil {
		return nil, model.ProblemImport{}, uncoded(err, pkg.ErrPackageLayout, "the package cannot be read")
	}
	statements, tests := 0, 0
	for _, problem := range problems {
		statements += len(problem.Statements)
		for g := range problem.Testset.All() {
			tests += len(g.Tests)
		}
	}
	p.begin(model.StageConvert, model.ImportCounter{Name: model.CounterStatements, Total: statements}, model.ImportCounter{Name: model.CounterTests, Total: tests})
	plans := make([]*draftImport, len(problems))
	files := 0
	for i, problem := range problems {
		if plans[i], err = uc.planImport(ctx, root, packageRoot, problem, uuid.New(), 1, p); err != nil {
			return nil, model.ProblemImport{}, err
		}
		files += len(plans[i].objects)
	}
	p.begin(model.StageUpload, model.ImportCounter{Name: model.CounterFiles, Total: files})
	created := make([]model.CreatedDraft, len(plans))
	imported := make([]model.ImportedProblem, len(plans))
	for i, plan := range plans {
		id := plan.draft.ProblemID
		if title != "" && len(plans) == 1 {
			plan.draft.Title = title
		}
		if strings.TrimSpace(plan.draft.Title) == "" {
			plan.draft.Title = "problem-" + id.String()[:8]
		}
		objects, err := uc.uploadImport(ctx, p.imp.OrganizationID, plan, p)
		if err != nil {
			return nil, model.ProblemImport{}, err
		}
		if len(plan.converted) > 0 {
			logging.Component("problems").InfoContext(ctx, "import converted text files to UTF-8", "problem_id", id, "files", plan.converted)
		}
		if len(plan.skipped) > 0 {
			logging.Component("problems").WarnContext(ctx, "import skipped missing package files", "problem_id", id, "files", plan.skipped)
		}
		created[i] = model.CreatedDraft{Draft: plan.draft, Objects: objects}
		imported[i] = model.ImportedProblem{ID: id, Title: plan.draft.Title}
	}
	p.begin(model.StageSave)
	return created, p.finish(imported), nil
}

// recordImport writes changed progress and renews the lease until stop, which writes what changed last.
func (uc *DraftUseCase) recordImport(ctx context.Context, p *importProgress) (stop func()) {
	done, finished := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(finished)
		ticker := time.NewTicker(importWriteInterval)
		defer ticker.Stop()
		renewed := time.Now()
		for stopped := false; !stopped; {
			select {
			case <-done:
				stopped = true
			case <-ticker.C:
			}
			imp, changed := p.snapshot()
			if !changed && (stopped || time.Since(renewed) < importLease/3) {
				continue
			}
			if err := uc.Repo.UpdateImport(ctx, imp, time.Now().Add(importLease)); err != nil {
				logging.Component("problems").WarnContext(ctx, "record import progress", "import_id", imp.ID, "error", err)
				continue
			}
			renewed = time.Now()
		}
	}()
	return func() {
		close(done)
		<-finished
	}
}

func importError(err error) *model.ImportError {
	code := pkg.CodeOf(err)
	e := &model.ImportError{Code: string(code)}
	var appErr *pkg.Error
	if pkg.HTTPStatus(code) < 500 && errors.As(err, &appErr) {
		e.Detail, e.Params = appErr.Message, appErr.Params
	}
	return e
}

// importProgress is the record of a running import; a nil progress records nothing.
type importProgress struct {
	mu      sync.Mutex
	imp     model.ProblemImport
	changed bool
}

func newImportProgress(imp model.ProblemImport) *importProgress {
	return &importProgress{imp: imp}
}

// begin finishes the running stage and starts the named one.
func (p *importProgress) begin(name string, counters ...model.ImportCounter) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	for i := range p.imp.Stages {
		s := &p.imp.Stages[i]
		if s.StartedAt != nil && s.FinishedAt == nil {
			s.FinishedAt = &now
		}
		if s.Name == name {
			s.StartedAt, s.Counters = &now, counters
		}
	}
	p.changed = true
}

// add counts one item of the running stage.
func (p *importProgress) add(counter string) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.imp.Stages {
		s := &p.imp.Stages[i]
		if s.StartedAt == nil || s.FinishedAt != nil {
			continue
		}
		for j := range s.Counters {
			if s.Counters[j].Name == counter {
				s.Counters[j].Done++
				p.changed = true
			}
		}
	}
}

func (p *importProgress) snapshot() (model.ProblemImport, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	changed := p.changed
	p.changed = false
	return p.copy(), changed
}

func (p *importProgress) copy() model.ProblemImport {
	imp := p.imp
	imp.Stages = slices.Clone(imp.Stages)
	for i := range imp.Stages {
		imp.Stages[i].Counters = slices.Clone(imp.Stages[i].Counters)
	}
	return imp
}

// finish returns the done import and leaves the progress, which a failed save still shows, as it is.
func (p *importProgress) finish(problems []model.ImportedProblem) model.ProblemImport {
	p.mu.Lock()
	defer p.mu.Unlock()
	imp := p.copy()
	now := time.Now()
	for i := range imp.Stages {
		if s := &imp.Stages[i]; s.StartedAt != nil && s.FinishedAt == nil {
			s.FinishedAt = &now
		}
	}
	imp.Status, imp.Problems = model.ImportDone, problems
	return imp
}

// fail leaves the stage that failed unfinished.
func (p *importProgress) fail(e *model.ImportError) model.ProblemImport {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.imp.Status, p.imp.Error = model.ImportFailed, e
	return p.copy()
}
