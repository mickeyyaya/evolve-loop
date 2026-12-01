package integration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

const (
	LocalCISchema   = "evolve.local-ci/1"
	LocalCIProfile  = "batch"
	batchRefPrefix  = "refs/evolve/batch/"
	tierOutputLimit = 4096
)

var errNoVerdictRecord = errors.New("integration: no verdict record to rerun")

var ErrNoPack = errors.New("integration: the local floor has no pack step, so it would pass a batch that no tier ran")

type TierResult struct {
	Name    string  `json:"name"`
	Green   bool    `json:"green"`
	Seconds float64 `json:"seconds"`
	Output  string  `json:"output,omitempty"`
}

type VerdictRecord struct {
	Schema     string       `json:"schema"`
	Commit     string       `json:"commit"`
	Profile    string       `json:"profile"`
	Verdict    Verdict      `json:"verdict"`
	Red        []string     `json:"red,omitempty"`
	Tiers      []TierResult `json:"tiers"`
	FinishedAt time.Time    `json:"finished_at"`
}

type LocalCI struct {
	Repo Repo
	Dir  string
	Pack []PackStep
	Now  func() time.Time
}

type LocalPeek struct {
	CI LocalCI
}

func (c LocalCI) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

func VerdictPath(dir, commit string) string { return filepath.Join(dir, commit+".json") }

func (c LocalCI) Open(ctx context.Context, b Batch) (PR, error) {
	if err := b.check(); err != nil {
		return PR{}, err
	}
	if _, err := c.Repo.Git(ctx, c.Repo.Dir, "", "update-ref", "--end-of-options", batchRefPrefix+b.Branch, b.Tip); err != nil {
		return PR{}, fmt.Errorf("integration: keep batch %s at %s: %w", b.Branch, b.Tip, err)
	}
	return PR{Number: b.Index, Tip: b.Tip}, nil
}

func (c LocalCI) needPack() error {
	if len(c.Pack) == 0 {
		return ErrNoPack
	}
	return nil
}

func (c LocalCI) Watch(ctx context.Context, pr PR) (Verdict, error) {
	if err := c.needPack(); err != nil {
		return "", err
	}
	rec, ok, err := c.Read(pr.Tip)
	if err != nil {
		return "", err
	}
	if !ok {
		if rec, err = c.run(ctx, VerdictRecord{Commit: pr.Tip}); err != nil {
			return "", err
		}
	}
	return rec.Verdict, nil
}

func (c LocalCI) Rerun(ctx context.Context, pr PR) error {
	_, err := c.RerunRecord(ctx, pr)
	return err
}

func (c LocalCI) RerunRecord(ctx context.Context, pr PR) (VerdictRecord, error) {
	if err := c.needPack(); err != nil {
		return VerdictRecord{}, err
	}
	rec, ok, err := c.Read(pr.Tip)
	if err != nil {
		return VerdictRecord{}, err
	}
	if !ok {
		return VerdictRecord{}, fmt.Errorf("%w: %s", errNoVerdictRecord, pr.Tip)
	}
	if rec.Verdict == Red {
		rec.Tiers = rec.Tiers[:len(rec.Tiers)-1]
	}
	return c.run(ctx, rec)
}

func (c LocalCI) Read(commit string) (VerdictRecord, bool, error) {
	if err := fullObjectID(commit); err != nil {
		return VerdictRecord{}, false, err
	}
	raw, err := os.ReadFile(VerdictPath(c.Dir, commit))
	if errors.Is(err, fs.ErrNotExist) {
		return VerdictRecord{}, false, nil
	}
	if err != nil {
		return VerdictRecord{}, false, fmt.Errorf("integration: read the verdict record of %s: %w", commit, err)
	}
	var rec VerdictRecord
	if err := json.Unmarshal(raw, &rec); err != nil || !rec.sound(commit) {
		return VerdictRecord{}, false, fmt.Errorf("integration: the verdict record of %s is not a sound %s record of that commit: %v", commit, LocalCISchema, err)
	}
	return rec, true, nil
}

func (r VerdictRecord) sound(commit string) bool {
	if r.Schema != LocalCISchema || r.Commit != commit {
		return false
	}
	return (r.Verdict == Green || r.Verdict == Red) && len(r.Tiers) > 0
}

func (c LocalCI) run(ctx context.Context, rec VerdictRecord) (VerdictRecord, error) {
	rec.Schema, rec.Profile, rec.Verdict, rec.Red = LocalCISchema, LocalCIProfile, Green, nil
	for _, step := range c.Pack[min(len(rec.Tiers), len(c.Pack)):] {
		started := c.now()
		out, err := step.Run(ctx, rec.Commit, step.Name)
		if err != nil {
			return VerdictRecord{}, fmt.Errorf("integration: floor tier %s at %s: %w", step.Name, rec.Commit, err)
		}
		rec.Tiers = append(rec.Tiers, TierResult{Name: step.Name, Green: out.Green, Seconds: c.now().Sub(started).Seconds(), Output: keepOutput(out.Output)})
		if !out.Green {
			rec.Verdict, rec.Red = Red, []string{step.Name}
			break
		}
	}
	rec.FinishedAt = c.now().UTC()
	return rec, c.write(rec)
}

func (c LocalCI) write(rec VerdictRecord) error {
	raw, err := marshalRecord(rec, "", "  ")
	if err != nil {
		return fmt.Errorf("integration: encode the verdict record of %s: %w", rec.Commit, err)
	}
	if err := os.MkdirAll(c.Dir, 0o755); err != nil {
		return fmt.Errorf("integration: create the verdict directory: %w", err)
	}
	tmp, err := stageRecord(c.Dir, rec.Commit+"-", append(raw, '\n'))
	if err != nil {
		return fmt.Errorf("integration: write the verdict record of %s: %w", rec.Commit, err)
	}
	if err := os.Rename(tmp, VerdictPath(c.Dir, rec.Commit)); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("integration: publish the verdict record of %s: %w", rec.Commit, err)
	}
	return nil
}

func (p LocalPeek) Watch(_ context.Context, pr PR) (Verdict, error) {
	rec, ok, err := p.CI.Read(pr.Tip)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("integration: no verdict record of %s: %w", pr.Tip, ErrRunPending)
	}
	return rec.Verdict, nil
}
