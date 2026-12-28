package builder

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"uuid"

	model "github.com/brawler2011/gate/backend/internal/problems/model"
	"github.com/brawler2011/gate/backend/pkg/storage"
)

type GCRepository interface {
	RecoverBuilds(context.Context) error
	PrunePackages(context.Context, time.Duration) error
	PruneBuilds(context.Context, time.Duration) error
	ListUnreferencedObjects(context.Context, time.Duration, uuid.UUID) ([]model.StoredObject, error)
	DeleteUnreferencedObject(context.Context, uuid.UUID, time.Duration) (bool, error)
	ExistingObjectKeys(context.Context, []string) (map[string]bool, error)
	ActiveBuildAttempt(context.Context, uuid.UUID, uuid.UUID) (bool, error)
}

type GCStore interface {
	DeleteFile(context.Context, string, string) error
	ListObjects(context.Context, string, string) ([]storage.ObjectInfo, error)
}

// SweepReport summarizes a manual S3 orphan sweep.
type SweepReport struct {
	Scanned    int
	Candidates int
	Orphans    []string
	Deleted    int
	DryRun     bool
}

type GC struct {
	Logger  *slog.Logger
	Repo    GCRepository
	Store   GCStore
	Bucket  string
	TempDir string
	// ObjectRetention must exceed every upload lease and build deadline to protect pending references.
	ObjectRetention  time.Duration
	BuildRetention   time.Duration
	PackageRetention time.Duration
	Interval         time.Duration
}

func (g *GC) log() *slog.Logger {
	if g.Logger != nil {
		return g.Logger
	}
	return slog.Default()
}

func (g *GC) Run(ctx context.Context) error {
	if g.ObjectRetention <= 0 || g.BuildRetention <= 0 || g.PackageRetention <= 0 || g.Interval <= 0 {
		return fmt.Errorf("GC retention and interval must be configured")
	}
	ticker := time.NewTicker(g.Interval)
	defer ticker.Stop()
	for {
		if err := g.Collect(ctx); err != nil && ctx.Err() == nil {
			g.log().ErrorContext(ctx, "problem garbage collection failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

// Collect runs only database-driven garbage collection and local temp cleanup.
// S3 bucket-wide orphan sweeps are never run automatically so an empty or out-of-sync database cannot wipe storage.
func (g *GC) Collect(ctx context.Context) error {
	if err := g.Repo.RecoverBuilds(ctx); err != nil {
		return err
	}
	if err := g.Repo.PrunePackages(ctx, g.PackageRetention); err != nil {
		return err
	}
	if err := g.Repo.PruneBuilds(ctx, g.BuildRetention); err != nil {
		return err
	}
	var errs []error
	deleted := 0
	failed := 0
	const (
		batchLimit = 100
		maxBatches = 10
	)
	afterID := uuid.Nil()
	for range maxBatches {
		objects, err := g.Repo.ListUnreferencedObjects(ctx, g.ObjectRetention, afterID)
		if err != nil {
			errs = append(errs, err)
			break
		}
		for _, obj := range objects {
			// Delete S3 bytes first; if storage fails or the process crashes, the DB row remains for the next tick.
			if err := g.Store.DeleteFile(ctx, g.Bucket, obj.Key); err != nil {
				g.log().WarnContext(ctx, "failed to delete unreferenced object from storage", "id", obj.ID, "key", obj.Key, "error", err)
				errs = append(errs, err)
				failed++
				continue
			}
			removed, err := g.Repo.DeleteUnreferencedObject(ctx, obj.ID, g.ObjectRetention)
			if err != nil {
				g.log().WarnContext(ctx, "failed to delete unreferenced object row", "id", obj.ID, "key", obj.Key, "error", err)
				errs = append(errs, err)
				failed++
				continue
			}
			if !removed {
				g.log().WarnContext(ctx, "deleted storage object whose database row was already removed or re-referenced", "id", obj.ID, "key", obj.Key)
				continue
			}
			deleted++
		}
		if len(objects) < batchLimit {
			break
		}
		afterID = objects[len(objects)-1].ID
	}
	if deleted > 0 {
		g.log().InfoContext(ctx, "deleted unreferenced problem objects", "deleted", deleted, "failed", failed)
	}
	if err := g.cleanDirectories(ctx); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// SweepOrphans scans S3 for unregistered bytes past ObjectRetention.
// It is intended for explicit operator invocation (dry-run by default) rather than background loops.
func (g *GC) SweepOrphans(ctx context.Context, dryRun bool) (SweepReport, error) {
	if g.ObjectRetention <= 0 {
		return SweepReport{}, fmt.Errorf("object retention must be positive")
	}
	// Freeze the cutoff before lookups; keys aging during the sweep may still gain a row.
	cutoff := time.Now().Add(-g.ObjectRetention)
	listed, err := g.Store.ListObjects(ctx, g.Bucket, "objects/")
	if err != nil {
		return SweepReport{}, err
	}
	report := SweepReport{Scanned: len(listed), DryRun: dryRun}
	var candidates []string
	for _, object := range listed {
		if !object.LastModified.IsZero() && object.LastModified.Before(cutoff) {
			candidates = append(candidates, object.Key)
		}
	}
	report.Candidates = len(candidates)

	matched := 0
	for batch := range slices.Chunk(candidates, 1000) {
		existing, err := g.Repo.ExistingObjectKeys(ctx, batch)
		if err != nil {
			return report, err
		}
		for _, key := range batch {
			if existing[key] {
				matched++
				continue
			}
			report.Orphans = append(report.Orphans, key)
		}
	}

	if dryRun || len(report.Orphans) == 0 {
		return report, nil
	}
	// Refuse to wipe a bucket when zero scanned objects exist in Postgres (e.g. empty DB or wrong bucket).
	if matched == 0 && len(candidates) > 0 {
		return report, fmt.Errorf("refusing to sweep %d orphans: none of the %d scanned objects exist in stored_objects", len(report.Orphans), len(candidates))
	}
	for _, key := range report.Orphans {
		if err := g.Store.DeleteFile(ctx, g.Bucket, key); err != nil {
			return report, err
		}
		report.Deleted++
	}
	g.log().InfoContext(ctx, "swept orphaned problem objects", "scanned", report.Scanned, "deleted", report.Deleted)
	return report, nil
}

func (g *GC) cleanDirectories(ctx context.Context) error {
	entries, err := os.ReadDir(g.TempDir)
	if err != nil {
		return fmt.Errorf("readdir: %w", err)
	}
	for _, entry := range entries {
		name, ok := strings.CutPrefix(entry.Name(), "build-")
		if !ok || !entry.IsDir() || len(name) < 74 || name[36] != '-' || name[73] != '-' {
			continue
		}
		bid, err := uuid.Parse(name[:36])
		if err != nil {
			continue
		}
		token, err := uuid.Parse(name[37:73])
		if err != nil {
			continue
		}
		active, err := g.Repo.ActiveBuildAttempt(ctx, bid, token)
		if err != nil {
			return err
		}
		if active {
			continue
		}
		if err := os.RemoveAll(filepath.Join(g.TempDir, entry.Name())); err != nil {
			return fmt.Errorf("removeall: %w", err)
		}
	}
	return nil
}
