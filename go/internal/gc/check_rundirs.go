package gc

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type runDirCheck struct {
	now func() time.Time
}

func (runDirCheck) Name() string { return "rundirs" }

func (runDirCheck) Scope() CheckScope { return ScopeHost }

func (r runDirCheck) nowFunc() func() time.Time {
	if r.now != nil {
		return r.now
	}
	return time.Now
}

func (r runDirCheck) paths(cc CheckContext) (projectRoot, evolveDir string) {
	evolveDir = cc.EvolveDir
	if evolveDir == "" && cc.ProjectRoot != "" {
		evolveDir = filepath.Join(cc.ProjectRoot, ".evolve")
	}
	projectRoot = cc.ProjectRoot
	if projectRoot == "" && filepath.Base(filepath.Clean(evolveDir)) == ".evolve" {
		projectRoot = filepath.Dir(filepath.Clean(evolveDir))
	}
	return projectRoot, evolveDir
}

func (r runDirCheck) Scan(_ context.Context, cc CheckContext) ([]CheckItem, error) {
	projectRoot, evolveDir := r.paths(cc)
	if evolveDir == "" {
		return nil, errors.New("gc: rundirs check requires EvolveDir or ProjectRoot")
	}
	nowFn := r.nowFunc()
	now := nowFn()
	runs, err := Discover(evolveDir, DiscoverOptions{Now: nowFn})
	if err != nil {
		return nil, err
	}
	boundCycles, err := readContinuationBoundCycles(evolveDir, projectRoot)
	if err != nil {
		return nil, err
	}
	pol := cc.Policy.WithDefaults()
	sorted := sortRunsNewestFirst(runs)
	items := make([]CheckItem, 0, len(sorted))
	for i, run := range sorted {
		d := judgeRunDir(run, i, pol, now, boundCycles)
		items = append(items, CheckItem{
			Subject:  run.Path,
			Action:   d.action,
			Rule:     d.rule,
			Evidence: d.evidence,
		})
	}
	archived, err := scanArchivedRuns(evolveDir, pol, now)
	if err != nil {
		return nil, err
	}
	return append(items, archived...), nil
}

func (r runDirCheck) Apply(_ context.Context, cc CheckContext) error {
	projectRoot, evolveDir := r.paths(cc)
	if evolveDir == "" {
		return errors.New("gc: rundirs check requires EvolveDir or ProjectRoot")
	}
	nowFn := r.nowFunc()
	now := nowFn()
	pol := cc.Policy.WithDefaults()

	var errs []error
	if err := applyArchivedRunsRetention(evolveDir, pol, now); err != nil {
		errs = append(errs, err)
	}
	runs, err := Discover(evolveDir, DiscoverOptions{Now: nowFn})
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	boundCycles, err := readContinuationBoundCycles(evolveDir, projectRoot)
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	var items []Item
	planRunLadder(runs, pol, nowFn, boundCycles, func(path string, action Action, rule string) {
		if !protected(evolveDir, path) {
			items = append(items, Item{Path: path, Action: action, Rule: rule})
		}
	})
	if len(items) > 0 {
		if err := Apply(evolveDir, Manifest{Items: items}); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func scanArchivedRuns(evolveDir string, pol Policy, now time.Time) ([]CheckItem, error) {
	archiveRunsDir := filepath.Join(evolveDir, "archive", "runs")
	entries, err := os.ReadDir(archiveRunsDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("gc: read archive runs: %w", err)
	}
	retention := pol.Runs.ArchiveRetention()
	retentionDays := int(retention / (24 * time.Hour))
	items := make([]CheckItem, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		p := filepath.Join(archiveRunsDir, e.Name())
		age := ageDays(now, info.ModTime())
		if now.Sub(info.ModTime()) > retention {
			items = append(items, CheckItem{
				Subject:  p,
				Action:   string(ActionDelete),
				Rule:     "runs.archive_retention_days",
				Evidence: fmt.Sprintf("archived run age %.1fd > archive_retention_days=%d", age, retentionDays),
			})
			continue
		}
		items = append(items, CheckItem{
			Subject:  p,
			Action:   "keep",
			Rule:     "runs.archive_within_retention",
			Evidence: fmt.Sprintf("archived run age %.1fd <= archive_retention_days=%d", age, retentionDays),
		})
	}
	return items, nil
}

func applyArchivedRunsRetention(evolveDir string, pol Policy, now time.Time) error {
	items, err := scanArchivedRuns(evolveDir, pol, now)
	if err != nil {
		return err
	}
	var errs []error
	for _, it := range items {
		if it.Action != string(ActionDelete) {
			continue
		}
		if err := os.RemoveAll(it.Subject); err != nil {
			errs = append(errs, fmt.Errorf("gc: delete archived run %s: %w", it.Subject, err))
		}
	}
	return errors.Join(errs...)
}
