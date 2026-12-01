package fleet

import (
	"context"
	"sync"
	"testing"
)

func widthsOf(cfg PoolConfig, backlog []Todo) []int {
	var mu sync.Mutex
	var widths []int
	var log launchLog
	RunPool(context.Background(), cfg, backlog, log.launch(0), func(pt PoolTransition) {
		mu.Lock()
		widths = append(widths, pt.Width)
		mu.Unlock()
	})
	return widths
}

func TestRunPool_EachTransitionCarriesTheRealWidthOfThePool(t *testing.T) {
	cases := map[string]PoolConfig{
		"concurrency under the target": {Target: 5, Concurrency: 2},
		"window under the limit":       {Target: 5, Window: func() int { return 2 }},
		"window of zero":               {Target: 2, Window: func() int { return 0 }},
	}
	want := map[string]int{"concurrency under the target": 2, "window under the limit": 2, "window of zero": 1}
	for name, cfg := range cases {
		widths := widthsOf(cfg, []Todo{{ID: "A"}, {ID: "B"}})
		if len(widths) == 0 {
			t.Fatalf("%s: no transition", name)
		}
		for i, w := range widths {
			if w != want[name] {
				t.Errorf("%s: transition %d has width %d, want %d", name, i, w, want[name])
			}
		}
	}
}
