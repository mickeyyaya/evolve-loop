package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/incidentkb"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/selfheal"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const retroBrakeEventCode = "LOOP_STOP"

var retroSessionLogRE = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}-session-log\.md$`)

type retroExcludes map[string]string

func (e *retroExcludes) String() string { return fmt.Sprint(map[string]string(*e)) }

func (e *retroExcludes) Set(v string) error {
	code, reason, ok := strings.Cut(v, "=")
	if !ok || code == "" || !slices.Contains(incidentkb.ExclusionReasons, reason) {
		return fmt.Errorf("--exclude %q must be CODE=reason with a reason of %s", v, strings.Join(incidentkb.ExclusionReasons, ", "))
	}
	if *e == nil {
		*e = retroExcludes{}
	}
	(*e)[code] = reason
	return nil
}

func retroSources(root string) []incidentkb.RetroSource {
	evolveDir := filepath.Join(root, ".evolve")
	return []incidentkb.RetroSource{
		signalsRetroSource{path: filepath.Join(evolveDir, signalcenter.StreamFileName)},
		selfHealRetroSource{root: root, dir: selfheal.Dir(evolveDir)},
		brakeRetroSource{path: paths.LoopStopPath(evolveDir)},
	}
}

type selfHealRetroSource struct{ root, dir string }

func (s selfHealRetroSource) Name() string { return "selfheal" }

func (s selfHealRetroSource) Events(incidentkb.RetroWindow) ([]incidentkb.RetroEvent, error) {
	incidents, err := selfheal.LoadIncidents(s.dir)
	if err != nil {
		return nil, err
	}
	out := make([]incidentkb.RetroEvent, 0, len(incidents))
	for _, inc := range incidents {
		out = append(out, incidentkb.RetroEvent{
			ID:        "selfheal-" + inc.ID,
			Source:    "selfheal",
			Kind:      "incident",
			Code:      inc.Fingerprint,
			Ref:       s.recordRef(inc.RecordDoc),
			At:        inc.OpenedAt,
			KnownThen: true,
			Text:      inc.Summary,
		})
	}
	return out, nil
}

func (s selfHealRetroSource) recordRef(doc string) string {
	if doc == "" {
		return ""
	}
	if _, err := os.Stat(filepath.Join(s.root, filepath.FromSlash(doc))); err != nil {
		return ""
	}
	return strings.TrimSuffix(filepath.Base(doc), ".md")
}

type brakeRetroSource struct{ path string }

func (s brakeRetroSource) Name() string { return "brake" }

func (s brakeRetroSource) Events(incidentkb.RetroWindow) ([]incidentkb.RetroEvent, error) {
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	text := strings.TrimSpace(string(raw))
	stamp, _, _ := strings.Cut(text, " ")
	at, err := time.Parse(time.RFC3339, stamp)
	if err != nil {
		return nil, fmt.Errorf("brake file %s holds no RFC 3339 time: %w", s.path, err)
	}
	return []incidentkb.RetroEvent{{ID: "brake-loop-stop", Source: "brake", Kind: "brake", Code: retroBrakeEventCode, At: at, KnownThen: true, Text: text}}, nil
}

func readRetroSessionLogs(root string) (map[string]string, error) {
	dir := filepath.Join(root, filepath.FromSlash(incidentkb.RelDir))
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	logs := map[string]string{}
	for _, e := range entries {
		if !retroSessionLogRE.MatchString(e.Name()) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		logs[strings.TrimSuffix(e.Name(), ".md")] = string(raw)
	}
	return logs, nil
}

func retroMapper(records map[string]string, logs map[string]string, excludes retroExcludes) incidentkb.RetroMapper {
	names := make([]string, 0, len(logs))
	for name := range logs {
		names = append(names, name)
	}
	sort.Strings(names)
	return func(ev incidentkb.RetroEvent) (incidentkb.RetroMapping, bool) {
		if ev.Ref != "" {
			return incidentkb.RetroMapping{To: incidentkb.MapRecord, Ref: ev.Ref}, true
		}
		if ref, ok := records[ev.Code]; ok {
			return incidentkb.RetroMapping{To: incidentkb.MapRecord, Ref: ref}, true
		}
		for _, name := range names {
			if strings.Contains(logs[name], ev.Code) {
				return incidentkb.RetroMapping{To: incidentkb.MapSessionLog, Ref: name}, true
			}
		}
		reason, ok := excludes[ev.Code]
		return incidentkb.RetroMapping{To: incidentkb.MapExclusion, Reason: reason}, ok
	}
}
