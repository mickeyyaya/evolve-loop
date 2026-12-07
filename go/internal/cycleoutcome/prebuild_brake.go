package cycleoutcome

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/cycleclassify"
	"github.com/mickeyyaya/evolve-loop/go/internal/cyclestate"
	"github.com/mickeyyaya/evolve-loop/go/internal/inboxbatch"
	"github.com/mickeyyaya/evolve-loop/go/internal/inboxmover"
	"github.com/mickeyyaya/evolve-loop/go/internal/phasetiming"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const codePrebuildBrake signalcenter.Code = "INBOX_PREBUILD_BRAKE"

func init() {
	signalcenter.RegisterCode(signalcenter.ModuleInbox, codePrebuildBrake, "pre-build failures hit prebuild_brake_items distinct items with one cause inside prebuild_brake_window_cycles; parking was skipped; fields.cause, distinct_items, threshold, window_cycles, items")
}

type prebuildBrakeDecision struct {
	fired    bool
	distinct int
	items    []string
	cfg      policy.PrebuildBrakeConfig
}

func prebuildCauseFor(workspace string, cls cycleclassify.Result, systemLevel bool) string {
	if systemLevel {
		return ""
	}
	return failedPrebuildPhase(workspace, cls)
}

func failedPrebuildPhase(workspace string, cls cycleclassify.Result) string {
	if cls.Phase != "" && cyclestate.Phase(cls.Phase).IsPreBuild() {
		return cls.Phase
	}
	if entries, err := phasetiming.Read(workspace); err == nil {
		for i := len(entries) - 1; i >= 0; i-- {
			if entries[i].Phase == string(cyclestate.PhaseRetro) {
				continue
			}
			if entries[i].Verdict == "FAIL" && cyclestate.Phase(entries[i].Phase).IsPreBuild() {
				return entries[i].Phase
			}
			break
		}
	}
	if p, ok := strings.CutSuffix(cls.Source, "-report.md"); ok && cyclestate.Phase(p).IsPreBuild() {
		return p
	}
	return ""
}

func unroutedCommitted(committed []string, routed bool, routedIDs []string) []string {
	if routed || len(committed) == 0 {
		return nil
	}
	skip := make(map[string]bool, len(routedIDs))
	for _, id := range routedIDs {
		skip[id] = true
	}
	seen := make(map[string]bool, len(committed))
	var out []string
	for _, id := range committed {
		if id == "" || skip[id] || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

func evaluatePrebuildBrake(in FailureInputs, eligible []string) prebuildBrakeDecision {
	if in.SystemLevel || in.PrebuildCause == "" || in.Cycle <= 0 || len(eligible) == 0 {
		return prebuildBrakeDecision{}
	}
	cfg := resolveBrakeConfig(in.PrebuildBrake)
	seen := collectWindowCauseItems(filepath.Join(in.ProjectRoot, ".evolve", "inbox"), in.Cycle, cfg.WindowCycles, in.PrebuildCause)
	for _, id := range eligible {
		seen[id] = struct{}{}
	}
	items := sortedSetKeys(seen)
	return prebuildBrakeDecision{fired: len(items) >= cfg.Items, distinct: len(items), items: items, cfg: cfg}
}

func resolveBrakeConfig(cfg policy.PrebuildBrakeConfig) policy.PrebuildBrakeConfig {
	def := policy.DefaultPrebuildBrakeConfig()
	if cfg.Items <= 0 {
		cfg.Items = def.Items
	}
	if cfg.WindowCycles <= 0 {
		cfg.WindowCycles = def.WindowCycles
	}
	return cfg
}

func collectWindowCauseItems(inboxDir string, cycle, window int, cause string) map[string]struct{} {
	seen := map[string]struct{}{}
	for _, dir := range inboxScanDirs(inboxDir) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			id, lastCycle, itemCause, ok := readPrebuildStamp(filepath.Join(dir, e.Name()))
			if ok && itemCause == cause && inBrakeWindow(cycle, lastCycle, window) {
				seen[id] = struct{}{}
			}
		}
	}
	return seen
}

func inboxScanDirs(inboxDir string) []string {
	dirs := []string{inboxDir}
	dirs = append(dirs, inboxbatch.ProcessingCycleDirs(inboxDir)...)
	return append(dirs, filepath.Join(inboxDir, "quarantine"), filepath.Join(inboxDir, "retry"))
}

func inBrakeWindow(cycle, lastCycle, window int) bool {
	return lastCycle > 0 && cycle >= lastCycle && cycle-lastCycle < window
}

func readPrebuildStamp(path string) (id string, lastCycle int, cause string, ok bool) {
	body, err := os.ReadFile(path)
	if err != nil {
		return "", 0, "", false
	}
	var doc struct {
		ID            string `json:"id"`
		LastCycle     int    `json:"last_failure_cycle"`
		PrebuildCause string `json:"last_prebuild_cause"`
	}
	if json.Unmarshal(body, &doc) != nil {
		return "", 0, "", false
	}
	doc.ID = inboxbatch.ItemID(doc.ID, path)
	if doc.ID == "" || doc.PrebuildCause == "" || doc.LastCycle <= 0 {
		return "", 0, "", false
	}
	return doc.ID, doc.LastCycle, doc.PrebuildCause, true
}

func sortedSetKeys(set map[string]struct{}) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func applyPrebuildStampsAndSignal(in FailureInputs, eligible []string, brake prebuildBrakeDecision, stderr io.Writer) {
	if in.SystemLevel || len(eligible) == 0 {
		return
	}
	inboxDir := filepath.Join(in.ProjectRoot, ".evolve", "inbox")
	if in.PrebuildCause == "" {
		for _, id := range eligible {
			clearPrebuildCause(inboxDir, id, stderr)
		}
		return
	}
	for _, id := range eligible {
		stampPrebuildItem(inboxDir, id, in.Cycle, in.PrebuildCause, brake.fired, stderr)
	}
	if brake.fired && in.Signals != nil {
		emitPrebuildBrakeSignal(in, brake)
	}
}

func emitPrebuildBrakeSignal(in FailureInputs, brake prebuildBrakeDecision) {
	in.Signals.Emit(signalcenter.Event{
		Cycle:    in.Cycle,
		Module:   signalcenter.ModuleInbox,
		Origin:   "cycleoutcome.ApplyFailure",
		Kind:     signalcenter.KindInboxWarning,
		Severity: signalcenter.SeverityWarn,
		Code:     codePrebuildBrake,
		Reason:   fmt.Sprintf("pre-build brake fired for cause %q: %d distinct items inside %d cycles (threshold %d); parking skipped", in.PrebuildCause, brake.distinct, brake.cfg.WindowCycles, brake.cfg.Items),
		Fields: map[string]string{
			"cause":          in.PrebuildCause,
			"distinct_items": strconv.Itoa(brake.distinct),
			"threshold":      strconv.Itoa(brake.cfg.Items),
			"window_cycles":  strconv.Itoa(brake.cfg.WindowCycles),
			"items":          strings.Join(brake.items, ","),
		},
	})
}

func findInboxItemPath(inboxDir, id string) (string, bool) {
	for _, dir := range inboxScanDirs(inboxDir) {
		if path, err := inboxmover.FindFileByTaskID(dir, id); err == nil {
			return path, true
		}
	}
	return "", false
}

func stampPrebuildItem(inboxDir, id string, cycle int, cause string, braked bool, stderr io.Writer) {
	path, ok := findInboxItemPath(inboxDir, id)
	if !ok {
		return
	}
	rawCause, _ := json.Marshal(cause)
	if err := inboxmover.UpdateItemJSON(path, func(item map[string]json.RawMessage) {
		item[inboxbatch.LastPrebuildCauseField] = rawCause
		if braked && cycle > 0 {
			item[inboxbatch.LastFailureCycleField] = json.RawMessage(strconv.Itoa(cycle))
		}
	}); err != nil {
		fmt.Fprintf(stderr, "[cycleoutcome] WARN: prebuild cause stamp failed for %s: %v\n", id, err)
	}
}

func clearPrebuildCause(inboxDir, id string, stderr io.Writer) {
	path, ok := findInboxItemPath(inboxDir, id)
	if !ok {
		return
	}
	body, err := os.ReadFile(path)
	var doc map[string]json.RawMessage
	if err != nil || json.Unmarshal(body, &doc) != nil || len(doc[inboxbatch.LastPrebuildCauseField]) == 0 {
		return
	}
	if err := inboxmover.UpdateItemJSON(path, func(item map[string]json.RawMessage) {
		delete(item, inboxbatch.LastPrebuildCauseField)
	}); err != nil {
		fmt.Fprintf(stderr, "[cycleoutcome] WARN: prebuild cause clear failed for %s: %v\n", id, err)
	}
}
