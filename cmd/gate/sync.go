package main

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"uuid"

	api "github.com/brawler2011/gate/backend/contracts/core/v1"
	"github.com/brawler2011/gate/backend/pkg/formats/gfmt"
	"github.com/brawler2011/gate/backend/pkg/ziputil"
	ht "github.com/ogen-go/ogen/http"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

type link struct {
	Instance string    `yaml:"instance"`
	ID       uuid.UUID `yaml:"problem_id"`
	Revision int64     `yaml:"revision"`
}

func readLink(dir string) (link, error) {
	var l link
	path := filepath.Join(dir, linkFile)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return l, nil
	}
	if err != nil {
		return l, fmt.Errorf("read %s: %w", path, err)
	}
	if err := yaml.Unmarshal(data, &l); err != nil {
		return l, fmt.Errorf("parse %s: %w", path, err)
	}
	if l.Instance == "" || l.ID == uuid.Nil() || l.Revision < 1 {
		return l, fmt.Errorf("invalid %s: expected instance, problem_id and positive revision", path)
	}
	return l, nil
}

type remote struct {
	*api.Client
	link
}

func (o *options) connect(dir string) (remote, error) {
	l, err := readLink(dir)
	if err != nil {
		return remote{}, err
	}
	id := l.ID
	if o.problemID != "" {
		id, err = uuid.Parse(o.problemID)
		if err != nil {
			return remote{}, fmt.Errorf("invalid problem ID: %w", err)
		}
	}
	if id == uuid.Nil() {
		return remote{}, errors.New("no linked problem, run gate problem pull or specify --problem-id")
	}
	cfg, _, err := loadConfig()
	if err != nil {
		return remote{}, err
	}
	instance, err := instanceURL(cmp.Or(o.url, l.Instance, cfg.Active))
	if err != nil {
		return remote{}, err
	}
	// A checked-out .gate.yaml must never redirect a command-line key to a new host.
	if o.token != "" && o.url == "" && instance != cfg.Active {
		return remote{}, errors.New("specify --url with --token for a non-active instance")
	}
	client, err := newClient(instance, cmp.Or(o.token, cfg.Instances[instance]))
	if err != nil {
		return remote{}, err
	}
	if id != l.ID || instance != l.Instance {
		l = link{Instance: instance, ID: id}
	}
	return remote{client, l}, nil
}

func (r remote) revision(ctx context.Context) (int64, error) {
	d, err := r.GetProblemDraft(ctx, api.GetProblemDraftParams{ID: r.ID})
	if err != nil {
		return 0, fmt.Errorf("read draft: %w", err)
	}
	return d.Revision, nil
}

func (o *options) pull(cmd *cobra.Command, args []string) error {
	dir := directory(args)
	if len(args) > 0 {
		id, err := uuid.Parse(args[0])
		if err == nil || len(args) == 2 {
			if err != nil {
				return fmt.Errorf("invalid problem ID: %w", err)
			}
			o.problemID = id.String()
			dir = id.String()
			if len(args) == 2 {
				dir = args[1]
			}
		}
	}
	r, err := o.connect(dir)
	if err != nil {
		return err
	}
	linked := r.Revision > 0
	if err := checkDestination(dir, o.force || linked); err != nil {
		return err
	}
	ctx := cmd.Context()
	r.Revision, err = r.revision(ctx)
	if err != nil {
		return err
	}
	archive, err := r.ExportProblemDraft(ctx, api.ExportProblemDraftParams{ID: r.ID})
	if err != nil {
		return fmt.Errorf("export draft: %w", err)
	}
	// The export has no revision header. Do not link a snapshot across a concurrent edit.
	after, err := r.revision(ctx)
	if err != nil {
		return err
	}
	if after != r.Revision {
		return errors.New("draft changed during download, retry gate problem pull")
	}
	if err := unpack(dir, archive.Data, r.link, linked); err != nil {
		return err
	}
	fmt.Fprintf(cmd.OutOrStdout(), "Pulled %s revision %d into %s\n", r.ID, r.Revision, dir)
	return nil
}

func unpack(dir string, data io.Reader, l link, linked bool) error {
	// ogen buffers binary responses in a bytes.Reader.
	reader, ok := data.(*bytes.Reader)
	if !ok {
		buf, err := io.ReadAll(data)
		if err != nil {
			return fmt.Errorf("read ZIP: %w", err)
		}
		reader = bytes.NewReader(buf)
	}
	z, err := zip.NewReader(reader, reader.Size())
	if err != nil {
		return fmt.Errorf("open draft ZIP: %w", err)
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("create destination: %w", err)
	}
	stage, err := os.MkdirTemp(dir, ".gate-pull-*")
	if err != nil {
		return fmt.Errorf("stage draft: %w", err)
	}
	defer os.RemoveAll(stage)
	if err := ziputil.ExtractZipLimited(z, stage, 8<<30, 25000); err != nil {
		return fmt.Errorf("extract draft: %w", err)
	}
	if _, err := gfmt.Read(os.DirFS(stage)); err != nil {
		return fmt.Errorf("invalid export: %w", err)
	}
	if err := saveYAML(filepath.Join(stage, linkFile), l); err != nil {
		return err
	}
	return installDraft(dir, stage, linked)
}

// Move old paths aside on the same filesystem so a failed pull can restore them.
func installDraft(dir, stage string, linked bool) (err error) {
	backup, err := os.MkdirTemp(dir, ".gate-backup-*")
	if err != nil {
		return fmt.Errorf("prepare backup: %w", err)
	}
	type move struct{ from, to string }
	var moves []move
	defer func() {
		if err != nil {
			for i := len(moves) - 1; i >= 0; i-- {
				m := moves[i]
				if e := os.Rename(m.to, m.from); e != nil {
					err = fmt.Errorf("%w (rollback failed: %w, backup at %s)", err, e, backup)
					return
				}
			}
		}
		_ = os.RemoveAll(backup)
	}()
	rename := func(from, to string) error {
		if err := os.Rename(from, to); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return fmt.Errorf("move %s: %w", from, err)
		}
		moves = append(moves, move{from, to})
		return nil
	}
	for _, name := range []string{
		"problem.yaml", gfmt.TestFolder, gfmt.StatementFolder, gfmt.AssetFolder, gfmt.LibraryFolder,
		gfmt.GraderFolder, gfmt.AttachmentFolder, gfmt.AdapterFolder, gfmt.RoleFolder("solution"),
		gfmt.RoleFolder("checker"), gfmt.RoleFolder("validator"), gfmt.RoleFolder("generator"),
		gfmt.RoleFolder("interactor"), linkFile,
	} {
		src, dst := filepath.Join(stage, name), filepath.Join(dir, name)
		if !linked {
			if _, err := os.Lstat(src); errors.Is(err, os.ErrNotExist) {
				continue
			}
		}
		if err := rename(dst, filepath.Join(backup, name)); err != nil {
			return err
		}
		if err := rename(src, dst); err != nil {
			return err
		}
	}
	return nil
}

func (o *options) push(cmd *cobra.Command, args []string) error {
	dir := directory(args)
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open problem: %w", err)
	}
	defer root.Close()
	files := workspace{root.FS()}
	if !o.skipValidate {
		if err := validate(files); err != nil {
			return err
		}
	}
	r, err := o.connect(dir)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp("", "gate-*.zip")
	if err != nil {
		return fmt.Errorf("create ZIP: %w", err)
	}
	defer os.Remove(f.Name())
	defer f.Close()
	w := zip.NewWriter(f)
	if err := w.AddFS(files); err != nil {
		return fmt.Errorf("pack draft: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("finish ZIP: %w", err)
	}
	size, err := f.Seek(0, io.SeekCurrent)
	if err != nil {
		return fmt.Errorf("size ZIP: %w", err)
	}
	ctx := cmd.Context()
	if o.force || r.Revision == 0 {
		r.Revision, err = r.revision(ctx)
		if err != nil {
			return err
		}
	}
	req := &api.ImportProblemDraftReq{Package: ht.MultipartFile{Name: "problem.zip", File: io.NewSectionReader(f, 0, size), Size: size}}
	d, err := r.ImportProblemDraft(ctx, req, api.ImportProblemDraftParams{ID: r.ID, ExpectedRevision: r.Revision})
	if err != nil {
		var problem *api.ProblemStatusCodeWithHeaders
		if errors.As(err, &problem) && problem.StatusCode == http.StatusConflict {
			return fmt.Errorf("revision %d conflicts with the server, save local edits and run gate problem pull or use gate problem push --force to overwrite", r.Revision)
		}
		return fmt.Errorf("import draft: %w", err)
	}
	r.Revision = d.Revision
	if err := saveYAML(filepath.Join(dir, linkFile), r.link); err != nil {
		return fmt.Errorf("pushed revision %d but could not update link: %w", d.Revision, err)
	}
	fmt.Fprintf(cmd.OutOrStdout(), "Pushed %s revision %d\n", r.ID, r.Revision)
	return nil
}
