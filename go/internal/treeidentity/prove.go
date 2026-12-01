// Package treeidentity decides whether a byte-identical rebase may skip the composed re-check.
// See docs/architecture/packages/internal-treeidentity.md.
package treeidentity

import (
	"context"
	"fmt"
	"strings"
)

type Git func(ctx context.Context, dir string, args ...string) (string, int, error)

const (
	ProofIdentical   = "identical"
	ProofSharedPaths = "shared-paths"
	ProofTreeDiffers = "tree-differs"
	ProofError       = "error"
)

type Proof struct {
	Result      string
	Expected    string
	ChangePaths []string
	MainPaths   int
	Detail      string
}

func Prove(ctx context.Context, git Git, dir, base0, tree0, base1, tree1 string) Proof {
	change, err := pathsBetween(ctx, git, dir, base0, tree0)
	if err != nil {
		return Proof{Result: ProofError, Detail: err.Error()}
	}
	moved, err := pathsBetween(ctx, git, dir, base0, base1)
	if err != nil {
		return Proof{Result: ProofError, ChangePaths: change, Detail: err.Error()}
	}
	proof := Proof{ChangePaths: change, MainPaths: len(moved)}
	if sharesAPath(change, moved) {
		proof.Result = ProofSharedPaths
		return proof
	}
	expected, err := mergedTree(ctx, git, dir, base0, base1, tree0)
	if err != nil {
		proof.Result, proof.Detail = ProofError, err.Error()
		return proof
	}
	proof.Expected = expected
	proof.Result = ProofTreeDiffers
	if expected == tree1 {
		proof.Result = ProofIdentical
	}
	return proof
}

func pathsBetween(ctx context.Context, git Git, dir, from, to string) ([]string, error) {
	args := []string{"diff-tree", "-r", "--no-renames", "--name-only", "-z", from, to}
	out, code, err := git(ctx, dir, args...)
	if err != nil {
		return nil, fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	if code != 0 {
		return nil, fmt.Errorf("git %s: exit %d", strings.Join(args, " "), code)
	}
	var paths []string
	for _, p := range strings.Split(out, "\x00") {
		if p != "" {
			paths = append(paths, p)
		}
	}
	return paths, nil
}

func sharesAPath(a, b []string) bool {
	seen := make(map[string]bool, len(a))
	for _, p := range a {
		seen[p] = true
	}
	for _, p := range b {
		if seen[p] {
			return true
		}
	}
	return false
}

func mergedTree(ctx context.Context, git Git, dir, base0, base1, tree0 string) (string, error) {
	args := []string{"merge-tree", "--write-tree", "--merge-base=" + base0 + "^{tree}", base1 + "^{tree}", tree0}
	out, code, err := git(ctx, dir, args...)
	if err != nil {
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	if code != 0 {
		return "", fmt.Errorf("git %s: exit %d", strings.Join(args, " "), code)
	}
	tree, _, _ := strings.Cut(out, "\n")
	if tree = strings.TrimSpace(tree); tree == "" {
		return "", fmt.Errorf("git %s: no tree on the first line", strings.Join(args, " "))
	}
	return tree, nil
}
