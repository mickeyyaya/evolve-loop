package main

import (
	"strings"
	"testing"
)

const routingPolicyFile = "policy.json"

var cliRoutingWritingSubverbs = strings.Fields("init set unset migrate")

func TestRegistry_CLIRoutingSummaryNamesWriters(t *testing.T) {
	t.Parallel()
	c := lookupCommand("cli-routing")
	if c == nil {
		t.Fatal("cli-routing is not registered")
	}
	if !strings.Contains(c.Summary, routingPolicyFile) {
		t.Errorf("summary does not name %s: %q", routingPolicyFile, c.Summary)
	}
	for _, w := range cliRoutingWritingSubverbs {
		if !strings.Contains(c.Summary, w) {
			t.Errorf("summary does not name writing subverb %q: %q", w, c.Summary)
		}
	}
}

func TestRegistry_NoReadOnlyClaimOverVerbWithWritingSubverbs(t *testing.T) {
	t.Parallel()
	writers := map[string][]string{"cli-routing": cliRoutingWritingSubverbs}
	for verb, subverbs := range writers {
		c := lookupCommand(verb)
		if c == nil {
			t.Fatalf("%s is not registered", verb)
		}
		if strings.HasSuffix(strings.TrimSpace(c.Summary), "(read-only)") {
			t.Errorf("%s summary closes with a blanket (read-only) claim although %v write: %q", verb, subverbs, c.Summary)
		}
		if strings.Contains(c.Summary, "read-only") {
			for _, w := range subverbs {
				if !strings.Contains(c.Summary, w) {
					t.Errorf("%s summary says read-only without naming writer %q: %q", verb, w, c.Summary)
				}
			}
		}
	}
}

func TestCLIRouting_HelpNamesSubverbsThatWritePolicy(t *testing.T) {
	t.Parallel()
	help := cliRoutingUsage
	for _, line := range strings.Split(help, "\n") {
		if !strings.Contains(line, routingPolicyFile) {
			continue
		}
		missing := 0
		for _, w := range cliRoutingWritingSubverbs {
			if !strings.Contains(line, w) {
				missing++
			}
		}
		if missing == 0 {
			return
		}
	}
	t.Errorf("no help line names %s together with every writing subverb %v:\n%s", routingPolicyFile, cliRoutingWritingSubverbs, help)
}
