package core

import (
	"fmt"
	"os"
)

func floorUnjudged(cause error) ReviewResult {
	reason := fmt.Sprintf("build floor: unjudged — the floor ended with no verdict (%v), so no handoff is approved; rerun when the host is quiet", cause)
	fmt.Fprintf(os.Stderr, "[build-floor] REJECT: %s\n", reason)
	return ReviewResult{Approve: false, Retry: true, Reason: reason}
}
