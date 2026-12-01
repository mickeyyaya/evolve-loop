package ciparity

import (
	"slices"
	"strings"
	"testing"
)

func darwinStepWhere(t *testing.T, match func(workflowStepContract) bool) (workflowStepContract, int) {
	t.Helper()
	for i, step := range readWorkflowContract(t, "go.yml").Jobs["build-test-darwin"].Steps {
		if match(step) {
			return step, i
		}
	}
	t.Fatal("the darwin job of go.yml has no step that matches")
	return workflowStepContract{}, -1
}

func TestDarwinRatchetStep_PassesTheStepLimitAndTheStepStart(t *testing.T) {
	t.Parallel()
	testStep, _ := darwinStepWhere(t, func(s workflowStepContract) bool { return strings.Contains(s.Run, "make test-integration-darwin") })
	lines := strings.Split(testStep.Run, "\n")
	write, run := -1, -1
	for i, line := range lines {
		if strings.Contains(line, `> "$RUNNER_TEMP/darwin-test-step-start"`) && strings.HasPrefix(line, "date -u ") {
			write = i
		}
		if line == "make test-integration-darwin" {
			run = i
		}
	}
	if write < 0 || run < 0 || write > run {
		t.Errorf("the darwin test step must write its UTC start time to $RUNNER_TEMP/darwin-test-step-start before make: write at %d, make at %d\n%s", write, run, testStep.Run)
	}
	ratchet, _ := darwinStepWhere(t, func(s workflowStepContract) bool { return strings.Contains(s.Run, "-ratchet .test-latency.json") })
	for _, want := range []string{
		`-step-limit "$(make -s print-test-step-limit-darwin)"`,
		`-step-start "$(cat "$RUNNER_TEMP/darwin-test-step-start")"`,
		`-test-timeout "$(make -s print-test-timeout-darwin)"`,
	} {
		if !strings.Contains(ratchet.Run, want) {
			t.Errorf("the darwin ratchet step must pass %s:\n%s", want, ratchet.Run)
		}
	}
}

func TestDarwinUpload_KeepsTheShardStreamsOfAStoppedStep(t *testing.T) {
	t.Parallel()
	upload, _ := darwinStepWhere(t, func(s workflowStepContract) bool { return strings.HasPrefix(s.Uses, "actions/upload-artifact@") })
	if upload.If != "always()" {
		t.Errorf("the darwin upload must run after a stopped step: if = %q", upload.If)
	}
	paths := strings.Fields(upload.With["path"])
	for _, want := range []string{"go/test-integration.json", "go/coverage.run.plan", "go/coverage.run.*.out"} {
		if !slices.Contains(paths, want) {
			t.Errorf("the darwin upload must list %s: %q", want, paths)
		}
	}
}
