package main

import (
	"bytes"
	"context"
	"testing"
	"time"
)

const cpuBurningRecipe = "\t@i=0; while [ $$i -lt 40000 ]; do i=$$((i+1)); done\n"

func TestProcessCPU_ACommandThatNeverStartedCostsNothing(t *testing.T) {
	t.Parallel()
	if got := processCPU(nil); got != 0 {
		t.Errorf("processCPU(nil) = %s, want 0", got)
	}
}

func TestComposedGate_RecordsTheCPUSecondsOfEachRun(t *testing.T) {
	t.Parallel()
	green := gateLogWorktree(t, cpuBurningRecipe)
	red := gateLogWorktree(t, cpuBurningRecipe+"\t@exit 1\n")
	idle := gateLogWorktree(t, "\t@true\n")

	greenGate := composedGatesTo(&bytes.Buffer{})(context.Background(), green)["test"]
	redGate := composedGatesTo(&bytes.Buffer{})(context.Background(), red)["test"]
	idleGate := composedGatesTo(&bytes.Buffer{})(context.Background(), idle)["test"]

	if greenGate.Status != "pass" || greenGate.CPU < 10*time.Millisecond {
		t.Errorf("green gate = status %s cpu %s, want a pass that burned CPU", greenGate.Status, greenGate.CPU)
	}
	if redGate.Status != "fail" || redGate.CPU < 10*time.Millisecond {
		t.Errorf("red gate = status %s cpu %s, want a fail that still records its CPU", redGate.Status, redGate.CPU)
	}
	if idleGate.CPU >= greenGate.CPU {
		t.Errorf("idle gate cpu %s is not below the burning gate cpu %s: the field must read the run, not the clock", idleGate.CPU, greenGate.CPU)
	}
}

func TestComposedGate_ASleepingRunCostsFarLessCPUThanItsWallTime(t *testing.T) {
	t.Parallel()
	sleeping := gateLogWorktree(t, "\t@sleep 0.09\n")

	gate := composedGatesTo(&bytes.Buffer{})(context.Background(), sleeping)["test"]

	if gate.Elapsed < 90*time.Millisecond {
		t.Fatalf("elapsed %s, want at least the 90 ms of the sleep", gate.Elapsed)
	}
	if gate.CPU*2 >= gate.Elapsed {
		t.Errorf("cpu %s is half of the wall time %s or more: the field must read the process, not the clock", gate.CPU, gate.Elapsed)
	}
}
