package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/atomicwrite"
	"github.com/mickeyyaya/evolve-loop/go/internal/incidentbundle"
	"github.com/mickeyyaya/evolve-loop/go/internal/incidentkb"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/wavehealth"
)

const (
	restartCheckPrefix = "evolve issue restart-check: "
	restartUsage       = `  evolve issue restart-check [--project-root P] [--record <incident-id>] [--override "<reason>"]`
)

var issueRestartCheckin func(root string, stderr io.Writer) (wavehealth.Report, error)

func init() { issueRestartCheckin = readWaveCheckinReport }

func readWaveCheckinReport(root string, stderr io.Writer) (wavehealth.Report, error) {
	var out bytes.Buffer
	rc := runWaveCheckin(defaultWaveEnv(), []string{"--json", "--project-root", root}, &out, stderr)
	if rc != 0 && rc != checkinExitBrake && rc != checkinExitFixLocal {
		return wavehealth.Report{}, fmt.Errorf("wave checkin exited %d", rc)
	}
	var report wavehealth.Report
	err := json.Unmarshal(out.Bytes(), &report)
	return report, err
}

type restartOptions struct {
	root       string
	record     string
	override   string
	overridden bool
}

type restartRun struct {
	opts     restartOptions
	mode     string
	resolver incidentkb.Resolver
	checkin  func() (wavehealth.Report, error)
	stdout   io.Writer
	stderr   io.Writer
}

func runIssueRestartCheck(args []string, stdout, stderr io.Writer) int {
	opts, ok := parseRestartArgs(args, stderr)
	if !ok {
		return exitUsage
	}
	ids := []string{opts.record}
	if opts.record == "" {
		var err error
		if ids, err = incidentkb.OpenBrakeRetros(opts.root); err != nil {
			fmt.Fprintf(stderr, "%s%v\n", restartCheckPrefix, err)
			return 1
		}
	}
	pol := policy.LoadOrDefaults(filepath.Join(opts.root, ".evolve", "policy.json"), stderr)
	run := restartRun{opts: opts, mode: pol.IncidentRestartMode(), stdout: stdout, stderr: stderr}
	if len(ids) > 0 {
		run.resolver = buildIncidentResolver(opts.root)
		run.checkin = memoizedCheckin(func() (wavehealth.Report, error) { return issueRestartCheckin(opts.root, stderr) })
	}
	refused := false
	for _, id := range ids {
		if !run.check(id) {
			refused = true
		}
	}
	if refused {
		return 1
	}
	return 0
}

func memoizedCheckin(read func() (wavehealth.Report, error)) func() (wavehealth.Report, error) {
	var (
		report wavehealth.Report
		err    error
		done   bool
	)
	return func() (wavehealth.Report, error) {
		if !done {
			report, err = read()
			done = true
		}
		return report, err
	}
}

func parseRestartArgs(args []string, stderr io.Writer) (restartOptions, bool) {
	var o restartOptions
	fs := flag.NewFlagSet("evolve issue restart-check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&o.root, "project-root", ".", "repository root")
	fs.StringVar(&o.record, "record", "", "retrospective id to check; default every open brake retrospective")
	fs.StringVar(&o.override, "override", "", "reason to let a refused restart pass")
	if fs.Parse(args) != nil || fs.NArg() > 0 {
		fmt.Fprintln(stderr, restartUsage)
		return restartOptions{}, false
	}
	fs.Visit(func(f *flag.Flag) { o.overridden = o.overridden || f.Name == "override" })
	o.override = strings.TrimSpace(o.override)
	if o.overridden && o.override == "" {
		fmt.Fprintf(stderr, "%s--override needs a reason\n%s\n", restartCheckPrefix, restartUsage)
		return restartOptions{}, false
	}
	return o, true
}

func (r restartRun) check(id string) bool {
	if !incidentkb.ValidID(id) {
		fmt.Fprintf(r.stderr, "%sincident id %q must look like yyyy-mm-dd-slug\n", restartCheckPrefix, id)
		return false
	}
	path := incidentkb.RecordPath(r.opts.root, id)
	raw, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(r.stderr, "%s%v\n", restartCheckPrefix, err)
		return false
	}
	retro, err := incidentkb.ParseRetro(raw)
	if err != nil {
		fmt.Fprintf(r.stderr, "%s%s: %v\n", restartCheckPrefix, id, err)
		return false
	}
	reading, err := incidentkb.EvaluateRestartProof(raw, r.resolver)
	if err != nil {
		fmt.Fprintf(r.stderr, "%s%s: %v\n", restartCheckPrefix, id, err)
		return false
	}
	reading.Containment = r.contained(id, retro.Trigger)
	updated, err := incidentkb.RecordRestart(raw, reading, reading.Holds())
	if err == nil {
		err = atomicwrite.Bytes(path, updated)
	}
	if err != nil {
		fmt.Fprintf(r.stderr, "%s%s: %v\n", restartCheckPrefix, id, err)
		return false
	}
	return r.decide(id, reading)
}

func (r restartRun) decide(id string, reading incidentkb.RestartReading) bool {
	failing := strings.Join(reading.Failing(), ", ")
	switch {
	case reading.Holds():
		fmt.Fprintf(r.stdout, "restart-check %s: containment, countermeasure and monitor hold\n", id)
	case r.opts.overridden:
		text := fmt.Sprintf("restart override: %s (failing: %s)", r.opts.override, failing)
		if err := incidentkb.AppendRestartOverride(incidentbundle.Dir(r.opts.root, id), text, time.Now()); err != nil {
			fmt.Fprintf(r.stderr, "%s%s: %v\n", restartCheckPrefix, id, err)
			return false
		}
		fmt.Fprintf(r.stdout, "restart-check %s: override recorded; failing: %s\n", id, failing)
	case r.mode == policy.IncidentRestartModeShadow:
		fmt.Fprintf(r.stdout, "restart-check %s: mode=shadow, continuing; failing: %s\n", id, failing)
	default:
		fmt.Fprintf(r.stderr, "%s%s refused (mode=%s); failing: %s\n", restartCheckPrefix, id, r.mode, failing)
		return false
	}
	return true
}

func (r restartRun) contained(id string, trigger incidentkb.RetroTrigger) bool {
	if trigger.Kind != incidentkb.TriggerBrake {
		return true
	}
	report, err := r.checkin()
	if err != nil {
		fmt.Fprintf(r.stderr, "%s%s: check-in unreadable: %v\n", restartCheckPrefix, id, err)
		return false
	}
	for _, step := range report.Steps {
		if step.ID == trigger.Step {
			return step.Result == wavehealth.ResultOK
		}
	}
	fmt.Fprintf(r.stderr, "%s%s: %v\n", restartCheckPrefix, id, errors.New("trigger step "+trigger.Step+" is absent from the check-in"))
	return false
}
