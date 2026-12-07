package signalcenter

import (
	"fmt"
	"strings"
)

type SixParts struct {
	Operation string
	Item      string
	Cause     string
	Evidence  string
	Impact    string
	NextStep  string
}

func (p SixParts) Text() string {
	return "operation: " + p.Operation +
		" | item: " + p.Item +
		" | cause: " + p.Cause +
		" | evidence: " + p.Evidence +
		" | impact: " + p.Impact +
		" | next step: " + p.NextStep
}

type PartError struct {
	Part   string
	reason string
}

func (e *PartError) Error() string {
	return "six-part signal " + e.Part + ": " + e.reason
}

func CompareSixParts(got string, want SixParts) error {
	expected := []struct {
		label string
		value string
	}{
		{"operation", want.Operation},
		{"item", want.Item},
		{"cause", want.Cause},
		{"evidence", want.Evidence},
		{"impact", want.Impact},
		{"next step", want.NextStep},
	}
	for _, p := range expected {
		if badPartValue(p.value) {
			return &PartError{Part: p.label, reason: "expected value is missing or bare unknown"}
		}
	}
	present := parseSixParts(got)
	for _, p := range expected {
		val, ok := present[p.label]
		if !ok || badPartValue(val) {
			return &PartError{Part: p.label, reason: "missing, empty, or bare unknown"}
		}
	}
	if wantText := want.Text(); got != wantText {
		return fmt.Errorf("six-part message mismatch:\n got: %q\nwant: %q", got, wantText)
	}
	return nil
}

func parseSixParts(text string) map[string]string {
	parts := map[string]string{}
	for _, seg := range strings.Split(text, " | ") {
		label, rest, ok := strings.Cut(seg, ":")
		if !ok {
			continue
		}
		parts[strings.TrimSpace(label)] = strings.TrimSpace(rest)
	}
	return parts
}

func badPartValue(v string) bool {
	trimmed := strings.TrimSpace(v)
	return trimmed == "" || strings.EqualFold(trimmed, "unknown")
}
