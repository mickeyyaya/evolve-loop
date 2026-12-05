package bridge

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/sandbox"
)

var seatsThatPlantWorktreeConfig = []string{"builder", "tdd-engineer", "console-builder"}

func denyWriteLine(path string) string {
	return "(deny file-write* (subpath " + strconv.Quote(path) + "))"
}

func grantsWorktreeWrite(prof Profile) bool {
	return slices.ContainsFunc(prof.Sandbox.WriteSubpaths, func(p string) bool {
		return strings.HasPrefix(p, worktreePathTemplate)
	})
}

func TestProfiles_EveryProfileThatGrantsAWorktreeWriteDeniesTheAgentConfigPaths(t *testing.T) {
	t.Parallel()
	checked := 0
	for name, prof := range realSandboxProfiles(t) {
		if !grantsWorktreeWrite(prof) {
			continue
		}
		checked++
		for _, want := range worktreeAgentConfigRelPaths {
			if !slices.Contains(prof.Sandbox.DenySubpaths, want) {
				t.Errorf("profile %s grants a worktree write (%v) but does not deny %q: a seat can plant agent config that a later seat in the worktree loads; deny_subpaths = %v",
					name, prof.Sandbox.WriteSubpaths, want, prof.Sandbox.DenySubpaths)
			}
		}
	}
	if checked < len(seatsThatPlantWorktreeConfig) {
		t.Fatalf("only %d worktree-writing profiles found, want at least %d", checked, len(seatsThatPlantWorktreeConfig))
	}
}

func agentConfigCell(t *testing.T, name string) (root, worktree string, req SandboxWrapRequest) {
	t.Helper()
	prof, ok := realSandboxProfiles(t)[name+".json"]
	if !ok {
		t.Fatalf("no sandbox-enabled profile %s", name)
	}
	root, worktree = t.TempDir(), t.TempDir()
	for _, base := range []string{root, worktree} {
		for _, rel := range prof.Sandbox.DenySubpaths {
			if err := os.MkdirAll(filepath.Join(base, rel), 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}
	denies, err := resolveSandboxDenials(prof.Sandbox.DenySubpaths, root, worktree, true)
	if err != nil {
		t.Fatal(err)
	}
	return root, worktree, SandboxWrapRequest{
		Phase: name, RepoRoot: root, Worktree: worktree, Workspace: t.TempDir(),
		WriteSubpaths: prof.Sandbox.WriteSubpaths, DenyPaths: denies,
	}
}

func TestSandboxWrap_DarwinRulesDenyWritesToTheAgentConfigPathsOfWorktreeAndRoot(t *testing.T) {
	seatHome(t)
	for _, name := range seatsThatPlantWorktreeConfig {
		t.Run(name, func(t *testing.T) {
			root, worktree, req := agentConfigCell(t, name)
			sbpl := renderSBPL(t, req)
			for _, base := range []string{root, worktree} {
				canonical, err := canonicalSandboxPath(base)
				if err != nil {
					t.Fatal(err)
				}
				for _, rel := range worktreeAgentConfigRelPaths {
					if want := denyWriteLine(filepath.Join(canonical, rel)); !strings.Contains(sbpl, want) {
						t.Errorf("%s: the SBPL has no %s", name, want)
					}
				}
			}
		})
	}
}

func TestSandboxWrap_LinuxRulesRoBindTheAgentConfigPathsOfWorktreeAndRoot(t *testing.T) {
	seatHome(t)
	for _, name := range seatsThatPlantWorktreeConfig {
		t.Run(name, func(t *testing.T) {
			root, worktree, req := agentConfigCell(t, name)
			prefix, outcome := defaultSandboxWrapWithProbe(Deps{}, fakeProbe("linux", true))(req)
			if !outcome.Applied {
				t.Fatalf("wrapper refused: %+v", outcome)
			}
			for _, base := range []string{root, worktree} {
				canonical, err := canonicalSandboxPath(base)
				if err != nil {
					t.Fatal(err)
				}
				for _, rel := range worktreeAgentConfigRelPaths {
					if !hasRoBind(prefix, filepath.Join(canonical, rel)) {
						t.Errorf("%s: bwrap has no --ro-bind for %s", name, filepath.Join(canonical, rel))
					}
				}
			}
		})
	}
}

func TestSandboxWrap_LinuxSkipsWorktreeDeniesForPathsThatDoNotExistSoBwrapStillStarts(t *testing.T) {
	seatHome(t)
	root, worktree := t.TempDir(), t.TempDir()
	present := filepath.Join(worktree, ".claude")
	if err := os.MkdirAll(present, 0o755); err != nil {
		t.Fatal(err)
	}
	var denies []string
	for _, base := range []string{root, worktree} {
		for _, rel := range worktreeAgentConfigRelPaths {
			denies = append(denies, filepath.Join(base, rel))
		}
	}
	var stderr bytes.Buffer
	prefix, outcome := defaultSandboxWrapWithProbe(Deps{Stderr: &stderr}, fakeProbe("linux", true))(SandboxWrapRequest{
		Phase: "builder", RepoRoot: root, Worktree: worktree, Workspace: t.TempDir(), DenyPaths: denies,
	})
	if !outcome.Applied {
		t.Fatalf("wrapper refused: %+v", outcome)
	}
	for _, path := range denies {
		want := path == present
		if got := hasRoBind(prefix, path); got != want {
			t.Errorf("--ro-bind of %s = %v, want %v (bwrap fails on a missing path, and the existing path stays denied)", path, got, want)
		}
		if warned := strings.Contains(stderr.String(), path+" not denied on Linux: a seat can create it"); warned == want {
			t.Errorf("warning for %s = %v, want %v; stderr = %q", path, warned, !want, stderr.String())
		}
	}
}

func TestSandboxWrap_LinuxStillRefusesAMissingNonAgentConfigWriteDenyBesideAgentConfigPaths(t *testing.T) {
	seatHome(t)
	root, worktree := t.TempDir(), t.TempDir()
	req := SandboxWrapRequest{
		Phase: "builder", RepoRoot: root, Worktree: worktree, Workspace: t.TempDir(),
		DenyPaths: []string{filepath.Join(worktree, ".claude"), filepath.Join(worktree, ".claude-plugin")},
	}
	_, outcome := defaultSandboxWrapWithProbe(Deps{}, fakeProbe("linux", true))(req)
	if outcome.Applied || outcome.Cause != CauseProfile {
		t.Fatalf("a missing .claude-plugin deny must refuse the wrap: %+v", outcome)
	}
}

var literalWorktreeAgentConfigDenies = []string{".claude", ".mcp.json", ".evolve/plugin", "go/bin", ".agents"}

func TestSandboxWrap_LinuxSkipsEachLiteralWorktreeAgentConfigPathWhenMissing(t *testing.T) {
	seatHome(t)
	for _, rel := range literalWorktreeAgentConfigDenies {
		t.Run(rel, func(t *testing.T) {
			worktree := t.TempDir()
			missing := filepath.Join(worktree, rel)
			var stderr bytes.Buffer
			prefix, outcome := defaultSandboxWrapWithProbe(Deps{Stderr: &stderr}, fakeProbe("linux", true))(SandboxWrapRequest{
				Phase: "builder", RepoRoot: t.TempDir(), Worktree: worktree, Workspace: t.TempDir(), DenyPaths: []string{missing},
			})
			if !outcome.Applied {
				t.Fatalf("a missing %s deny must be skipped, not refuse the wrap: %+v", rel, outcome)
			}
			if hasRoBind(prefix, missing) {
				t.Errorf("bwrap has a --ro-bind of the missing %s", missing)
			}
			if want := missing + " not denied on Linux: a seat can create it"; !strings.Contains(stderr.String(), want) {
				t.Errorf("no WARN for the skipped %s; stderr = %q", missing, stderr.String())
			}
		})
	}
}

func TestSandboxWrap_DarwinDeniesEachLiteralWorktreeAgentConfigPath(t *testing.T) {
	seatHome(t)
	for _, rel := range literalWorktreeAgentConfigDenies {
		t.Run(rel, func(t *testing.T) {
			worktree := t.TempDir()
			path := filepath.Join(worktree, rel)
			sbpl := renderSBPL(t, SandboxWrapRequest{
				Phase: "builder", RepoRoot: t.TempDir(), Worktree: worktree, Workspace: t.TempDir(), DenyPaths: []string{path},
			})
			if want := denyWriteLine(path); !strings.Contains(sbpl, want) {
				t.Errorf("the SBPL does not deny %s: no %s", path, want)
			}
		})
	}
}

func TestSandboxWrap_DarwinKeepsWorktreeDeniesForPathsThatDoNotExist(t *testing.T) {
	seatHome(t)
	worktree := t.TempDir()
	missing := filepath.Join(worktree, ".agents")
	sbpl := renderSBPL(t, SandboxWrapRequest{
		Phase: "builder", RepoRoot: t.TempDir(), Worktree: worktree, Workspace: t.TempDir(), DenyPaths: []string{missing},
	})
	if want := denyWriteLine(missing); !strings.Contains(sbpl, want) {
		t.Errorf("the SBPL does not deny the missing %s, so a seat could create it: no %s", missing, want)
	}
}

func hasRoBind(prefix []string, path string) bool {
	for i := 0; i+2 < len(prefix); i++ {
		if prefix[i] == "--ro-bind" && prefix[i+1] == path && prefix[i+2] == path {
			return true
		}
	}
	return false
}

var homeAgentConfigDenies = []string{".gemini/settings.json", ".gemini/config", ".gemini/antigravity/mcp_config.json", ".gemini/antigravity-cli/settings.json", ".config/git"}

func plantHomeAgentConfig(t *testing.T, home string) {
	t.Helper()
	for _, rel := range homeAgentConfigDenies {
		path := filepath.Join(home, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSandboxWrap_DarwinRulesDenyWritesToTheHomeAgentConfigForEverySeatProfile(t *testing.T) {
	home := seatHome(t)
	home, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	for name, prof := range realSandboxProfiles(t) {
		t.Run(strings.TrimSuffix(name, ".json"), func(t *testing.T) {
			sbpl := renderSBPL(t, SandboxWrapRequest{
				Phase: strings.TrimSuffix(name, ".json"), RepoRoot: t.TempDir(), Worktree: t.TempDir(), Workspace: t.TempDir(),
				WriteSubpaths: prof.Sandbox.WriteSubpaths,
			})
			for _, rel := range homeAgentConfigDenies {
				if want := denyWriteLine(filepath.Join(home, rel)); !strings.Contains(sbpl, want) {
					t.Errorf("%s: the SBPL has no %s", name, want)
				}
			}
		})
	}
}

func TestSandboxWrap_HomeAgentConfigDenyComesAfterTheHomeStateWriteGrant(t *testing.T) {
	home := seatHome(t)
	home, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	sbpl := renderSBPL(t, SandboxWrapRequest{Phase: "builder", RepoRoot: t.TempDir(), Worktree: t.TempDir(), Workspace: t.TempDir()})
	grant := strings.Index(sbpl, allowWriteLine(filepath.Join(home, ".gemini")))
	for _, rel := range homeAgentConfigDenies {
		at := strings.LastIndex(sbpl, denyWriteLine(filepath.Join(home, rel)))
		if grant < 0 || at < grant {
			t.Errorf("deny of %s at %d does not follow the home state grant at %d: SBPL is last-match-wins", rel, at, grant)
		}
	}
}

func TestSandboxWrap_LinuxRulesRoBindTheExistingHomeAgentConfig(t *testing.T) {
	home := seatHome(t)
	home, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	plantHomeAgentConfig(t, home)
	prefix, outcome := defaultSandboxWrapWithProbe(Deps{}, fakeProbe("linux", true))(SandboxWrapRequest{
		Phase: "builder", RepoRoot: t.TempDir(), Worktree: t.TempDir(), Workspace: t.TempDir(),
	})
	if !outcome.Applied {
		t.Fatalf("wrapper refused: %+v", outcome)
	}
	for _, rel := range homeAgentConfigDenies {
		if !hasRoBind(prefix, filepath.Join(home, rel)) {
			t.Errorf("bwrap has no --ro-bind for %s", filepath.Join(home, rel))
		}
	}
}

func TestSandboxWrap_LinuxSkipsHomeAgentConfigThatDoesNotExistSoBwrapStillStarts(t *testing.T) {
	home := seatHome(t)
	home, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	var stderr bytes.Buffer
	prefix, outcome := defaultSandboxWrapWithProbe(Deps{Stderr: &stderr}, fakeProbe("linux", true))(SandboxWrapRequest{
		Phase: "builder", RepoRoot: t.TempDir(), Worktree: t.TempDir(), Workspace: t.TempDir(),
	})
	if !outcome.Applied {
		t.Fatalf("wrapper refused: %+v", outcome)
	}
	for _, rel := range homeAgentConfigDenies {
		if hasRoBind(prefix, filepath.Join(home, rel)) {
			t.Errorf("bwrap would fail on a --ro-bind of the missing %s", filepath.Join(home, rel))
		}
		if want := filepath.Join(home, rel) + " not denied on Linux: a seat can create it"; !strings.Contains(stderr.String(), want) {
			t.Errorf("stderr has no %q: %q", want, stderr.String())
		}
	}
}

func TestWithHomeAgentConfigDeny_AHostWithNoHomeAddsNoDenyAtTheFilesystemRoot(t *testing.T) {
	t.Parallel()
	for _, goos := range []string{"darwin", "linux"} {
		if got := withHomeAgentConfigDeny(sandbox.Config{}, "", goos, io.Discard); len(got.DenyPaths) != 0 {
			t.Errorf("%s: an empty home produced denies %v", goos, got.DenyPaths)
		}
	}
}

func TestSandboxWrap_HomeAgentConfigDenyLeavesTheAgyLoginFilesWritable(t *testing.T) {
	home := seatHome(t)
	home, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	sbpl := renderSBPL(t, SandboxWrapRequest{Phase: "builder", RepoRoot: t.TempDir(), Worktree: t.TempDir(), Workspace: t.TempDir()})
	for _, rel := range []string{".gemini", ".gemini/oauth_creds.json", ".gemini/google_accounts.json", ".gemini/antigravity-cli", ".gemini/antigravity-cli/conversation_summaries.db"} {
		if strings.Contains(sbpl, denyWriteLine(filepath.Join(home, rel))) {
			t.Errorf("the SBPL denies writes to %s, which agy writes at runtime", rel)
		}
	}
}
