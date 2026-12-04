package integration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/baseattr"
)

const (
	LocalCISchema   = "evolve.local-ci/1"
	LocalCIProfile  = "batch"
	BoundaryProfile = "boundary"
	ReleaseProfile  = "release"
	batchRefPrefix  = "refs/evolve/batch/"
	tierOutputLimit = 4096
)

var strongProfiles = []string{LocalCIProfile, BoundaryProfile, ReleaseProfile}

var errNoVerdictRecord = errors.New("integration: no verdict record to rerun")

var errPackNotCovered = errors.New("integration: the verdict record does not cover the current pack")

var ErrNoPack = errors.New("integration: the local floor has no pack step, so it would pass a batch that no tier ran")

type Coverage int

const (
	Absent Coverage = iota
	Partial
	Covers
)

type TierResult struct {
	Name    string  `json:"name"`
	Green   bool    `json:"green"`
	Seconds float64 `json:"seconds"`
	Tokens  int     `json:"tokens,omitempty"`
	Output  string  `json:"output,omitempty"`
}

type VerdictRecord struct {
	Schema     string         `json:"schema"`
	Commit     string         `json:"commit"`
	Profile    string         `json:"profile"`
	Verdict    Verdict        `json:"verdict"`
	Red        []string       `json:"red,omitempty"`
	Keys       []baseattr.Key `json:"keys,omitempty"`
	Tiers      []TierResult   `json:"tiers"`
	FinishedAt time.Time      `json:"finished_at"`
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
	rec, err := c.Record(ctx, pr)
	if err != nil {
		return "", err
	}
	return rec.Verdict, nil
}

func (c LocalCI) Record(ctx context.Context, pr PR) (VerdictRecord, error) {
	if err := c.needPack(); err != nil {
		return VerdictRecord{}, err
	}
	rec, coverage, err := c.Read(pr.Tip)
	if err != nil {
		return VerdictRecord{}, err
	}
	if coverage != Covers {
		rec.Commit = pr.Tip
		return c.run(ctx, rec)
	}
	return rec, nil
}

func (c LocalCI) Rerun(ctx context.Context, pr PR) error {
	_, err := c.RerunRecord(ctx, pr)
	return err
}

func (c LocalCI) RerunRecord(ctx context.Context, pr PR) (VerdictRecord, error) {
	if err := c.needPack(); err != nil {
		return VerdictRecord{}, err
	}
	rec, coverage, err := c.Read(pr.Tip)
	if err != nil {
		return VerdictRecord{}, err
	}
	switch coverage {
	case Partial:
		return VerdictRecord{}, fmt.Errorf("%w: %s", errPackNotCovered, pr.Tip)
	case Absent:
		return VerdictRecord{}, fmt.Errorf("%w: %s", errNoVerdictRecord, pr.Tip)
	}
	if rec.Verdict == Red {
		rec.Tiers = rec.Tiers[:len(rec.Tiers)-1]
	}
	return c.run(ctx, rec)
}

func (c LocalCI) Read(commit string) (VerdictRecord, Coverage, error) {
	if err := fullObjectID(commit); err != nil {
		return VerdictRecord{}, Absent, err
	}
	raw, err := os.ReadFile(VerdictPath(c.Dir, commit))
	if errors.Is(err, fs.ErrNotExist) {
		return VerdictRecord{}, Absent, nil
	}
	if err != nil {
		return VerdictRecord{}, Absent, fmt.Errorf("integration: read the verdict record of %s: %w", commit, err)
	}
	var rec VerdictRecord
	if err := json.Unmarshal(raw, &rec); err != nil || !rec.sound(commit) {
		return VerdictRecord{}, Absent, fmt.Errorf("integration: the verdict record of %s is not a sound %s record of that commit: %v", commit, LocalCISchema, err)
	}
	if !rec.strong() {
		return VerdictRecord{}, Absent, nil
	}
	if matched := c.matchedTiers(rec); matched < len(rec.Tiers) || (rec.Verdict == Green && matched < len(c.Pack)) {
		rec.Tiers = rec.Tiers[:matched]
		return rec, Partial, nil
	}
	return rec, Covers, nil
}

func (c LocalCI) matchedTiers(rec VerdictRecord) int {
	matched := 0
	for matched < len(rec.Tiers) && matched < len(c.Pack) && rec.Tiers[matched].Name == c.Pack[matched].Name {
		matched++
	}
	return matched
}

func (r VerdictRecord) strong() bool {
	return slices.Contains(strongProfiles, r.Profile)
}

func (r VerdictRecord) sound(commit string) bool {
	if r.Schema != LocalCISchema || r.Commit != commit {
		return false
	}
	if r.Verdict == Red && len(r.Red) == 0 {
		return false
	}
	return (r.Verdict == Green || r.Verdict == Red) && len(r.Tiers) > 0
}

func (c LocalCI) run(ctx context.Context, rec VerdictRecord) (VerdictRecord, error) {
	rec.Schema, rec.Profile, rec.Verdict, rec.Red, rec.Keys = LocalCISchema, LocalCIProfile, Green, nil, nil
	for _, step := range c.Pack[min(len(rec.Tiers), len(c.Pack)):] {
		started := c.now()
		out, err := step.Run(ctx, rec.Commit, step.Name)
		if err != nil {
			return VerdictRecord{}, fmt.Errorf("integration: floor tier %s at %s: %w", step.Name, rec.Commit, err)
		}
		rec.Tiers = append(rec.Tiers, TierResult{Name: step.Name, Green: out.Green, Seconds: c.now().Sub(started).Seconds(), Tokens: out.Tokens, Output: keepOutput(out.Output)})
		if !out.Green {
			rec.Verdict, rec.Red, rec.Keys = Red, []string{step.Name}, baseattr.ParseGoTest(out.Output).Keys
			break
		}
	}
	rec.FinishedAt = c.now().UTC()
	return rec, c.write(rec)
}

func (c LocalCI) write(rec VerdictRecord) error {
	return publishVerdict(c.Dir, rec, os.Rename)
}

func (c LocalCI) CarryBoundary(parent, head string) (bool, error) {
	if err := c.needPack(); err != nil {
		return false, err
	}
	if err := fullObjectID(head); err != nil {
		return false, err
	}
	if parent == head {
		return false, nil
	}
	rec, coverage, err := c.Read(parent)
	if err != nil {
		return false, err
	}
	if coverage != Covers || rec.Verdict != Green {
		return false, nil
	}
	carried := VerdictRecord{
		Schema:     LocalCISchema,
		Commit:     head,
		Profile:    BoundaryProfile,
		Verdict:    Green,
		Tiers:      slices.Clone(rec.Tiers),
		FinishedAt: c.now().UTC(),
	}
	err = publishVerdict(c.Dir, carried, os.Link)
	if errors.Is(err, fs.ErrExist) {
		return false, nil
	}
	return err == nil, err
}

func publishVerdict(dir string, rec VerdictRecord, place func(tmp, dst string) error) error {
	raw, err := marshalRecord(rec, "", "  ")
	if err != nil {
		return fmt.Errorf("integration: encode the verdict record of %s: %w", rec.Commit, err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("integration: create the verdict directory: %w", err)
	}
	tmp, err := stageRecord(dir, rec.Commit+"-", append(raw, '\n'))
	if err != nil {
		return fmt.Errorf("integration: write the verdict record of %s: %w", rec.Commit, err)
	}
	err = place(tmp, VerdictPath(dir, rec.Commit))
	_ = os.Remove(tmp)
	if err != nil {
		return fmt.Errorf("integration: publish the verdict record of %s: %w", rec.Commit, err)
	}
	return nil
}

func (p LocalPeek) Watch(_ context.Context, pr PR) (Verdict, error) {
	rec, coverage, err := p.CI.Read(pr.Tip)
	if err != nil {
		return "", err
	}
	if coverage != Covers {
		return "", fmt.Errorf("integration: no verdict record of %s: %w", pr.Tip, ErrRunPending)
	}
	return rec.Verdict, nil
}
