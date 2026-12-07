// Package paths resolves the canonical .evolve/* filesystem layout honored
// across the Go pipeline.
package paths

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
)

type Layout struct {
	ProjectRoot string

	PluginRoot string

	EvolveDir string

	StateFile string

	CycleStateFile string

	LedgerFile string

	ProfilesDir string

	AdaptersDir string

	CapabilityDir string
}

func Resolve(lookupEnv func(string) string, cwd string) Layout {
	if lookupEnv == nil {
		lookupEnv = func(string) string { return "" }
	}

	projectRoot := lookupEnv("EVOLVE_PROJECT_ROOT")
	if projectRoot == "" {
		projectRoot = cwd
	}

	pluginRoot := lookupEnv("EVOLVE_PLUGIN_ROOT")
	if pluginRoot == "" {
		pluginRoot = projectRoot
	}

	evolveDir := EvolveDirOf(projectRoot)

	adaptersDir := filepath.Join(pluginRoot, "adapters")

	cycleStateFile := CycleStateFileFor(evolveDir, lookupEnv(ipcenv.CycleStateFileKey))

	return Layout{
		ProjectRoot:    projectRoot,
		PluginRoot:     pluginRoot,
		EvolveDir:      evolveDir,
		StateFile:      filepath.Join(evolveDir, "state.json"),
		CycleStateFile: cycleStateFile,
		LedgerFile:     filepath.Join(evolveDir, ledgerFileName),
		ProfilesDir:    filepath.Join(pluginRoot, ".evolve", "profiles"),
		AdaptersDir:    adaptersDir,
		CapabilityDir:  adaptersDir,
	}
}

func CycleStateFileFor(evolveDir, override string) string {
	if override != "" && isInside(evolveDir, override) {
		return override
	}
	return filepath.Join(evolveDir, "cycle-state.json")
}

func isInside(dir, path string) bool {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(absDir, path)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func ResolveFromEnv() Layout {
	cwd, _ := os.Getwd()
	return Resolve(os.Getenv, cwd)
}

var absFn = filepath.Abs

func AbsoluteRoot(label, p string, warn func(string)) string {
	abs, err := absFn(p)
	if err != nil {
		if warn != nil {
			warn(fmt.Sprintf("could not resolve %s %q to an absolute path (%v); worktree-phase paths may diverge across cwd boundaries", label, p, err))
		}
		return p
	}
	return abs
}

const LoopStopFile = "loop-stop"

func LoopStopPath(evolveDir string) string { return filepath.Join(evolveDir, LoopStopFile) }

const FailureDigestsDir = "failure-digests"

func FailureDigestRecordPath(evolveDir string, cycle int) string {
	return filepath.Join(evolveDir, FailureDigestsDir, "cycle-"+strconv.Itoa(cycle)+".json")
}

func BlockerRecordPath(evolveDir string, cycle int) string {
	return filepath.Join(evolveDir, FailureDigestsDir, "cycle-"+strconv.Itoa(cycle)+".blocker.json")
}

const evolveDirName = ".evolve"

const ledgerFileName = "ledger.jsonl"

func EvolveDirOf(projectRoot string) string { return filepath.Join(projectRoot, evolveDirName) }

func LedgerFileOf(projectRoot string) string {
	return filepath.Join(EvolveDirOf(projectRoot), ledgerFileName)
}

const EventChannelsDir = "events/ch"

func EventChannelsRoot(evolveDir string) string {
	return filepath.Join(evolveDir, filepath.FromSlash(EventChannelsDir))
}

func RunWorkspace(projectRoot string, cycle int) string {
	return filepath.Join(EvolveDirOf(projectRoot), "runs", "cycle-"+strconv.Itoa(cycle))
}

const PolicyFile = "policy.json"

func PolicyPath(evolveDir string) string { return filepath.Join(evolveDir, PolicyFile) }

func ProjectRootOf(evolveDir string) (string, bool) {
	clean := filepath.Clean(evolveDir)
	if filepath.Base(clean) != evolveDirName {
		return "", false
	}
	return filepath.Dir(clean), true
}

func SameFile(a, b string, followLinks bool) bool {
	stat := os.Lstat
	if followLinks {
		stat = os.Stat
	}
	ai, aerr := stat(a)
	bi, berr := stat(b)
	return aerr == nil && berr == nil && os.SameFile(ai, bi)
}
