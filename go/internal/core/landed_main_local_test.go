package core

import (
	"context"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
)

func resolvesTo(main mainsource.Main, err error) mainResolver {
	return func(context.Context, string) (mainsource.Main, error) { return main, err }
}

func recordingGit(calls *[]string, replies map[string]string) gitFn {
	return func(_ context.Context, _ string, args ...string) (string, int, error) {
		line := strings.Join(args, " ")
		*calls = append(*calls, line)
		return replies[line], 0, nil
	}
}

func githubMainForTest() mainsource.Main {
	return mainsource.Main{Source: "github", Ref: "refs/remotes/origin/main", Name: "origin/main"}
}

func TestMovedMainAtLocalRunsNoProofAgainstOrigin(t *testing.T) {
	t.Parallel()
	var calls []string
	git := recordingGit(&calls, map[string]string{"config --get remote.origin.url": "https://example.invalid/r.git"})

	ref, ok := originMainRefVia(context.Background(), resolvesTo(localMain(), nil), git, t.TempDir())

	if ok || ref != "" {
		t.Fatalf("originMainRef at local = %q, %v; want no ref, because each commit of the integration main is landed and there is no proof against origin (S3-D11)", ref, ok)
	}
	if len(calls) != 0 {
		t.Fatalf("originMainRef at local ran %v; want no git command", calls)
	}
}

func TestOriginMainRefAtGitHubKeepsTheProofRef(t *testing.T) {
	t.Parallel()
	var calls []string
	git := recordingGit(&calls, map[string]string{"config --get remote.origin.url": "https://example.invalid/r.git", strings.Join(originHeadArgs, " "): "origin/main"})

	ref, ok := originMainRefVia(context.Background(), resolvesTo(githubMainForTest(), nil), git, t.TempDir())

	if !ok || ref != "origin/main" {
		t.Fatalf("originMainRef at github = %q, %v; want origin/main", ref, ok)
	}
}

func TestOriginMainRefKeepsTheGitHubProofWhenTheSourceDoesNotResolve(t *testing.T) {
	t.Parallel()
	var calls []string
	git := recordingGit(&calls, map[string]string{"config --get remote.origin.url": "https://example.invalid/r.git", strings.Join(originHeadArgs, " "): "origin/main"})

	ref, ok := originMainRefVia(context.Background(), resolvesTo(mainsource.Main{}, mainsource.ErrMainSourceConflict), git, t.TempDir())

	if !ok || ref != "origin/main" {
		t.Fatalf("originMainRef = %q, %v; want the proof of today, never a skipped proof, when the source does not resolve", ref, ok)
	}
}
