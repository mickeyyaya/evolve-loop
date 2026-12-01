package mainsource

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func Resolve(ctx context.Context, projectRoot string) (Main, error) {
	return ResolveWith(ctx, SysGit(), projectRoot)
}

func ResolveWith(ctx context.Context, git Git, projectRoot string) (Main, error) {
	return resolveVia(ctx, git, filepath.Abs, projectRoot)
}

func resolveVia(ctx context.Context, git Git, abs func(string) (string, error), projectRoot string) (Main, error) {
	stored, err := hasGitStore(projectRoot, abs)
	if err != nil {
		return Main{}, err
	}
	if !stored {
		return resolveWithoutStore(projectRoot)
	}
	list, err := listWorktrees(ctx, git, projectRoot)
	if err != nil {
		return Main{}, err
	}
	plane, hasPlane := planeOf(list)
	hub, err := hubDeclaration(ctx, git, projectRoot)
	if err != nil {
		return Main{}, err
	}
	committed, err := committedDeclaration(ctx, git, projectRoot)
	if err != nil {
		return Main{}, err
	}
	if hasPlane && plane.missing() {
		return resolveMissingPlane(plane, hub, committed)
	}
	if !hasPlane {
		return resolveWithoutPlane(list, hub, committed)
	}
	declared, err := planeDeclaration(plane.Path)
	if err != nil {
		return Main{}, err
	}
	source, err := agreedSource(hub, committed, declared)
	if err != nil {
		return Main{}, err
	}
	if hub == "" && committed == "" && declared == policy.MainSourceLocal {
		return Main{}, fmt.Errorf("%w: %s", ErrMainSourceNotDurable, plane.Path)
	}
	m := forSource(source)
	m.Plane = plane.Path
	return m, nil
}

func resolveMissingPlane(plane Worktree, hub, committed string) (Main, error) {
	source, err := agreedSource(hub, committed, "")
	if err != nil {
		return Main{}, err
	}
	if (hub != "" || committed != "") && source == policy.MainSourceGitHub {
		return forSource(source), nil
	}
	return Main{}, fmt.Errorf("%w: %s", ErrPlaneMissing, plane.Path)
}

func hasGitStore(projectRoot string, abs func(string) (string, error)) (bool, error) {
	dir, err := abs(projectRoot)
	if err != nil {
		return false, fmt.Errorf("mainsource: resolve the project root %q: %w", projectRoot, err)
	}
	for {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return true, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false, nil
		}
		dir = parent
	}
}

func resolveWithoutStore(projectRoot string) (Main, error) {
	source, err := policyDeclaration(projectRoot)
	if err != nil {
		return Main{}, err
	}
	m := forSource(source)
	m.Plane = projectRoot
	return m, nil
}

func resolveWithoutPlane(list []Worktree, hub, committed string) (Main, error) {
	source, err := agreedSource(hub, committed, "")
	if err != nil {
		return Main{}, err
	}
	if source == policy.MainSourceLocal || slices.ContainsFunc(list, declaresLocalOrUnknown) {
		return Main{}, fmt.Errorf("%w: %s", ErrNoPlane, localMainRef)
	}
	return forSource(policy.MainSourceGitHub), nil
}

func declaresLocalOrUnknown(w Worktree) bool {
	if w.Bare {
		return false
	}
	if w.missing() {
		return true
	}
	value, err := policyDeclaration(w.Path)
	return err != nil || value == policy.MainSourceLocal
}

func agreedSource(hub, committed, declared string) (string, error) {
	source := ""
	for _, value := range []string{hub, committed, declared} {
		switch {
		case value == "":
		case source == "":
			source = value
		case value != source:
			return "", fmt.Errorf("%w: hub %q, committed %q, plane %q", ErrMainSourceConflict, hub, committed, declared)
		}
	}
	if source == "" {
		return policy.MainSourceGitHub, nil
	}
	return source, nil
}

func planeDeclaration(plane string) (string, error) {
	p, err := policy.Load(filepath.Join(paths.EvolveDirOf(plane), "policy.json"))
	if err != nil {
		return "", fmt.Errorf("mainsource: load the policy of the plane %s: %w", plane, err)
	}
	return declaredValue(p)
}

func policyDeclaration(root string) (string, error) {
	p, err := policy.Load(filepath.Join(paths.EvolveDirOf(root), "policy.json"))
	if err != nil {
		return "", fmt.Errorf("mainsource: load the policy of %s: %w", root, err)
	}
	if value, err := declaredValue(p); err != nil || value != "" {
		return value, err
	}
	return policy.MainSourceGitHub, nil
}

func declaredValue(p policy.Policy) (string, error) {
	if p.Integration == nil || p.Integration.MainSource == "" {
		return "", nil
	}
	return p.IntegrationMainSource()
}

func hubDeclaration(ctx context.Context, git Git, dir string) (string, error) {
	out, code, err := git(ctx, dir, "config", "--local", "--get-all", hubKey)
	switch {
	case err != nil:
		return "", fmt.Errorf("mainsource: read %s: %w", hubKey, err)
	case code == gitExitNoValue:
		return "", nil
	case code != 0:
		return "", fmt.Errorf("mainsource: read %s: git config exit %d", hubKey, code)
	}
	values := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(values) > 1 {
		return "", fmt.Errorf("%w: %s holds %d values", ErrMainSourceConflict, hubKey, len(values))
	}
	return hubValue(values[0])
}

func hubValue(raw string) (string, error) {
	switch value := strings.TrimSpace(raw); value {
	case policy.MainSourceGitHub, policy.MainSourceLocal:
		return value, nil
	default:
		return "", fmt.Errorf("mainsource: %s is %q, want github or local", hubKey, raw)
	}
}

func committedDeclaration(ctx context.Context, git Git, dir string) (string, error) {
	blob, code, err := git(ctx, dir, "rev-parse", "--verify", "--quiet", committedPolicy)
	switch {
	case err != nil:
		return "", fmt.Errorf("mainsource: find %s: %w", committedPolicy, err)
	case code == gitExitNoValue:
		return "", nil
	case code != 0:
		return "", fmt.Errorf("mainsource: find %s: git rev-parse exit %d", committedPolicy, code)
	}
	raw, code, err := git(ctx, dir, "cat-file", "blob", strings.TrimSpace(blob))
	if err != nil || code != 0 {
		return "", fmt.Errorf("mainsource: read %s: rc=%d err=%v", committedPolicy, code, err)
	}
	p, err := policy.Parse([]byte(raw))
	if err != nil {
		return "", fmt.Errorf("mainsource: parse %s: %w", committedPolicy, err)
	}
	return declaredValue(p)
}

func SetHubDeclaration(ctx context.Context, git Git, dir, value string) error {
	if value != policy.MainSourceGitHub && value != policy.MainSourceLocal {
		return fmt.Errorf("mainsource: %q is not github or local", value)
	}
	if _, code, err := git(ctx, dir, "config", "--local", "--replace-all", hubKey, value); err != nil || code != 0 {
		return fmt.Errorf("mainsource: write %s: rc=%d err=%v", hubKey, code, err)
	}
	got, err := hubDeclaration(ctx, git, dir)
	if err != nil {
		return err
	}
	if got != value {
		return fmt.Errorf("mainsource: wrote %s %q but read back %q", hubKey, value, got)
	}
	return nil
}
