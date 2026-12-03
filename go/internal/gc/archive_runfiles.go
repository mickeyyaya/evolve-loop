package gc

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/mickeyyaya/evolve-loop/go/internal/acsverdict"
	"github.com/mickeyyaya/evolve-loop/go/internal/continuation"
	"github.com/mickeyyaya/evolve-loop/go/internal/cyclefacts"
)

var ErrLeafNoRunFiles = errors.New("the archive leaf holds no run files")

var runFileNames = []string{continuation.ManifestName, cyclefacts.FailReasonFile, acsverdict.Filename}

func (o WorktreeOptions) copyRunFiles(leafDir string, cycle int) error {
	runDir := filepath.Join(o.EvolveDir, "runs", fmt.Sprintf("cycle-%d", cycle))
	for _, name := range runFileNames {
		body, err := os.ReadFile(filepath.Join(runDir, name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("gc: salvage: read run file %s: %w", name, err)
		}
		if err := os.WriteFile(filepath.Join(leafDir, name), body, 0o644); err != nil {
			return fmt.Errorf("gc: salvage: write run file %s: %w", name, err)
		}
	}
	return nil
}

func RestoreRunFiles(o WorktreeOptions, cycle int, dest string) ([]string, error) {
	dir, err := o.findLeaf(cycle)
	if err != nil {
		return nil, err
	}
	m, err := verifyLeaf(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, name := range runFileNames {
		if _, ok := m.Files[name]; ok {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("%w: cycle %d, leaf %s", ErrLeafNoRunFiles, cycle, filepath.Base(dir))
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return nil, fmt.Errorf("gc: restore: create %s: %w", dest, err)
	}
	for _, name := range names {
		if err := restoreRunFile(filepath.Join(dir, name), filepath.Join(dest, name)); err != nil {
			return nil, fmt.Errorf("gc: restore: %s: %w", name, err)
		}
	}
	return names, nil
}

func restoreRunFile(src, dst string) error {
	body, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = out.Write(body)
	return errors.Join(err, out.Close())
}

func LeafAvailable(o WorktreeOptions, cycle int) bool {
	dir, err := o.findLeaf(cycle)
	if err != nil {
		return false
	}
	_, err = verifyLeaf(dir)
	return err == nil
}
