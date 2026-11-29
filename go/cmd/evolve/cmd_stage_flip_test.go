package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/ledger"
	"github.com/mickeyyaya/evolve-loop/go/internal/gatecontract"
	"github.com/mickeyyaya/evolve-loop/go/internal/gateregistry"
	"github.com/mickeyyaya/evolve-loop/go/internal/looppreflight"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/ship"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/stageevidence"
)

const (
	flipKey    = "held_proposals.stage"
	flipPolicy = `{"held_proposals":{"stage":"shadow"}}`
)

func flipEntry(withActor bool) gatecontract.Entry {
	shadow := &gatecontract.Shadow{PolicyKey: flipKey}
	if withActor {
		shadow.Enforce = func(context.Context, gatecontract.StageInput, gatecontract.Decision) error { return nil }
	}
	return gatecontract.Entry{Name: flipKey, Shadow: shadow}
}

func flipReq(withActor, ready bool, current string) flipRequest {
	return flipRequest{Entry: flipEntry(withActor), Result: stageevidence.Result{Key: flipKey, Ready: ready, Version: "v1", ChainDigest: "cd"}, Current: current, Digest: "pd", Reason: "r"}
}

func noPolicyWrite(t *testing.T) func() error {
	t.Helper()
	return func() error {
		t.Error("policy.json was changed")
		return nil
	}
}

func TestFlipWritesTheRecordThenThePolicyInThatOrder(t *testing.T) {
	t.Parallel()
	store := &fakeMigrateStore{}
	var order []string
	apply := func() error {
		order = append(order, "policy:after-"+strings.Join(store.writes, ","))
		return nil
	}
	outcome, err := flipStage(context.Background(), store, apply, flipReq(true, true, "shadow"))
	if err != nil || outcome != flipWritten {
		t.Fatalf("outcome %q err %v", outcome, err)
	}
	if !slices.Equal(order, []string{"policy:after-flip:" + flipKey}) {
		t.Fatalf("order = %q, want the record written before the policy", order)
	}
	if got := store.set.Flips[0]; got.Origin != stageevidence.OriginVerified || got.Value != "enforce" || got.PolicyDigest != "pd" {
		t.Fatalf("record = %+v", got)
	}
}

func TestFlipRefusalsWriteNothing(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		req  flipRequest
		want error
	}{
		"not ready":        {flipReq(true, false, "shadow"), stageevidence.ErrNotReady},
		"no enforce actor": {flipReq(false, true, "shadow"), stageevidence.ErrNoEnforceActor},
	}
	for name, c := range cases {
		store := &fakeMigrateStore{}
		_, err := flipStage(context.Background(), store, noPolicyWrite(t), c.req)
		if !errors.Is(err, c.want) || len(store.writes) != 0 {
			t.Errorf("%s: err %v writes %q, want %v and no write", name, err, store.writes, c.want)
		}
	}
}

func TestFlipRecordFailureLeavesThePolicyUntouched(t *testing.T) {
	t.Parallel()
	store := &fakeMigrateStore{failFlipAt: 1}
	_, err := flipStage(context.Background(), store, noPolicyWrite(t), flipReq(true, true, "shadow"))
	if !errors.Is(err, errStoreDown) || len(store.set.Flips) != 0 {
		t.Fatalf("err %v flips %v, want the store error and no record", err, store.set.Flips)
	}
}

func TestFlipPolicyFailureLeavesAPendingRecordThatTheNextRunFinishes(t *testing.T) {
	t.Parallel()
	store := &fakeMigrateStore{}
	down := errors.New("disk full")
	_, err := flipStage(context.Background(), store, func() error { return down }, flipReq(true, true, "shadow"))
	if !errors.Is(err, ErrFlipPolicyWrite) || len(store.set.Flips) != 1 {
		t.Fatalf("err %v flips %v, want ErrFlipPolicyWrite and one record", err, store.set.Flips)
	}
	if state := stageevidence.StateOf(flipKey, "shadow", store.set); state != stageevidence.StateFlipPending {
		t.Fatalf("state = %q, want flip pending", state)
	}
	applied := 0
	outcome, err := flipStage(context.Background(), store, func() error { applied++; return nil }, flipReq(false, false, "shadow"))
	if err != nil || outcome != flipFinished || applied != 1 || len(store.set.Flips) != 1 {
		t.Fatalf("second run: outcome %q err %v applied %d flips %d, want finished with no new record", outcome, err, applied, len(store.set.Flips))
	}
}

func TestFlipOfAKeyAlreadyEnforcedWithARecordWritesNothing(t *testing.T) {
	t.Parallel()
	store := &fakeMigrateStore{set: stageevidence.FlipSet{Flips: []stageevidence.Flip{{V: 1, Key: flipKey, Value: "enforce", Origin: stageevidence.OriginVerified}}}}
	outcome, err := flipStage(context.Background(), store, noPolicyWrite(t), flipReq(true, true, "enforce"))
	if err != nil || outcome != flipAlready || store.flips != 0 {
		t.Fatalf("outcome %q err %v appends %d", outcome, err, store.flips)
	}
}

func TestFlipReadFailureStopsBeforeAnyWrite(t *testing.T) {
	t.Parallel()
	store := &fakeMigrateStore{readErr: errStoreDown}
	if _, err := flipStage(context.Background(), store, noPolicyWrite(t), flipReq(true, true, "shadow")); !errors.Is(err, errStoreDown) {
		t.Fatalf("err = %v", err)
	}
}

func TestSetStageValueChangesOnlyTheNamedValue(t *testing.T) {
	t.Parallel()
	raw := []byte("{\n  \"b\": {\"stage\": \"shadow\"},\n  \"held_proposals\": {\n    \"x\": \"shadow\",\n    \"stage\" :  \"shadow\"\n  }\n}\n")
	got, err := setStageValue(raw, flipKey, "enforce")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(string(raw), "\"stage\" :  \"shadow\"", "\"stage\" :  \"enforce\"", 1)
	if string(got) != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestSetStageValueInsertsAnAbsentPathAndKeepsEveryOtherByte(t *testing.T) {
	t.Parallel()
	cases := map[string]struct{ prefix, inserted, suffix string }{
		"absent top-level path in a non-empty root": {`{"other":1`, `,"held_proposals":{"stage":"enforce"}`, `}`},
		"absent path in an empty root":              {`{`, `"held_proposals":{"stage":"enforce"}`, `}`},
		"parent exists and has members":             {`{"held_proposals":{"x":1`, `,"stage":"enforce"`, `},"after":2}`},
		"parent exists and is empty":                {`{"held_proposals":{`, `"stage":"enforce"`, ` }}`},
		"formatted file keeps its whitespace":       {"{\n  \"held_proposals\": {\n    \"x\": 1", `,"stage":"enforce"`, "\n  }\n}\n"},
		"absent middle segment":                     {`{"a":{"b":1`, `,"held_proposals":{"stage":"enforce"}`, `}}`},
	}
	for name, c := range cases {
		raw := c.prefix + c.suffix
		key := flipKey
		if strings.HasPrefix(name, "absent middle") {
			key = "a.held_proposals.stage"
		}
		got, err := setStageValue([]byte(raw), key, "enforce")
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if string(got) != c.prefix+c.inserted+c.suffix || !strings.HasPrefix(string(got), c.prefix) || !strings.HasSuffix(string(got), c.suffix) {
			t.Errorf("%s: got %q, want %q", name, got, c.prefix+c.inserted+c.suffix)
		}
		if !json.Valid(got) {
			t.Errorf("%s: result is not valid JSON: %q", name, got)
		}
	}
}

func TestSetStageValueSplicesAPresentKeyWithoutMovingOtherBytes(t *testing.T) {
	t.Parallel()
	raw := `{"held_proposals":{"stage":"shadow","x":1}}`
	got, err := setStageValue([]byte(raw), flipKey, "enforce")
	if err != nil || string(got) != `{"held_proposals":{"stage":"enforce","x":1}}` {
		t.Fatalf("got %q err %v", got, err)
	}
}

func TestSetStageValueRefusesANonObjectOnThePathAndANonStringLeaf(t *testing.T) {
	t.Parallel()
	for name, raw := range map[string]string{
		"leaf not a string": `{"held_proposals":{"stage":true}}`,
		"parent not obj":    `{"held_proposals":"x"}`,
		"parent is array":   `{"held_proposals":[1]}`,
		"not an object":     `[1]`,
		"unterminated":      `{"held_proposals":`,
		"bad key":           `{1:2}`,
	} {
		if _, err := setStageValue([]byte(raw), flipKey, "enforce"); !errors.Is(err, ErrStagePolicyPathBlocked) {
			t.Errorf("%s: err = %v, want ErrStagePolicyPathBlocked", name, err)
		}
	}
}

func TestStagePolicyApplierWritesAtomicallyAndGuardsTheResolvedValue(t *testing.T) {
	t.Parallel()
	root := stageProjectRoot(t, `{"held_proposals":{"stage":"shadow"}}`)
	path := filepath.Join(root, ".evolve", "policy.json")
	raw, _ := os.ReadFile(path)
	if err := stagePolicyApplier(root, flipKey, raw)(); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(path)
	if string(after) != `{"held_proposals":{"stage":"enforce"}}` {
		t.Fatalf("policy = %s", after)
	}
	entries, _ := os.ReadDir(filepath.Join(root, ".evolve"))
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp.") {
			t.Errorf("temp file %s left behind", e.Name())
		}
	}
	if err := stagePolicyApplier(root, flipKey, []byte(`{"held_proposals":"x"}`))(); !errors.Is(err, ErrStagePolicyPathBlocked) {
		t.Errorf("blocked path: err = %v", err)
	}
	if err := stagePolicyApplier(root, "audit_cascade.stage", []byte(`{"audit_cascade":{"stage":"shadow"}}`))(); !errors.Is(err, ErrStagePolicyUnresolved) {
		t.Errorf("a key that does not resolve to enforce: err = %v, want ErrStagePolicyUnresolved", err)
	}
	if err := stagePolicyApplier(root, "healing.detector.stage", []byte(`{"healing":{"detector":{"stage":"shadow"}}}`))(); err == nil {
		t.Error("a policy that the parser refuses after the edit must be refused")
	}
	if err := stagePolicyApplier(root, flipKey, []byte(`{"held_proposals":{"stage":"shadow"}`))(); err == nil {
		t.Error("a policy that does not parse must be refused")
	}
}

func TestWritePolicyAtomicallyFailsLoudlyOnAMissingDirectory(t *testing.T) {
	t.Parallel()
	if err := writePolicyAtomically(filepath.Join(t.TempDir(), "no", "policy.json"), []byte("{}")); err == nil {
		t.Fatal("a write into a missing directory returned nil")
	}
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "policy.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writePolicyAtomically(filepath.Join(dir, "policy.json"), []byte("{}")); err == nil {
		t.Fatal("a rename onto a directory returned nil")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*.tmp.*")); len(left) != 0 {
		t.Errorf("temp files left: %v", left)
	}
}

func TestStageFlipVerbRefusesAKeyWithoutAnActorAndChangesNothing(t *testing.T) {
	t.Parallel()
	root := stageProjectRoot(t, flipPolicy)
	before, _ := os.ReadFile(filepath.Join(root, ".evolve", "policy.json"))
	_, _, code := runStageVerb(t, "flip", flipKey, "enforce", "--project-root", root)
	if code != cliExitRefused {
		t.Fatalf("exit %d, want %d", code, cliExitRefused)
	}
	after, _ := os.ReadFile(filepath.Join(root, ".evolve", "policy.json"))
	set, err := ledger.New(filepath.Join(root, ".evolve")).FlipRecords(context.Background())
	if string(before) != string(after) || err != nil || len(set.Flips) != 0 {
		t.Fatalf("policy changed %v, records %+v err %v", string(before) != string(after), set, err)
	}
}

func TestStageFlipVerbUsageAndInputErrors(t *testing.T) {
	t.Parallel()
	root := stageProjectRoot(t, flipPolicy)
	cases := map[string]struct {
		args []string
		code int
	}{
		"no args":         {[]string{"flip"}, cliExitUsage},
		"not enforce":     {[]string{"flip", flipKey, "shadow"}, cliExitUsage},
		"bad flag":        {[]string{"flip", flipKey, "enforce", "--nope"}, cliExitUsage},
		"unknown key":     {[]string{"flip", "no.such.stage", "enforce", "--project-root", root}, cliExitUsage},
		"flags after key": {[]string{"flip", flipKey, "enforce", "--reason", "x", "--project-root", root}, cliExitRefused},
		"key after flags": {[]string{"flip", "--reason", "x", "--project-root", root, flipKey, "enforce"}, cliExitRefused},
		"one positional":  {[]string{"flip", "--reason", "x", flipKey}, cliExitUsage},
	}
	for name, c := range cases {
		if _, _, code := runStageVerb(t, c.args...); code != c.code {
			t.Errorf("%s: exit %d, want %d", name, code, c.code)
		}
	}
}

func TestReportFlipMapsEachErrorToAnExitCode(t *testing.T) {
	t.Parallel()
	var out, errOut strings.Builder
	run := flipRun{entry: flipEntry(true), stdout: &out, stderr: &errOut}
	if run.report(flipWritten, nil) != cliExitOK || !strings.Contains(out.String(), flipKey) {
		t.Error("success must exit 0 and name the key")
	}
	for err, want := range map[error]int{
		&stageevidence.NotReadyError{}:  cliExitRefused,
		stageevidence.ErrNoEnforceActor: cliExitRefused,
		ErrFlipPolicyWrite:              cliExitIO,
		errStoreDown:                    cliExitIO,
	} {
		if got := run.report("", err); got != want {
			t.Errorf("%v: exit %d, want %d", err, got, want)
		}
	}
}

func TestFlipReasonNamesTheVerifiedEvidence(t *testing.T) {
	t.Parallel()
	got := flipReason(stageevidence.Result{Version: "v9", ChainDigest: "c9", FirstID: 3, LastID: 7, Decisions: 4}, "by dan")
	for _, part := range []string{"v9", "c9", "3 to 7", "4 decisions", "by dan"} {
		if !strings.Contains(got, part) {
			t.Errorf("reason %q lacks %q", got, part)
		}
	}
	if strings.Contains(flipReason(stageevidence.Result{}, ""), "; ") {
		t.Error("an empty operator note must add no suffix")
	}
}

func TestPreflightRefusesEnforceWithoutFlipRecord(t *testing.T) {
	t.Parallel()
	effective := map[string]string{"a.stage": "enforce", "b.stage": "shadow"}
	eff := func() (map[string]string, error) { return effective, nil }
	ld := ledger.New(t.TempDir())
	source := stageContractSource(stageContractInput{Effective: eff, Records: ld, GenesisRequired: requiredFlag(false)})
	before, err := source()
	if err != nil || before.Err() != nil || len(before.Findings) != 1 {
		t.Fatalf("before the genesis record: %+v err %v, want report only", before, err)
	}
	if c := looppreflight.CheckStageContract(source); c.Level == looppreflight.LevelHalt {
		t.Fatalf("before the genesis record the check halted: %+v", c)
	}
	if _, err := migrateStages(context.Background(), ld, migrateRequest{Effective: effective, Digest: "d"}); err != nil {
		t.Fatal(err)
	}
	if res, err := source(); err != nil || res.Err() != nil {
		t.Fatalf("the migrated key was refused: %+v err %v", res, err)
	}
	effective["c.stage"] = "enforce"
	res, err := source()
	var typed *stageevidence.UnrecordedError
	if err != nil || !errors.Is(res.Err(), stageevidence.ErrEnforceWithoutFlipRecord) || !errors.As(res.Err(), &typed) || !slices.Equal(typed.Keys, []string{"c.stage"}) {
		t.Fatalf("after the genesis record: %+v err %v, want a typed refusal of c.stage", res, err)
	}
	if c := looppreflight.CheckStageContract(source); c.Level != looppreflight.LevelHalt {
		t.Fatalf("after the genesis record the loop-start check did not halt: %+v", c)
	}
	if err := ld.AppendStageFlip(context.Background(), stageevidence.Flip{V: 1, Key: "c.stage", Value: "enforce", Origin: stageevidence.OriginVerified}); err != nil {
		t.Fatal(err)
	}
	if res, err := source(); err != nil || res.Err() != nil {
		t.Fatalf("a verified flip record did not clear the refusal: %+v err %v", res, err)
	}
}

func TestStageStatusListsEveryRow(t *testing.T) {
	t.Parallel()
	root := stageProjectRoot(t, migratePolicy)
	if _, _, code := runStageVerb(t, "migrate", "--project-root", root); code != cliExitOK {
		t.Fatal("migrate failed")
	}
	ld := ledger.New(filepath.Join(root, ".evolve"))
	pending := stageevidence.Flip{V: 1, Key: "swarm.stage", Value: "enforce", Origin: stageevidence.OriginVerified}
	if err := ld.AppendStageFlip(context.Background(), pending); err != nil {
		t.Fatal(err)
	}
	out, errOut, code := runStageVerb(t, "status", "--json", "--project-root", root)
	if code != cliExitOK {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	var rows []stageStatusRow
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatal(err)
	}
	entries := gateregistry.StageEntries()
	if len(rows) != len(entries) {
		t.Fatalf("%d rows, want %d", len(rows), len(entries))
	}
	states := map[string]stageevidence.FlipState{}
	for i, row := range rows {
		states[row.Key] = row.State
		if row.Key != entries[i].Shadow.PolicyKey || len(row.Rules) != len(stageRuleNames) {
			t.Fatalf("row %d = %+v, want key %s and %d rules", i, row, entries[i].Shadow.PolicyKey, len(stageRuleNames))
		}
	}
	if states["held_proposals.stage"] != stageevidence.StateGrandfathered || states["swarm.stage"] != stageevidence.StateFlipPending || states[stageVerbKey] != stageevidence.StateNotEnforced {
		t.Fatalf("states = grandfathered %q pending %q plain %q", states["held_proposals.stage"], states["swarm.stage"], states[stageVerbKey])
	}
	if text, _, code := runStageVerb(t, "status", "--project-root", root); code != cliExitOK || strings.Count(text, "\n") != len(entries) || !strings.Contains(text, "state=flip_pending") || !strings.Contains(text, "S3.actor=fail") {
		t.Fatalf("text output wrong: exit %d lines %d", code, strings.Count(text, "\n"))
	}
}

func TestStageRulesReadTheEntryAndTheChain(t *testing.T) {
	t.Parallel()
	shadow := &gatecontract.Shadow{
		PolicyKey: flipKey, Signal: ship.CodeHoldShadow, Fields: []string{"f"}, EmitSites: []gatecontract.EmitSite{{Path: "p"}},
		Decide: func(context.Context, gatecontract.StageInput) (gatecontract.Decision, error) {
			return gatecontract.Decision{}, nil
		},
		Enforce: func(context.Context, gatecontract.StageInput, gatecontract.Decision) error { return nil },
		Score: func(context.Context, []gatecontract.EvidenceRecord) (gatecontract.StageVerdict, error) {
			return gatecontract.StageVerdict{}, nil
		},
		Promotion: gatecontract.Promotion{MinDecisions: 5}, Closure: []string{"internal/x"},
	}
	good := stageevidence.Result{Scorer: "s", Version: "v"}
	passes := func(rows []stageRuleRow) map[string]bool {
		m := map[string]bool{}
		for _, r := range rows {
			m[r.Rule] = r.Pass
		}
		return m
	}
	entry := gatecontract.Entry{Shadow: shadow}
	for rule, ok := range passes(stageRules(entry, good)) {
		if !ok {
			t.Errorf("a complete entry fails %s", rule)
		}
	}
	broken := stageevidence.Result{Scorer: "", Version: "", Error: "broken-chain", IncompleteScopes: []string{"cycle 1"}}
	got := passes(stageRules(gatecontract.Entry{Shadow: &gatecontract.Shadow{}}, broken))
	for _, rule := range stageRuleNames {
		if got[rule] {
			t.Errorf("an empty entry on a broken chain passes %s", rule)
		}
	}
	if !passes(stageRules(entry, stageevidence.Result{Scorer: "s", Version: "v", Error: stageevidence.ErrorCodeEmptyChain}))[ruleChainIntact] {
		t.Error("an empty chain is not a broken chain: the chain-intact row must pass")
	}
	mutated := func(change func(*gatecontract.Shadow)) map[string]bool {
		copied := *shadow
		change(&copied)
		return passes(stageRules(gatecontract.Entry{Shadow: &copied}, good))
	}
	cases := map[string]struct {
		change func(*gatecontract.Shadow)
		rule   string
	}{
		"an unregistered signal":    {func(s *gatecontract.Shadow) { s.Signal = "NOT_A_CODE" }, ruleDeclared},
		"no emit site":              {func(s *gatecontract.Shadow) { s.EmitSites = nil }, ruleDeclared},
		"no would fields":           {func(s *gatecontract.Shadow) { s.Fields = nil }, ruleDeclared},
		"no decider":                {func(s *gatecontract.Shadow) { s.Decide = nil }, ruleDecider},
		"no enforce actor":          {func(s *gatecontract.Shadow) { s.Enforce = nil }, ruleActor},
		"no scorer":                 {func(s *gatecontract.Shadow) { s.Score = nil }, ruleScorerMin},
		"no minimum decision count": {func(s *gatecontract.Shadow) { s.Promotion = gatecontract.Promotion{} }, ruleScorerMin},
	}
	for name, c := range cases {
		if mutated(c.change)[c.rule] {
			t.Errorf("%s: row %s must fail", name, c.rule)
		}
	}
	if len(stageRuleNames) != 8 || slices.Contains(stageRuleNames, "S5") {
		t.Errorf("rows = %v, want eight rows named after their checks and no S5 row", stageRuleNames)
	}
}

const unresolvedPolicy = `{"pr":{"merge_window":{"stage":"enforce"}}}`

const curatorPolicy = `{"inbox":{"curator":{"stage":"shadow"}}}`

func entryWithTestActor(t *testing.T) gatecontract.Entry {
	t.Helper()
	entry, ok := lookupStageEntry(stageVerbKey)
	if !ok {
		t.Fatal("no entry for the fixture key")
	}
	shadow := *entry.Shadow
	shadow.Enforce = func(context.Context, gatecontract.StageInput, gatecontract.Decision) error { return nil }
	entry.Shadow = &shadow
	return entry
}

func TestFlipVerbEndToEndWritesTheRecordAndThePolicyThenIsIdempotent(t *testing.T) {
	t.Parallel()
	root := stageProjectRoot(t, curatorPolicy)
	version := stageVersion(t, root)
	chain := stageChainFile(t, version, map[string]string{"would_stop": "false"}, map[string]string{"would_stop": "false"})
	flags := flipFlags{chainPath: chain, projectRoot: root, reason: "by test"}
	var out, errOut strings.Builder
	if code := flipEntryVerb(entryWithTestActor(t), flags, &out, &errOut); code != cliExitOK {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	policyAfter, _ := os.ReadFile(filepath.Join(root, ".evolve", "policy.json"))
	if string(policyAfter) != `{"inbox":{"curator":{"stage":"enforce"}}}` {
		t.Fatalf("policy = %s", policyAfter)
	}
	ld := ledger.New(filepath.Join(root, ".evolve"))
	set, err := ld.FlipRecords(context.Background())
	if err != nil || len(set.Flips) != 1 || set.Flips[0].Origin != stageevidence.OriginVerified || !strings.Contains(set.Flips[0].Reason, version) {
		t.Fatalf("records = %+v err %v", set, err)
	}
	policyPath := filepath.Join(root, ".evolve", "policy.json")
	statBefore, err := os.Stat(policyPath)
	if err != nil {
		t.Fatal(err)
	}
	var secondOut, secondErr strings.Builder
	if code := flipEntryVerb(entryWithTestActor(t), flags, &secondOut, &secondErr); code != cliExitOK {
		t.Fatalf("second run exit %d: %s", code, secondErr.String())
	}
	if want := "stage flip: " + stageVerbKey + ": " + string(flipAlready) + "\n"; secondOut.String() != want {
		t.Fatalf("second run stdout %q, want %q", secondOut.String(), want)
	}
	statAfter, err := os.Stat(policyPath)
	if err != nil || !os.SameFile(statBefore, statAfter) || !statBefore.ModTime().Equal(statAfter.ModTime()) {
		t.Fatalf("the second run rewrote policy.json (err %v)", err)
	}
	if again, _ := ld.FlipRecords(context.Background()); len(again.Flips) != 1 {
		t.Fatalf("second run wrote %d records, want 1", len(again.Flips))
	}
}

func TestFlipVerbReadsThePolicyUnderTheLockAndKeepsAnEditMadeBeforeIt(t *testing.T) {
	root := stageProjectRoot(t, curatorPolicy)
	chain := stageChainFile(t, stageVersion(t, root), map[string]string{"would_stop": "false"}, map[string]string{"would_stop": "false"})
	path := filepath.Join(root, ".evolve", "policy.json")
	edited := `{"inbox":{"curator":{"stage":"shadow"}},"preflight":{"min_free_gib":2}}`
	prev := stageFlipLock
	t.Cleanup(func() { stageFlipLock = prev })
	stageFlipLock = func(lockPath string) (func(), error) {
		if err := os.WriteFile(path, []byte(edited), 0o644); err != nil {
			return nil, err
		}
		return prev(lockPath)
	}
	var out, errOut strings.Builder
	if code := flipEntryVerb(entryWithTestActor(t), flipFlags{chainPath: chain, projectRoot: root}, &out, &errOut); code != cliExitOK {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	if after, _ := os.ReadFile(path); string(after) != `{"inbox":{"curator":{"stage":"enforce"}},"preflight":{"min_free_gib":2}}` {
		t.Fatalf("policy = %s, want the edit made before the lock kept and the key flipped", after)
	}
}

func TestFlipVerbStopsWhenThePolicyIsGoneOnceTheLockIsHeld(t *testing.T) {
	root := stageProjectRoot(t, curatorPolicy)
	chain := stageChainFile(t, stageVersion(t, root), map[string]string{"would_stop": "false"}, map[string]string{"would_stop": "false"})
	prev := stageFlipLock
	t.Cleanup(func() { stageFlipLock = prev })
	stageFlipLock = func(lockPath string) (func(), error) {
		if err := os.Remove(filepath.Join(root, ".evolve", "policy.json")); err != nil {
			return nil, err
		}
		return prev(lockPath)
	}
	var out, errOut strings.Builder
	code := flipEntryVerb(entryWithTestActor(t), flipFlags{chainPath: chain, projectRoot: root}, &out, &errOut)
	set, _ := ledger.New(filepath.Join(root, ".evolve")).FlipRecords(context.Background())
	if code != cliExitIO || len(set.Flips) != 0 {
		t.Fatalf("exit %d records %d, want an IO exit and no flip record", code, len(set.Flips))
	}
}

func TestFlipVerbRefusesAFaultyChainAndChangesNothing(t *testing.T) {
	t.Parallel()
	root := stageProjectRoot(t, curatorPolicy)
	chain := stageChainFile(t, stageVersion(t, root), map[string]string{"would_stop": "false"}, map[string]string{"would_stop": "true"})
	var out, errOut strings.Builder
	code := flipEntryVerb(entryWithTestActor(t), flipFlags{chainPath: chain, projectRoot: root}, &out, &errOut)
	after, _ := os.ReadFile(filepath.Join(root, ".evolve", "policy.json"))
	set, _ := ledger.New(filepath.Join(root, ".evolve")).FlipRecords(context.Background())
	if code != cliExitRefused || string(after) != curatorPolicy || len(set.Flips) != 0 {
		t.Fatalf("exit %d policy %s records %d", code, after, len(set.Flips))
	}
}

func TestFlipVerbReportsEachUnreadableInput(t *testing.T) {
	t.Parallel()
	var out, errOut strings.Builder
	entry := entryWithTestActor(t)
	if code := flipEntryVerb(entry, flipFlags{projectRoot: t.TempDir()}, &out, &errOut); code != cliExitIO {
		t.Errorf("missing policy: exit %d, want %d", code, cliExitIO)
	}
	badPolicy := stageProjectRoot(t, `{"unknown_key":1}`)
	if code := flipEntryVerb(entry, flipFlags{projectRoot: badPolicy}, &out, &errOut); code != cliExitIO {
		t.Errorf("unparsable policy: exit %d, want %d", code, cliExitIO)
	}
	noGo := stageProjectRoot(t, curatorPolicy)
	if err := os.Remove(filepath.Join(noGo, "go", "go.mod")); err != nil {
		t.Fatal(err)
	}
	if code := flipEntryVerb(entry, flipFlags{projectRoot: noGo}, &out, &errOut); code != cliExitIO {
		t.Errorf("unreadable closure: exit %d, want %d", code, cliExitIO)
	}
}

func TestFlipVerbReportsALockItCannotTake(t *testing.T) {
	t.Parallel()
	root := stageProjectRoot(t, curatorPolicy)
	if err := os.Mkdir(filepath.Join(root, ".evolve", stageFlipLockName), 0o755); err != nil {
		t.Fatal(err)
	}
	var out, errOut strings.Builder
	if code := flipEntryVerb(entryWithTestActor(t), flipFlags{projectRoot: root}, &out, &errOut); code != cliExitIO {
		t.Fatalf("exit %d, want %d", code, cliExitIO)
	}
}

func TestFlipVerbRefusesAPolicyWhoseStagesDoNotResolve(t *testing.T) {
	t.Parallel()
	root := stageProjectRoot(t, unresolvedPolicy)
	var out, errOut strings.Builder
	if code := flipEntryVerb(entryWithTestActor(t), flipFlags{projectRoot: root}, &out, &errOut); code != cliExitFailed {
		t.Fatalf("exit %d, want %d", code, cliExitFailed)
	}
}

func TestStageStatusReportsEachUnreadableInput(t *testing.T) {
	t.Parallel()
	root := stageProjectRoot(t, migratePolicy)
	cases := map[string]struct {
		args []string
		code int
	}{
		"extra argument": {[]string{"status", "extra", "--project-root", root}, cliExitUsage},
		"bad flag":       {[]string{"status", "--nope"}, cliExitUsage},
		"missing policy": {[]string{"status", "--project-root", t.TempDir()}, cliExitIO},
		"unparsable":     {[]string{"status", "--project-root", stageProjectRoot(t, `{"unknown_key":1}`)}, cliExitIO},
		"unresolved":     {[]string{"status", "--project-root", stageProjectRoot(t, unresolvedPolicy)}, cliExitFailed},
	}
	for name, c := range cases {
		if _, _, code := runStageVerb(t, c.args...); code != c.code {
			t.Errorf("%s: exit %d, want %d", name, code, c.code)
		}
	}
	broken := stageProjectRoot(t, migratePolicy)
	if err := os.WriteFile(filepath.Join(broken, ".evolve", "ledger.jsonl"), []byte("not json\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, code := runStageVerb(t, "status", "--project-root", broken); code != cliExitIO {
		t.Errorf("broken ledger: exit %d, want %d", code, cliExitIO)
	}
}

func TestStageStatusStillListsEveryKeyWhenTheVerdictCannotBeComputed(t *testing.T) {
	t.Parallel()
	root := stageProjectRoot(t, migratePolicy)
	if err := os.Remove(filepath.Join(root, "go", "go.mod")); err != nil {
		t.Fatal(err)
	}
	out, errOut, code := runStageVerb(t, "status", "--json", "--project-root", root)
	var rows []stageStatusRow
	if code != cliExitOK || json.Unmarshal([]byte(out), &rows) != nil || len(rows) != len(gateregistry.StageEntries()) {
		t.Fatalf("exit %d rows %d err %s", code, len(rows), errOut)
	}
	if rows[0].Verdict != "not_ready" || rows[0].Error == "" || rows[0].Rules[len(rows[0].Rules)-1].Pass {
		t.Fatalf("row = %+v, want not_ready with an error code and E4 failing", rows[0])
	}
}

func TestStageStatusShowsAReadyVerdictFromAChain(t *testing.T) {
	t.Parallel()
	root := stageProjectRoot(t, curatorPolicy)
	chain := stageChainFile(t, stageVersion(t, root), map[string]string{"would_stop": "false"}, map[string]string{"would_stop": "false"})
	out, errOut, code := runStageVerb(t, "status", "--json", "--project-root", root, "--chain", chain)
	var rows []stageStatusRow
	if code != cliExitOK || json.Unmarshal([]byte(out), &rows) != nil {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	for _, row := range rows {
		if row.Key == stageVerbKey && row.Verdict != "ready" {
			t.Fatalf("row = %+v, want ready", row)
		}
	}
}

func TestStagePolicyApplierInsertsAKeyThatTheFileDoesNotName(t *testing.T) {
	t.Parallel()
	const key = "fleet.integration.stage"
	root := stageProjectRoot(t, `{"fleet":{"budget":{"stage":"shadow"}}}`)
	path := filepath.Join(root, ".evolve", "policy.json")
	raw, _ := os.ReadFile(path)
	if err := stagePolicyApplier(root, key, raw)(); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(path)
	p, err := policy.Parse(after)
	if err != nil {
		t.Fatal(err)
	}
	effective, err := p.EffectiveStages()
	if err != nil || effective[key] != "enforce" || effective["fleet.budget.stage"] != "shadow" {
		t.Fatalf("effective %q = %q (err %v) in %s", key, effective[key], err, after)
	}
}

func TestWritePolicyAtomicallyKeepsTheModeOfTheExistingFile(t *testing.T) {
	t.Parallel()
	for _, mode := range []os.FileMode{0o600, 0o640, 0o664} {
		path := filepath.Join(t.TempDir(), "policy.json")
		if err := os.WriteFile(path, []byte("{}"), mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		if err := writePolicyAtomically(path, []byte(`{"a":1}`)); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != mode {
			t.Errorf("mode %v after the write, want %v (err %v)", info.Mode().Perm(), mode, err)
		}
	}
}

func TestFlipTakesTheFullGatedPathWhenTheLatestRecordOfTheKeyIsNotAVerifiedFlip(t *testing.T) {
	t.Parallel()
	verified := stageevidence.Flip{V: 1, Key: flipKey, Value: "enforce", Origin: stageevidence.OriginVerified}
	later := stageevidence.Flip{V: 1, Key: flipKey, Value: "shadow", Origin: "rollback"}
	other := stageevidence.Flip{V: 1, Key: "other.stage", Value: "enforce", Origin: stageevidence.OriginVerified}
	set := stageevidence.FlipSet{Flips: []stageevidence.Flip{verified, later, other}}
	for _, current := range []string{"enforce", "shadow"} {
		store := &fakeMigrateStore{set: set}
		_, err := flipStage(context.Background(), store, noPolicyWrite(t), flipReq(false, true, current))
		if !errors.Is(err, stageevidence.ErrNoEnforceActor) || store.flips != 0 {
			t.Errorf("current %s, no actor: err %v appends %d, want the actor refusal", current, err, store.flips)
		}
		_, err = flipStage(context.Background(), store, noPolicyWrite(t), flipReq(true, false, current))
		if !errors.Is(err, stageevidence.ErrNotReady) || store.flips != 0 {
			t.Errorf("current %s, not ready: err %v appends %d, want the verdict refusal", current, err, store.flips)
		}
		applied := 0
		outcome, err := flipStage(context.Background(), store, func() error { applied++; return nil }, flipReq(true, true, current))
		if err != nil || outcome != flipWritten || store.flips != 1 || applied != 1 {
			t.Errorf("current %s, gated: outcome %q err %v appends %d applied %d, want a new record", current, outcome, err, store.flips, applied)
		}
	}
}

func TestWritePolicyAtomicallyFailsLoudlyWhenTheTempFileCannotBeWritten(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "policy.json")
	if err := os.WriteFile(path, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	if os.Geteuid() == 0 {
		t.Skip("a root process can write into a read-only directory")
	}
	if err := writePolicyAtomically(path, []byte(`{"a":1}`)); err == nil {
		t.Fatal("a write into a read-only directory returned nil")
	}
	if after, _ := os.ReadFile(path); string(after) != "{}" {
		t.Errorf("policy changed to %s", after)
	}
}
