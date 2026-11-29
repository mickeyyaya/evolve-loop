package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/flock"
	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/ledger"
	"github.com/mickeyyaya/evolve-loop/go/internal/atomicwrite"
	"github.com/mickeyyaya/evolve-loop/go/internal/gatecontract"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/stageevidence"
)

const stageFlipLockName = "stage-flip.lock"

var (
	ErrStagePolicyPathBlocked = errors.New("policy.json has a value on the stage key path that is not an object, or a stage value that is not a string")
	ErrStagePolicyUnresolved  = errors.New("policy.json does not resolve the stage key to the new value")
	ErrFlipPolicyWrite        = errors.New("flip record written but policy.json not changed: flip pending, run the verb again")
)

type flipStore interface {
	stageevidence.FlipRecords
	AppendStageFlip(ctx context.Context, f stageevidence.Flip) error
}

type flipOutcome string

const (
	flipWritten  flipOutcome = "written"
	flipFinished flipOutcome = "finished"
	flipAlready  flipOutcome = "already"
)

type flipRequest struct {
	Entry   gatecontract.Entry
	Result  stageevidence.Result
	Current string
	Digest  string
	Reason  string
}

func refuseFlip(req flipRequest) error {
	return stageevidence.GateFlip(req.Entry, req.Result)
}

func flipStage(ctx context.Context, store flipStore, applyPolicy func() error, req flipRequest) (flipOutcome, error) {
	set, err := store.FlipRecords(ctx)
	if err != nil {
		return "", err
	}
	key := req.Entry.Shadow.PolicyKey
	switch {
	case stageevidence.HasVerifiedFlip(key, set) && req.Current == gatecontract.StageEnforce:
		return flipAlready, nil
	case stageevidence.HasVerifiedFlip(key, set):
		return flipFinished, finishFlip(applyPolicy)
	}
	if err := refuseFlip(req); err != nil {
		return "", err
	}
	record := stageevidence.Flip{V: stageevidence.FlipVersion, Key: key, Value: gatecontract.StageEnforce, Origin: stageevidence.OriginVerified, PolicyDigest: req.Digest, Reason: req.Reason}
	if err := store.AppendStageFlip(ctx, record); err != nil {
		return "", err
	}
	return flipWritten, finishFlip(applyPolicy)
}

func finishFlip(applyPolicy func() error) error {
	if err := applyPolicy(); err != nil {
		return fmt.Errorf("%w: %v", ErrFlipPolicyWrite, err)
	}
	return nil
}

func flipReason(res stageevidence.Result, operator string) string {
	reason := fmt.Sprintf("verified ready: version %s, chain digest %s, evidence id %d to %d, %d decisions", res.Version, res.ChainDigest, res.FirstID, res.LastID, res.Decisions)
	if operator != "" {
		reason += "; " + operator
	}
	return reason
}

type stageSplice struct {
	start, end int
	text       string
}

func (s stageSplice) shifted(by int) stageSplice {
	return stageSplice{start: s.start + by, end: s.end + by, text: s.text}
}

func setStageValue(raw []byte, key, value string) ([]byte, error) {
	quoted, _ := json.Marshal(value)
	splice, err := planStageSplice(raw, strings.Split(key, "."), string(quoted))
	if err != nil {
		return nil, fmt.Errorf("%w: %s", err, key)
	}
	return slices.Concat(raw[:splice.start], []byte(splice.text), raw[splice.end:]), nil
}

func planStageSplice(object []byte, path []string, quotedValue string) (stageSplice, error) {
	dec := json.NewDecoder(bytes.NewReader(object))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return stageSplice{}, ErrStagePolicyPathBlocked
	}
	insertAt, members := int(dec.InputOffset()), 0
	for dec.More() {
		name, nameErr := dec.Token()
		var value json.RawMessage
		if valueErr := dec.Decode(&value); nameErr != nil || valueErr != nil {
			return stageSplice{}, ErrStagePolicyPathBlocked
		}
		end := int(dec.InputOffset())
		if name == path[0] {
			return planMemberSplice(value, end-len(value), path, quotedValue)
		}
		insertAt, members = end, members+1
	}
	return stageSplice{start: insertAt, end: insertAt, text: absentMember(path, quotedValue, members > 0)}, nil
}

func planMemberSplice(value json.RawMessage, start int, path []string, quotedValue string) (stageSplice, error) {
	if len(path) > 1 {
		inner, err := planStageSplice(value, path[1:], quotedValue)
		return inner.shifted(start), err
	}
	if len(value) == 0 || value[0] != '"' {
		return stageSplice{}, ErrStagePolicyPathBlocked
	}
	return stageSplice{start: start, end: start + len(value), text: quotedValue}, nil
}

func absentMember(path []string, quotedValue string, afterMember bool) string {
	member := quotedValue
	for i := len(path) - 1; i >= 0; i-- {
		name, _ := json.Marshal(path[i])
		member = string(name) + ":" + member
		if i > 0 {
			member = "{" + member + "}"
		}
	}
	if afterMember {
		return "," + member
	}
	return member
}

func writePolicyAtomically(path string, content []byte) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	return atomicwrite.Durable(path, content, info.Mode().Perm())
}

func stagePolicyApplier(root, key string, policyBytes []byte) func() error {
	return func() error {
		next, err := setStageValue(policyBytes, key, gatecontract.StageEnforce)
		if err != nil {
			return err
		}
		parsed, err := policy.Parse(next)
		if err != nil {
			return err
		}
		effective, err := parsed.EffectiveStages()
		if err != nil || effective[key] != gatecontract.StageEnforce {
			return fmt.Errorf("%w: %s", ErrStagePolicyUnresolved, key)
		}
		return writePolicyAtomically(paths.PolicyPath(paths.EvolveDirOf(root)), next)
	}
}

type flipFlags struct {
	chainPath   string
	projectRoot string
	reason      string
}

func parseFlipArgs(args []string, stderr io.Writer) (flipFlags, string, int) {
	var positional []string
	rest := args
	for len(rest) > 0 && !strings.HasPrefix(rest[0], "-") {
		positional = append(positional, rest[0])
		rest = rest[1:]
	}
	fs := flag.NewFlagSet("evolve stage flip", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var f flipFlags
	fs.StringVar(&f.chainPath, "chain", "", "path to stage evidence chain JSON file")
	fs.StringVar(&f.projectRoot, "project-root", "", "project root (default: $EVOLVE_PROJECT_ROOT or cwd)")
	fs.StringVar(&f.reason, "reason", "", "operator note kept in the flip record")
	if err := fs.Parse(rest); err != nil {
		return f, "", cliExitUsage
	}
	positional = append(positional, fs.Args()...)
	if len(positional) != 2 || positional[1] != gatecontract.StageEnforce {
		fmt.Fprintln(stderr, "evolve stage flip: usage: evolve stage flip <key> enforce [--reason TEXT] [--chain PATH] [--project-root P]")
		return f, "", cliExitUsage
	}
	return f, positional[0], cliExitOK
}

func runStageFlip(args []string, stdout, stderr io.Writer) int {
	flags, key, rc := parseFlipArgs(args, stderr)
	if rc != cliExitOK {
		return rc
	}
	entry, ok := lookupStageEntry(key)
	if !ok {
		fmt.Fprintf(stderr, "evolve stage flip: unknown stage key %q\n", key)
		return cliExitUsage
	}
	return flipEntryVerb(entry, flags, stdout, stderr)
}

type flipRun struct {
	entry  gatecontract.Entry
	flags  flipFlags
	stdout io.Writer
	stderr io.Writer
}

func flipEntryVerb(entry gatecontract.Entry, flags flipFlags, stdout, stderr io.Writer) int {
	run := flipRun{entry: entry, flags: flags, stdout: stdout, stderr: stderr}
	if err := stageevidence.RequireEnforceActor(entry); err != nil {
		return run.report("", err)
	}
	root, _, rc := loadStagePolicy(flags.projectRoot, stderr)
	if rc != cliExitOK {
		return rc
	}
	return run.underLock(root)
}

var stageFlipLock = flock.Lock

func (r flipRun) underLock(root string) int {
	evolveDir := stageEvolveDir(root)
	release, err := stageFlipLock(filepath.Join(evolveDir, stageFlipLockName))
	if err != nil {
		fmt.Fprintf(r.stderr, "evolve stage flip: lock: %v\n", err)
		return cliExitIO
	}
	defer release()
	_, policyBytes, rc := loadStagePolicy(root, r.stderr)
	if rc != cliExitOK {
		return rc
	}
	view, rc := loadStageView(root, policyBytes, r.flags.chainPath, r.stderr)
	if rc != cliExitOK {
		return rc
	}
	res, vrc, verifyErr := view.verify(r.entry)
	if vrc != cliExitOK {
		fmt.Fprintf(r.stderr, "evolve stage flip: %v\n", verifyErr)
		return vrc
	}
	key := r.entry.Shadow.PolicyKey
	sum := sha256.Sum256(view.policyBytes)
	req := flipRequest{Entry: r.entry, Result: res, Current: view.effective[key], Digest: hex.EncodeToString(sum[:]), Reason: flipReason(res, r.flags.reason)}
	outcome, err := flipStage(context.Background(), ledger.New(evolveDir), stagePolicyApplier(root, key, view.policyBytes), req)
	return r.report(outcome, err)
}

func (r flipRun) report(outcome flipOutcome, err error) int {
	switch {
	case err == nil:
		fmt.Fprintf(r.stdout, "stage flip: %s: %s\n", r.entry.Shadow.PolicyKey, outcome)
		return cliExitOK
	case errors.Is(err, stageevidence.ErrNotReady), errors.Is(err, stageevidence.ErrNoEnforceActor):
		fmt.Fprintf(r.stderr, "evolve stage flip: refused: %v\n", err)
		return cliExitRefused
	}
	fmt.Fprintf(r.stderr, "evolve stage flip: %v\n", err)
	return cliExitIO
}
