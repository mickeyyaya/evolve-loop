//go:build acs

package cycle2825

import (
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

func runCmdEvolveTests(t *testing.T, extra []string, pattern string) string {
	t.Helper()
	args := append([]string{"test", "-count=1", "-v", "-run", pattern}, extra...)
	args = append(args, "./cmd/evolve")
	stdout, stderr, code, err := acsassert.SubprocessOutputIn(acsassert.GoModuleDir(t), "go", args...)
	output := stdout + stderr
	if err != nil || code != 0 {
		t.Fatalf("go test -run %s exit=%d: %v\n%s", pattern, code, err, acsassert.OutputTail(output, 40))
	}
	return output
}

func requirePassed(t *testing.T, output string, tests ...string) {
	t.Helper()
	for _, name := range tests {
		if !strings.Contains(output, "--- PASS: "+name) {
			t.Errorf("%s did not run and pass:\n%s", name, acsassert.OutputTail(output, 30))
		}
	}
}

func TestC2825_001_TheSentinelReaderTestIgnoresAnOwnerDeadSocketInTheProcessTmuxDir(t *testing.T) {
	const redFirst = "TestProductionSentinelReader_ASocketAnotherTestLeakedIntoTheProcessTmuxDirIsNotCounted"
	output := runCmdEvolveTests(t, nil, "^"+redFirst+"$")
	requirePassed(t, output, redFirst)
}

func TestC2825_002_TheSentinelReaderTestIgnoresAnOwnerDeadSocketOfAnotherTestBinaryInTheSharedRegistry(t *testing.T) {
	const registryProof = "TestProductionSentinelReader_ASocketOfAnotherTestBinaryInTheSharedRegistryIsNotCounted"
	output := runCmdEvolveTests(t, nil, "^"+registryProof+"$")
	requirePassed(t, output, registryProof)
}

func TestC2825_003_ThePollutedRunCountsExactlyTheOneSocketTheSentinelReaderTestCreated(t *testing.T) {
	const redFirst = "TestProductionSentinelReader_ASocketAnotherTestLeakedIntoTheProcessTmuxDirIsNotCounted"
	const sentinel = "TestProductionSentinelReader_CountsOwnerDeadServersAndFinishedCycleOrphansWithoutKilling"
	output := runCmdEvolveTests(t, nil, "^("+redFirst+"|"+sentinel+")$")
	requirePassed(t, output, redFirst, sentinel)
	if strings.Contains(output, "servers = 2") {
		t.Errorf("the sentinel reader counted a socket it did not create:\n%s", acsassert.OutputTail(output, 30))
	}
	if strings.Contains(output, "servers = 0") {
		t.Errorf("the sentinel reader stopped counting the owner-dead socket it created:\n%s", acsassert.OutputTail(output, 30))
	}
}

func TestC2825_004_TheSentinelReaderTestsPassThreeShuffledRuns(t *testing.T) {
	output := runCmdEvolveTests(t, []string{"-count=3", "-shuffle=on"}, "^(TestProductionSentinelReader_|TestParallelDefault_)")
	requirePassed(t, output,
		"TestProductionSentinelReader_CountsOwnerDeadServersAndFinishedCycleOrphansWithoutKilling",
		"TestProductionSentinelReader_ASocketAnotherTestLeakedIntoTheProcessTmuxDirIsNotCounted",
		"TestProductionSentinelReader_ASocketOfAnotherTestBinaryInTheSharedRegistryIsNotCounted")
}
