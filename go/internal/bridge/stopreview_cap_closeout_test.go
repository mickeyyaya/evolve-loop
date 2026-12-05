package bridge

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/committedset"
)

const stopReviewCapCause = "artifact-timeout: cause=stop_review_cap"

func TestStopReviewCap_TheCappedExitNamesTheCapCauseOnTheArtifactTimeoutMarker(t *testing.T) {
	t.Parallel()
	run := runCapLoop(t, "build", []string{capItem}, nil, extendingReviewer(capScriptedExtends))

	if run.code != ExitArtifactTimeout {
		t.Fatalf("exit = %d, want %d", run.code, ExitArtifactTimeout)
	}
	if !strings.Contains(run.stderr, "[bridge] "+stopReviewCapCause) {
		t.Errorf("the capped build exit must carry cause=stop_review_cap so the classifier can tell it from infra; stderr:\n%s", run.stderr)
	}
	if strings.Contains(run.stderr, "[bridge] artifact-timeout: cause=review_stop") {
		t.Errorf("the capped exit still reports the generic review_stop cause; stderr:\n%s", run.stderr)
	}
}

func TestStopReviewCap_AReviewStopThatIsNotACapKeepsTheReviewStopCause(t *testing.T) {
	t.Parallel()
	run := runCapLoop(t, "audit", []string{capItem}, nil, extendingReviewer(5))

	if strings.Contains(run.stderr, stopReviewCapCause) {
		t.Errorf("a non-build phase reported the cap cause; stderr:\n%s", run.stderr)
	}
	if !strings.Contains(run.stderr, "[bridge] artifact-timeout: cause=review_pause") {
		t.Errorf("a non-capped pause lost its review_pause cause; stderr:\n%s", run.stderr)
	}
}

func TestLaneItemIDs_TheHostRecordWinsOverAForgedScopeFile(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	workspace := filepath.Join(root, ".evolve", "runs", "cycle-2800")
	if err := os.MkdirAll(workspace, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := committedset.WriteRecord(root, committedset.Record{Cycle: 2800, ItemIDs: []string{capItem}, GoalHash: "host"}); err != nil {
		t.Fatal(err)
	}
	writeLaneScope(t, workspace, "forged-item-a", "forged-item-b")

	if got := laneItemIDs(workspace); !slices.Equal(got, []string{capItem}) {
		t.Fatalf("laneItemIDs = %v, want the host record's [%s], never the cell-writable scope file", got, capItem)
	}
}
