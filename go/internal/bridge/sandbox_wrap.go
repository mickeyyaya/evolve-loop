package bridge

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/sandbox"
	"github.com/mickeyyaya/evolve-loop/go/internal/config"
)

func defaultSandboxWrap(deps Deps) SandboxWrapper {
	return defaultSandboxWrapWithProbe(deps, sandbox.Probe)
}

func effectiveSandboxMode(deps Deps) string {
	mode := strings.TrimSpace(deps.SandboxMode)
	if mode == "" {
		return config.SandboxModeAuto
	}
	switch mode {
	case config.SandboxModeOff, config.SandboxModeOn, config.SandboxModeAuto:
		return mode
	}
	if deps.Stderr != nil {
		fmt.Fprintf(deps.Stderr, "[bridge] WARN: sandbox mode %q unrecognized (want auto|on|off); treating as auto\n", mode)
	}
	return config.SandboxModeAuto
}

func defaultSandboxWrapWithProbe(deps Deps, probeFunc func() sandbox.ProbeResult) SandboxWrapper {
	return func(req SandboxWrapRequest) ([]string, WrapOutcome) {
		mode := effectiveSandboxMode(deps)
		if mode == config.SandboxModeOff {
			return nil, WrapOutcome{}
		}

		probe := probeFunc()
		wrap, reason := sandbox.ShouldWrap(sandbox.DetectNested(depEnvGetter(deps)), probe)
		if !wrap {
			if mode == config.SandboxModeOn && deps.Stderr != nil {
				fmt.Fprintf(deps.Stderr, "[bridge] WARN: sandbox.mode=on but inner sandbox not applied; phase runs UNCONFINED at the inner layer. Reason: %s\n", reason)
			}
			return nil, WrapOutcome{Cause: CauseProbe, Reason: reason}
		}

		if probe.OS == "darwin" && req.TerminalPath != "" {
			if err := validateSandboxTerminal(req.TerminalPath); err != nil {
				return deps.refuseWrap(CauseProfile, fmt.Sprintf("sandbox terminal unavailable: %v", err))
			}
		}

		home, _ := os.UserHomeDir()
		holders, err := ensureSeatHolder(home)
		if err != nil {
			return deps.refuseWrap(CauseProfile, seatHolderRefusal(err))
		}
		cfg := sandbox.Config{
			TerminalPath:    req.TerminalPath,
			RepoRoot:        req.RepoRoot,
			HomeDir:         home,
			ReadOnlyRepo:    true,
			WritePaths:      sandboxWritePaths(req),
			AllowNetwork:    req.AllowNetwork,
			DenyPaths:       withAgentConfigDenies(req, probe.OS, deps.Stderr),
			DenyReadPaths:   req.DenyReadPaths,
			OmitStoredLogin: req.HostIsolated,
		}
		if req.HostIsolated {
			cfg = withStoredLoginDeny(cfg, home)
		}
		cred := deps.dispatchCredentialDeny(deps.execStage())
		deps.warnCredentialCoversCell(cred.write, req)
		cfg.DenyReadPaths = append(slices.Clone(cfg.DenyReadPaths), cred.read...)
		cfg.DenyPaths = append(slices.Clone(cfg.DenyPaths), cred.write...)
		cfg = withSeatHolderDeny(cfg, holders...)
		cfg = withHomeAgentConfigDeny(cfg, home, probe.OS, deps.Stderr)
		cfg.ExecDenyPaths, cfg.ExecDenyRoots, cfg.ExecDenyEnforce = deps.execDeny(req.CLI, probe.OS)
		cfg.ReadIsolation = deps.readIsolation(req, home)
		gitWrites, gitDenies, err := sandboxGitWritePaths(req.Worktree, probe.OS)
		if err == nil {
			gitDenies, err = resolveSandboxDenials(gitDenies, "", "", true)
		}
		if err != nil {
			return deps.refuseWrap(CauseProfile, fmt.Sprintf("sandbox capability unavailable: %v", err))
		}
		grants, err := resolveSandboxWriteGrants(req.WriteSubpaths, req.RepoRoot, req.Worktree, req.Workspace)
		if err != nil {
			return deps.refuseWrap(CauseProfile, fmt.Sprintf("sandbox write grant unavailable: %v", err))
		}
		cfg.WritePaths = append(cfg.WritePaths, grants...)
		cfg.WritePaths = append(cfg.WritePaths, gitWrites...)
		cfg = applySeatGrants(cfg, req, holders)
		cfg.DenyPaths = append(append([]string{}, cfg.DenyPaths...), gitDenies...)
		paths := append([]string{cfg.RepoRoot}, cfg.WritePaths...)
		for i, path := range paths {
			if path == "" {
				continue
			}
			real, err := canonicalSandboxPath(path)
			if err != nil {
				return deps.refuseWrap(CauseProfile, fmt.Sprintf("sandbox path resolution failed: %v", err))
			}
			paths[i] = real
		}
		cfg.RepoRoot, cfg.WritePaths = paths[0], paths[1:]
		cfg = deps.withProtectedWrites(cfg, ownWorktree(req, cfg.WritePaths), cfg.RepoRoot)
		if cfg, err = withMessaging(cfg, req.Messaging); err != nil {
			return deps.refuseWrap(CauseProfile, fmt.Sprintf("sandbox messaging scope unavailable: %v", err))
		}
		socketDir, sockets, err := tmuxSocketGuard()
		if err != nil {
			return deps.refuseWrap(CauseProfile, fmt.Sprintf("sandbox tmux socket guard unavailable: %v", err))
		}
		cfg.DenySockets = sockets
		cfg.DenyLiterals = append(append(append(slices.Clone(cfg.DenyLiterals), socketDir), sockets...), cred.literals...)

		return osSandboxPrefix(probe.OS, deps, req, cfg)
	}
}

func applySeatGrants(cfg sandbox.Config, req SandboxWrapRequest, holders []string) sandbox.Config {
	if req.SeatRoot == "" {
		return cfg
	}
	real := canonicalOrSelf(req.SeatRoot)
	cfg.WritePaths = append(slices.Clone(cfg.WritePaths), req.SeatRoot)
	cfg.ReadOnlyFiles = existingFiles(seatFrozenFiles(real)...)
	cfg.DenyWritePaths = append(slices.Clone(cfg.DenyWritePaths), holders...)
	cfg.DenyLiterals = append(slices.Clone(cfg.DenyLiterals), req.SeatRoot)
	if real != req.SeatRoot {
		cfg.DenyLiterals = append(cfg.DenyLiterals, real)
	}
	return cfg
}

func osSandboxPrefix(goos string, deps Deps, req SandboxWrapRequest, cfg sandbox.Config) ([]string, WrapOutcome) {
	switch goos {
	case "darwin":
		sbpl := sandbox.GenerateSBPL(cfg)
		sbplDir := req.Workspace
		if req.Workspace != "" {
			mk := deps.MkScratchDir
			if mk == nil {
				mk = os.MkdirTemp
			}
			if d, err := mk(req.Workspace, "sbprofile-"); err == nil {
				sbplDir = d
			} else if deps.Stderr != nil {
				fmt.Fprintf(deps.Stderr, "[bridge] WARN: per-invocation sandbox profile dir failed (%v); using shared workspace profile (isolation lost)\n", err)
			}
		}
		sbplPath := filepath.Join(sbplDir, "sandbox-"+req.Phase+".sb")
		if err := os.WriteFile(sbplPath, []byte(sbpl), 0o644); err != nil {
			return deps.refuseWrap(CauseProfile, fmt.Sprintf("sandbox profile unavailable: %v", err))
		}
		return []string{"sandbox-exec", "-f", sbplPath}, WrapOutcome{Applied: true}
	case "linux":
		_, mustExist := splitAgentConfigDenies(req)
		for _, path := range append(mustExist, req.DenyReadPaths...) {
			info, err := os.Stat(path)
			if err != nil || (!info.IsDir() && slices.Contains(req.DenyReadPaths, path)) {
				return deps.refuseWrap(CauseProfile, fmt.Sprintf("sandbox policy unavailable: Linux denial target %q must exist; read denials require directories (stat: %v)", path, err))
			}
		}
		return append([]string{"bwrap"}, sandbox.BwrapPrefix(cfg)...), WrapOutcome{Applied: true}
	default:
		return nil, WrapOutcome{Cause: CauseProbe, Reason: sandbox.UnsupportedOSReason(goos)}
	}
}

func sandboxWritePaths(req SandboxWrapRequest) []string {
	out := []string{}
	if req.Worktree != "" {
		out = append(out, req.Worktree)
	}
	if req.Workspace != "" {
		out = append(out, req.Workspace)
	}
	out = append(out, "/tmp")
	return out
}

func depEnvGetter(deps Deps) func(string) string {
	return func(k string) string {
		if deps.Env != nil {
			if v := deps.Env[k]; v != "" {
				return v
			}
		}
		if deps.LookupEnv != nil {
			if v, ok := deps.LookupEnv(k); ok {
				return v
			}
		}
		return ""
	}
}

const modelNetworkRequired = true

func sandboxPrefixForLaunch(deps Deps, cfg *Config, terminalPath string) ([]string, WrapOutcome) {
	if cfg == nil || cfg.Worktree == "" && !cfg.RequireSandbox {
		return nil, WrapOutcome{}
	}
	if deps.SandboxWrap == nil {
		return nil, WrapOutcome{}
	}
	if !cfg.AllowNetwork && deps.Stderr != nil {
		fmt.Fprintf(deps.Stderr, "[bridge] WARN: source-writing phase %q has sandbox.allow_network=false; forcing true (a sandboxed model-reaching CLI cannot boot with network denied)\n", cfg.Agent)
	}
	return deps.SandboxWrap(SandboxWrapRequest{
		CLI:           cfg.CLI,
		Tag:           cfg.DispatchID,
		TerminalPath:  terminalPath,
		Phase:         cfg.Agent,
		Workspace:     cfg.Workspace,
		Worktree:      cfg.Worktree,
		RepoRoot:      cfg.ProjectRoot,
		AllowNetwork:  modelNetworkRequired,
		DenyPaths:     cfg.DenyPaths,
		DenyReadPaths: cfg.DenyReadPaths,
		WriteSubpaths: cfg.SandboxWriteSubpaths,
		HostIsolated:  cfg.Decision.HostIsolated,
		SeatRoot:      cfg.Decision.Dir,
		Messaging:     cfg.Messaging,
	})
}

func shellQuotePOSIX(s string) string {
	if s == "" {
		return "''"
	}
	safe := true
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z',
			c >= 'A' && c <= 'Z',
			c >= '0' && c <= '9',
			c == '-', c == '_', c == '/', c == '.',
			c == ',', c == '+', c == ':', c == '@', c == '%':
			continue
		default:
			safe = false
		}
		if !safe {
			break
		}
	}
	if safe {
		return s
	}
	var b strings.Builder
	b.WriteByte('\'')
	for i := 0; i < len(s); i++ {
		if s[i] == '\'' {
			b.WriteString(`'\''`)
			continue
		}
		b.WriteByte(s[i])
	}
	b.WriteByte('\'')
	return b.String()
}

func joinPrefixForTmux(prefix []string) string {
	parts := make([]string, len(prefix))
	for i, p := range prefix {
		parts[i] = shellQuotePOSIX(p)
	}
	return strings.Join(parts, " ")
}

func wrapHeadlessInvocation(deps Deps, cfg *Config, name string, args []string) (wrappedName string, wrappedArgs []string, wrapped WrapOutcome) {
	prefix, wrapped := sandboxPrefixForLaunch(deps, cfg, "")
	if !wrapped.Applied {
		return name, args, wrapped
	}
	newArgs := make([]string, 0, len(prefix)-1+1+len(args))
	newArgs = append(newArgs, prefix[1:]...)
	newArgs = append(newArgs, name)
	newArgs = append(newArgs, args...)
	return prefix[0], newArgs, wrapped
}

func sandboxRequiredButUnavailable(deps Deps, cfg *Config, wrapped WrapOutcome) bool {
	if cfg == nil || !cfg.RequireSandbox || wrapped.Applied {
		return false
	}
	ok, optOut, reason := sandbox.ConfinementSatisfied(
		sandbox.DetectNested(depEnvGetter(deps)),
		strings.TrimSpace(deps.SandboxMode))
	if ok {
		if optOut && deps.Stderr != nil {
			fmt.Fprintf(deps.Stderr, "[bridge] WARN: --sandbox-off — host opt-out honoured; phase %q runs UNCONFINED despite its sandbox requirement\n", cfg.Agent)
		}
		return false
	}
	if deps.Stderr != nil {
		fmt.Fprintf(deps.Stderr, "[bridge] sandbox requirement unsatisfied: %s\n", wrapped.describe(reason))
	}
	return true
}

func storedLoginDeny(home string) []string {
	dir := filepath.Join(home, ".claude")
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return nil
	}
	return pathSpellings(dir)
}

const storedLoginJSON = ".claude.json"

func storedLoginMask(home string) []string {
	return existingFiles(pathSpellings(filepath.Join(home, storedLoginJSON))...)
}

func seatFrozenFiles(seatRoot string) []string {
	return []string{filepath.Join(seatRoot, storedLoginJSON), filepath.Join(seatRoot, seatSettingsName)}
}

func existingFiles(candidates ...string) []string {
	var out []string
	for _, f := range candidates {
		if info, err := os.Stat(f); err == nil && info.Mode().IsRegular() {
			out = append(out, f)
		}
	}
	return out
}

func withStoredLoginDeny(cfg sandbox.Config, home string) sandbox.Config {
	dir, files := storedLoginDeny(home), storedLoginMask(home)
	cfg.DenyReadPaths = append(slices.Clone(cfg.DenyReadPaths), dir...)
	cfg.MaskFiles = files
	cfg.DenyWritePaths = append(slices.Clone(cfg.DenyWritePaths), append(slices.Clone(dir), files...)...)
	return cfg
}
