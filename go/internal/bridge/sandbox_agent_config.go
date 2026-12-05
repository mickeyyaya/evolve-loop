package bridge

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/sandbox"
)

var worktreeAgentConfigRelPaths = []string{".claude", ".mcp.json", ".evolve/plugin", "go/bin", ".agents"}

var homeAgentConfigRelPaths = []string{
	".gemini/settings.json",
	".gemini/config",
	".gemini/antigravity/mcp_config.json",
	".gemini/antigravity-cli/settings.json",
	".config/git",
}

func agentConfigWorktreeTargets(req SandboxWrapRequest) []string {
	var out []string
	for _, base := range []string{req.RepoRoot, req.Worktree} {
		if base == "" {
			continue
		}
		for _, rel := range worktreeAgentConfigRelPaths {
			out = append(out, pathSpellings(filepath.Join(base, rel))...)
			out = append(out, filepath.Join(canonicalOrSelf(base), rel))
		}
	}
	return out
}

func splitAgentConfigDenies(req SandboxWrapRequest) (agentConfig, other []string) {
	targets := agentConfigWorktreeTargets(req)
	for _, path := range req.DenyPaths {
		if slices.Contains(targets, path) {
			agentConfig = append(agentConfig, path)
		} else {
			other = append(other, path)
		}
	}
	return agentConfig, other
}

func skipMissingOnLinux(paths []string, goos string, warn io.Writer) []string {
	if goos != "linux" {
		return paths
	}
	var out []string
	for _, path := range paths {
		if _, err := os.Stat(path); err == nil {
			out = append(out, path)
			continue
		}
		if warn != nil {
			fmt.Fprintf(warn, "[bridge] WARN: %s not denied on Linux: a seat can create it\n", path)
		}
	}
	return out
}

func withAgentConfigDenies(req SandboxWrapRequest, goos string, warn io.Writer) []string {
	agentConfig, other := splitAgentConfigDenies(req)
	return append(other, skipMissingOnLinux(agentConfig, goos, warn)...)
}

func withHomeAgentConfigDeny(cfg sandbox.Config, home, goos string, warn io.Writer) sandbox.Config {
	if home == "" {
		return cfg
	}
	for _, rel := range homeAgentConfigRelPaths {
		spellings := skipMissingOnLinux(pathSpellings(filepath.Join(home, rel)), goos, warn)
		cfg.DenyPaths = append(slices.Clone(cfg.DenyPaths), spellings...)
	}
	return cfg
}
