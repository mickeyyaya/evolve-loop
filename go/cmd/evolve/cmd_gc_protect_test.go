package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func TestPlanRunDirGC_KeepsTheSegmentsThatAnEventSubscriptionStillNeeds(t *testing.T) {
	t.Parallel()
	_, evolveDir := projectWithPolicy(t, `{"events":{"channels":{"ship":{"ttl_days":1}}}}`)
	shipDir := filepath.Join(paths.EventChannelsRoot(evolveDir), "ship")
	subsDir := filepath.Join(evolveDir, "events", "subs")
	for _, dir := range []string{shipDir, subsDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-72 * time.Hour)
	segment := func(base int64) string { return filepath.Join(shipDir, fmt.Sprintf("seg-%020d.ndjson", base)) }
	for _, base := range []int64{0, 10, 20} {
		if err := os.WriteFile(segment(base), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(segment(base), old, old); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range map[string]string{"reader.json": `{"channels":["ship"]}`, "reader.cursor": `{"ship":15}`} {
		if err := os.WriteFile(filepath.Join(subsDir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	pol, err := policy.Load(paths.PolicyPath(evolveDir))
	if err != nil {
		t.Fatal(err)
	}

	manifest, err := planRunDirGC(evolveDir, gcPlanInputsOf(pol), func(error) {})

	if err != nil {
		t.Fatalf("planRunDirGC: %v", err)
	}
	planned := map[string]bool{}
	for _, it := range manifest.Items {
		planned[it.Path] = true
	}
	if !planned[segment(0)] {
		t.Errorf("items = %+v, want the segment below the subscription cursor deleted", manifest.Items)
	}
	for _, base := range []int64{10, 20} {
		if planned[segment(base)] {
			t.Errorf("items = %+v, want segment %d kept for the subscription at cursor 15", manifest.Items, base)
		}
	}
}
