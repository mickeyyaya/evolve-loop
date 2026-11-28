package main

import (
	"bytes"
	"os"
	"reflect"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/cli/gccmd"
	"github.com/mickeyyaya/evolve-loop/go/internal/gc"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

const channelPolicyJSON = `{"gc":{"mode":"enforce","logs_ttl_days":9},"events":{"channels":{"custom":{"route":"module=loop","max_total_mb":3},"ship":{"ttl_days":2}}}}`

func projectWithPolicy(t *testing.T, raw string) (string, string) {
	t.Helper()
	root := t.TempDir()
	evolveDir := paths.EvolveDirOf(root)
	if err := os.MkdirAll(evolveDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.PolicyPath(evolveDir), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	return root, evolveDir
}

func TestGCPlanInputsOf_LoopAndGCVerbShareOneMapping(t *testing.T) {
	t.Parallel()
	root, evolveDir := projectWithPolicy(t, channelPolicyJSON)
	var stderr bytes.Buffer

	fromLoop, mode, ok := loopGCMode(loopConfig{EvolveDir: evolveDir}, &stderr)
	pol, err := policy.Load(paths.PolicyPath(paths.EvolveDirOf(root)))

	if !ok || err != nil || mode != "enforce" {
		t.Fatalf("loopGCMode ok=%v mode=%q, policy.Load err=%v, want both to load the file", ok, mode, err)
	}
	if want := gccmd.PlanInputsOf(pol); !reflect.DeepEqual(fromLoop, want) {
		t.Errorf("loop inputs =\n%+v\nwant the same mapping as the gc verb:\n%+v", fromLoop, want)
	}
	if fromLoop.Policy.LogsTTLDays != 9 {
		t.Errorf("gc policy = %+v, want logs_ttl_days 9", fromLoop.Policy)
	}
	names := map[string]int{}
	for _, c := range fromLoop.Channels {
		names[c.Name] = c.TTLDays
	}
	if ttl, ok := names["custom"]; !ok || names["ship"] != 2 || ttl != 0 {
		t.Errorf("channels = %v, want the custom channel and the ship ttl 2 from policy.json", names)
	}
}

func TestGCPlanInputsOf_AnEmptyPolicyGivesTheZeroGCPolicyAndTheDefaultChannels(t *testing.T) {
	t.Parallel()

	got := gcPlanInputsOf(policy.Policy{})

	if !reflect.DeepEqual(got.Policy, gc.Policy{}) || len(got.Channels) != len(policy.EventsDefaults().Channels) {
		t.Errorf("inputs = %+v, want the zero gc policy and %d default channels", got, len(policy.EventsDefaults().Channels))
	}
}
