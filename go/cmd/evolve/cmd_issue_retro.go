package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/incidentbundle"
	"github.com/mickeyyaya/evolve-loop/go/internal/incidentkb"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
)

const retroUsage = `  evolve issue retro [--project-root P] (--wave N | --window <from>/<to>) [--id ID] [--exclude CODE=reason]... [--json]
  evolve issue retro [--project-root P] --due [--operator]`

type signalsRetroSource struct{ path string }

func (s signalsRetroSource) Name() string { return "signals" }

func (s signalsRetroSource) Events(incidentkb.RetroWindow) ([]incidentkb.RetroEvent, error) {
	chunk, err := signalcenter.ReadStream(s.path, 0)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if chunk.Skipped > 0 {
		return nil, fmt.Errorf("%d malformed lines in %s", chunk.Skipped, s.path)
	}
	var out []incidentkb.RetroEvent
	for _, e := range chunk.Events {
		if !e.Severity.AtLeast(signalcenter.SeverityWarn) {
			continue
		}
		at, _ := time.Parse(time.RFC3339Nano, e.TS)
		out = append(out, incidentkb.RetroEvent{
			ID:        fmt.Sprintf("signals-%d-%d", e.PID, e.Seq),
			Source:    "signals",
			Kind:      strings.ToLower(string(e.Severity)),
			Code:      string(e.Code),
			At:        at,
			KnownThen: true,
			Text:      e.Reason,
		})
	}
	return out, nil
}

type retroOptions struct {
	root     string
	id       string
	window   string
	wave     int
	asJSON   bool
	due      bool
	operator bool
	excludes retroExcludes
}

func runIssueRetro(args []string, stdout, stderr io.Writer) int {
	var o retroOptions
	fs := flag.NewFlagSet("evolve issue retro", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&o.root, "project-root", ".", "repository root")
	fs.StringVar(&o.id, "id", "", "retrospective id, yyyy-mm-dd-slug")
	fs.StringVar(&o.window, "window", "", "window as <from>/<to>, UTC RFC 3339")
	fs.IntVar(&o.wave, "wave", 0, "wave number whose record gives the window")
	fs.Var(&o.excludes, "exclude", "map a code to an exclusion, CODE=reason; the reason is one of "+strings.Join(incidentkb.ExclusionReasons, ", "))
	fs.BoolVar(&o.asJSON, "json", false, "output one JSON object")
	fs.BoolVar(&o.due, "due", false, "log the inputs of each retrospective trigger")
	fs.BoolVar(&o.operator, "operator", false, "the operator asks for a retrospective")
	if fs.Parse(args) != nil || fs.NArg() > 0 {
		fmt.Fprintln(stderr, retroUsage)
		return 10
	}
	if o.due {
		return runRetroDue(o, stdout, stderr)
	}
	return runRetroCollect(o, stdout, stderr)
}

func runRetroDue(o retroOptions, stdout, stderr io.Writer) int {
	pol := policy.LoadOrDefaults(filepath.Join(o.root, ".evolve", "policy.json"), stderr)
	rows, err := incidentkb.List(o.root, "", "")
	if err != nil {
		fmt.Fprintf(stderr, "evolve issue retro: %v\n", err)
		return 1
	}
	classes := map[string]incidentkb.RetroClassCount{}
	for _, r := range rows {
		if r.Code != "" {
			c := classes[r.Code]
			c.Records++
			classes[r.Code] = c
		}
	}
	cfg := incidentkb.RetroDueConfig{RepeatRecords: pol.IncidentRetroRepeatRecords(), ShareTrigger: pol.IncidentRetroShareTrigger()}
	for _, tr := range incidentkb.RetroDue(incidentkb.RetroDueInputs{Operator: o.operator, Classes: classes}, cfg) {
		keys := make([]string, 0, len(tr.Inputs))
		for k := range tr.Inputs {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		fmt.Fprintf(stdout, "%s fired=%t", tr.Kind, tr.Fired)
		for _, k := range keys {
			fmt.Fprintf(stdout, " %s=%s", k, tr.Inputs[k])
		}
		fmt.Fprintln(stdout)
	}
	return 0
}

func runRetroCollect(o retroOptions, stdout, stderr io.Writer) int {
	w, id, err := retroWindowAndID(o)
	if errors.Is(err, errRetroUsage) {
		fmt.Fprintf(stderr, "evolve issue retro: %v\n%s\n", err, retroUsage)
		return 10
	}
	if err != nil {
		fmt.Fprintf(stderr, "evolve issue retro: %v\n", err)
		return 1
	}
	index, err := incidentkb.SignalRecords(o.root)
	if err != nil {
		fmt.Fprintf(stderr, "evolve issue retro: %v\n", err)
		return 1
	}
	logs, err := readRetroSessionLogs(o.root)
	if err != nil {
		fmt.Fprintf(stderr, "evolve issue retro: %v\n", err)
		return 1
	}
	mapper := retroMapper(index, logs, o.excludes)
	dir := filepath.Join(o.root, filepath.FromSlash(incidentbundle.RootDir), id)
	sources := retroSources(o.root)
	scope, err := incidentkb.CollectRetro(dir, w, sources, mapper)
	if err != nil {
		fmt.Fprintf(stderr, "evolve issue retro: %v\n", err)
		return 1
	}
	problems := incidentkb.CheckRetro(dir)
	if o.asJSON {
		raw, _ := json.Marshal(map[string]any{"id": id, "summary": scope.Summary(), "events": scope.Events, "mapped": scope.Mapped, "excluded": scope.Excluded, "unmapped": scope.Unmapped, "problems": problems})
		fmt.Fprintf(stdout, "%s\n", raw)
	} else {
		fmt.Fprintln(stdout, scope.Summary())
		for _, row := range scope.Rows {
			if row.Map == incidentkb.MapUnmapped {
				fmt.Fprintf(stdout, "unmapped %s source=%s kind=%s\n", row.Entry, row.Source, row.Kind)
			}
		}
	}
	if len(problems) > 0 {
		return 1
	}
	return 0
}

var errRetroUsage = errors.New("usage")

func retroWindowAndID(o retroOptions) (incidentkb.RetroWindow, string, error) {
	w, err := retroWindow(o)
	if err != nil {
		return w, "", err
	}
	id := o.id
	if id == "" && o.wave > 0 {
		id = fmt.Sprintf("%s-wave-%d-retrospective", w.From.UTC().Format("2006-01-02"), o.wave)
	}
	if !incidentkb.ValidID(id) {
		return w, "", fmt.Errorf("%w: --id %q must look like yyyy-mm-dd-slug", errRetroUsage, id)
	}
	return w, id, nil
}

func retroWindow(o retroOptions) (incidentkb.RetroWindow, error) {
	if o.window != "" {
		return parseRetroWindow(o.window)
	}
	if o.wave <= 0 {
		return incidentkb.RetroWindow{}, fmt.Errorf("%w: give --wave or --window", errRetroUsage)
	}
	records, err := wave.NewStore(filepath.Join(o.root, ".evolve")).Records()
	if err != nil {
		return incidentkb.RetroWindow{}, err
	}
	for i, r := range records {
		if r.Number != o.wave {
			continue
		}
		end := time.Now()
		if r.EndedAt != nil {
			end = *r.EndedAt
		} else if i+1 < len(records) {
			end = records[i+1].StartedAt
		}
		return incidentkb.RetroWindow{From: r.StartedAt, To: end}, nil
	}
	return incidentkb.RetroWindow{}, fmt.Errorf("no record of wave %d", o.wave)
}

func parseRetroWindow(s string) (incidentkb.RetroWindow, error) {
	from, to, ok := strings.Cut(s, "/")
	start, errFrom := time.Parse(time.RFC3339, from)
	end, errTo := time.Parse(time.RFC3339, to)
	if !ok || errFrom != nil || errTo != nil || end.Before(start) {
		return incidentkb.RetroWindow{}, fmt.Errorf("%w: --window %q must be <from>/<to> in UTC RFC 3339", errRetroUsage, s)
	}
	return incidentkb.RetroWindow{From: start, To: end}, nil
}
