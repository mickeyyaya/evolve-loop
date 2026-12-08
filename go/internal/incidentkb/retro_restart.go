package incidentkb

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const restartGatedState = "restart-gated"

var ErrRestartLine = errors.New("record has no restart line")

type RestartReading struct {
	Containment    bool
	Countermeasure bool
	Monitor        bool
}

func (r RestartReading) Holds() bool {
	return r.Containment && r.Countermeasure && r.Monitor
}

func (r RestartReading) Failing() []string {
	var failing []string
	for _, c := range []struct {
		name string
		held bool
	}{{"containment", r.Containment}, {"countermeasure", r.Countermeasure}, {"monitor", r.Monitor}} {
		if !c.held {
			failing = append(failing, c.name)
		}
	}
	return failing
}

func (r RestartReading) line() string {
	return fmt.Sprintf("restart: {containment: %t, countermeasure: %t, monitor: %t}", r.Containment, r.Countermeasure, r.Monitor)
}

func OpenBrakeRetros(root string) ([]string, error) {
	var ids []string
	err := walkIncidentFiles(root, func(_ string, id string, raw []byte, legacy bool) error {
		if legacy || !isRetroDoc(raw) {
			return nil
		}
		retro, err := ParseRetro(raw)
		if err != nil {
			return fmt.Errorf("%s: %w", id, err)
		}
		if retro.Trigger.Kind == TriggerBrake && slices.Index(RetroStates, retro.Status) < slices.Index(RetroStates, restartGatedState) {
			ids = append(ids, id)
		}
		return nil
	})
	return ids, err
}

func EvaluateRestartProof(raw []byte, res Resolver) (RestartReading, error) {
	m, _, err := parseFrontmatterMap(raw)
	if err != nil {
		return RestartReading{}, err
	}
	var causes []RetroCause
	if v, ok := m["causes"]; ok {
		if causes, err = decodeRetroCauses(v); err != nil {
			return RestartReading{}, err
		}
	}
	actions, err := decodeRetroActions(m["actions"])
	if err != nil {
		return RestartReading{}, err
	}
	classes, checks, err := decodeRetroMonitor(m["effectiveness"])
	if err != nil {
		return RestartReading{}, err
	}
	var live []RetroCause
	for _, c := range causes {
		if c.Status != CauseRefuted {
			live = append(live, c)
		}
	}
	reading := RestartReading{Countermeasure: len(live) > 0, Monitor: len(live) > 0 && checks > 0}
	for _, c := range live {
		reading.Countermeasure = reading.Countermeasure && causeIsFixed(c, actions, res)
		reading.Monitor = reading.Monitor && slices.Contains(classes, c.Class)
	}
	return reading, nil
}

func causeIsFixed(c RetroCause, actions []retroAction, res Resolver) bool {
	if c.Status != CauseConfirmed || len(c.Proof.Runs) == 0 || res.PR == nil {
		return false
	}
	return slices.ContainsFunc(actions, func(a retroAction) bool {
		return a.Cause == c.ID && isStrongTier(a.Tier) && a.PR > 0 && res.PR(a.PR)
	})
}

func decodeRetroMonitor(v any) ([]string, int, error) {
	if v == nil {
		return nil, 0, nil
	}
	m, err := asMap("effectiveness", v)
	if err != nil {
		return nil, 0, err
	}
	var classes []string
	if raw, ok := m["classes"]; ok {
		if s, isStr := raw.(string); !isStr || s != "" {
			if classes, err = asStringSlice("effectiveness.classes", raw); err != nil {
				return nil, 0, err
			}
		}
	}
	checks := 0
	if raw, ok := m["checks"]; ok {
		if checks, err = asInt("effectiveness.checks", raw); err != nil {
			return nil, 0, err
		}
	}
	return classes, checks, nil
}

func RecordRestart(doc []byte, r RestartReading, gatePassed bool) ([]byte, error) {
	front, body, _, err := splitFrontmatter(doc)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(front, "\n")
	found := false
	for i, ln := range lines {
		switch {
		case strings.HasPrefix(ln, "restart:"):
			lines[i], found = r.line(), true
		case gatePassed && ln == "status: actions-filed":
			lines[i] = "status: " + restartGatedState
		}
	}
	if !found {
		return nil, ErrRestartLine
	}
	return []byte("---\n" + strings.Join(lines, "\n") + "\n---\n" + body), nil
}

func AppendRestartOverride(dir, reason string, at time.Time) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	row := timelineRow{At: utcStamp(at), Kind: KindRestartOverride, KnownThen: true, Text: reason}
	return appendLedger(filepath.Join(dir, timelineLedgerFile), []any{row})
}
