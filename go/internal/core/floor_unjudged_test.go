package core

import (
	"context"
	"strings"
	"testing"
)

func TestFloorUnjudged_RefusesAndSendsTheLaneBackToTheCorrectionLoop(t *testing.T) {
	t.Parallel()
	res := floorUnjudged(context.DeadlineExceeded)
	if res.Approve || !res.Retry {
		t.Fatalf("an unjudged floor is no approval and goes to the correction loop: %+v", res)
	}
	if !strings.Contains(res.Reason, "unjudged") || !strings.Contains(res.Reason, "context deadline exceeded") || !strings.Contains(res.Reason, "rerun when the host is quiet") {
		t.Fatalf("reason = %q", res.Reason)
	}
}
