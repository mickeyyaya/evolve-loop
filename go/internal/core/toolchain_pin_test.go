package core

import (
	"context"
	"errors"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/ciparity"
)

const (
	recordedToolchain = "go version go1.27.2 darwin/arm64"
	movedToolchain    = "go version go1.27.4 darwin/arm64"
	recordedToolName  = "go1.27.2"
)

var errToolchainAbsent = errors.New("toolchain go1.27.2 is not installed")

type hostToolchain struct {
	version   string
	installed []string
	envSeen   [][]string
}

func (h *hostToolchain) read(_ context.Context, _ string, env []string) (string, error) {
	h.envSeen = append(h.envSeen, slices.Clone(env))
	for _, kv := range env {
		name, ok := strings.CutPrefix(kv, "GOTOOLCHAIN=")
		if !ok {
			continue
		}
		if !slices.Contains(h.installed, name) {
			return "", errToolchainAbsent
		}
		return "go version " + name + " darwin/arm64", nil
	}
	return h.version, nil
}

func recordedPin(t *testing.T, host *hostToolchain) *ToolchainPin {
	t.Helper()
	pin, err := NewToolchainPin(context.Background(), host.read, t.TempDir())
	if err != nil {
		t.Fatalf("NewToolchainPin: %v", err)
	}
	return pin
}

func TestToolchainPin_AGateStartedOnAChangedToolchainIsRefusedAsENVNamingBothVersions(t *testing.T) {
	t.Parallel()
	host := &hostToolchain{version: recordedToolchain}
	pin := recordedPin(t, host)
	host.version = movedToolchain

	_, err := pin.Admit(context.Background(), t.TempDir(), false)

	var changed *ToolchainChangedError
	if !errors.As(err, &changed) {
		t.Fatalf("Admit error = %v, want a *ToolchainChangedError", err)
	}
	if changed.Recorded != recordedToolchain || changed.Current != movedToolchain {
		t.Errorf("error names recorded %q current %q, want %q and %q", changed.Recorded, changed.Current, recordedToolchain, movedToolchain)
	}
	outcome, refused := ToolchainRefusal(err)
	if !refused {
		t.Fatal("ToolchainRefusal did not recognise the change")
	}
	if outcome.Status != "fail" || outcome.Cause != ciparity.CauseEnv {
		t.Errorf("outcome status %q cause %q, want fail with cause %q", outcome.Status, outcome.Cause, ciparity.CauseEnv)
	}
	for _, want := range []string{"ENV", recordedToolchain, movedToolchain} {
		if !strings.Contains(outcome.Tail, want) {
			t.Errorf("refusal tail %q does not name %q", outcome.Tail, want)
		}
	}
}

func TestToolchainPin_ARefusalIsAnInfraClassNotARed(t *testing.T) {
	t.Parallel()
	host := &hostToolchain{version: recordedToolchain}
	pin := recordedPin(t, host)
	host.version = movedToolchain
	_, err := pin.Admit(context.Background(), t.TempDir(), false)
	outcome, _ := ToolchainRefusal(err)

	got := composedRedClass([]string{"test"}, map[string]ciparity.GateOutcome{"test": outcome})

	if got != composedOutcomeInfra {
		t.Errorf("composedRedClass of an ENV refusal = %q, want %q", got, composedOutcomeInfra)
	}
	if exit := composedRedClass([]string{"test"}, map[string]ciparity.GateOutcome{"test": {Status: "fail", Cause: ciparity.CauseExit}}); exit != composedOutcomeRed {
		t.Errorf("composedRedClass of a plain exit = %q, want %q", exit, composedOutcomeRed)
	}
}

func TestToolchainPin_AnErrorThatIsNotAToolchainErrorIsNoRefusal(t *testing.T) {
	t.Parallel()
	if _, refused := ToolchainRefusal(errors.New("disk full")); refused {
		t.Error("ToolchainRefusal accepted an error that is no toolchain error")
	}
	if _, refused := ToolchainRefusal(nil); refused {
		t.Error("ToolchainRefusal accepted a nil error")
	}
}

func TestToolchainPin_AnUnchangedToolchainAdmitsTheGateAndSetsNoEnv(t *testing.T) {
	t.Parallel()
	host := &hostToolchain{version: recordedToolchain}
	pin := recordedPin(t, host)

	for range 3 {
		admission, err := pin.Admit(context.Background(), t.TempDir(), false)
		if err != nil {
			t.Fatalf("Admit on an unchanged toolchain: %v", err)
		}
		if admission.Version != recordedToolchain {
			t.Errorf("admission version %q, want %q", admission.Version, recordedToolchain)
		}
		if pinnedNames := admission.Env; len(pinnedNames) != 0 {
			t.Errorf("the pin policy is off, yet the admission pins %d variable(s) starting with %q", len(pinnedNames), pinnedNames[0])
		}
	}
	if pin.Recorded() != recordedToolchain {
		t.Errorf("Recorded = %q, want %q", pin.Recorded(), recordedToolchain)
	}
}

func TestToolchainPin_TheVersionIsRecordedWhenThePinIsMadeNotWhenTheGateStarts(t *testing.T) {
	t.Parallel()
	host := &hostToolchain{version: recordedToolchain}
	pin := recordedPin(t, host)
	reads := len(host.envSeen)
	host.version = movedToolchain

	if pin.Recorded() != recordedToolchain {
		t.Errorf("Recorded after the host moved = %q, want the wave-start %q", pin.Recorded(), recordedToolchain)
	}
	if len(host.envSeen) != reads {
		t.Errorf("Recorded read the toolchain again: %d reads, want %d", len(host.envSeen), reads)
	}
}

func TestToolchainPin_APinPolicySetsGOTOOLCHAINToTheRecordedVersionWhileTheHostMoved(t *testing.T) {
	t.Parallel()
	host := &hostToolchain{version: recordedToolchain, installed: []string{recordedToolName}}
	pin := recordedPin(t, host)
	host.version = movedToolchain

	admission, err := pin.Admit(context.Background(), t.TempDir(), true)

	if err != nil {
		t.Fatalf("Admit with the pin on and the recorded toolchain installed: %v", err)
	}
	pinnedNames := admission.Env
	if want := []string{"GOTOOLCHAIN=" + recordedToolName}; !slices.Equal(pinnedNames, want) {
		t.Errorf("admission pins %d variable(s), want exactly %v", len(pinnedNames), want)
	}
	if admission.Version != recordedToolchain {
		t.Errorf("admission version %q, want the recorded %q the gate will run on", admission.Version, recordedToolchain)
	}
}

func TestToolchainPin_AMissingPinnedToolchainIsENVAndNotARed(t *testing.T) {
	t.Parallel()
	host := &hostToolchain{version: recordedToolchain}
	pin := recordedPin(t, host)
	host.version = movedToolchain

	_, err := pin.Admit(context.Background(), t.TempDir(), true)

	var missing *ToolchainMissingError
	if !errors.As(err, &missing) {
		t.Fatalf("Admit error = %v, want a *ToolchainMissingError", err)
	}
	if missing.Recorded != recordedToolchain {
		t.Errorf("error names recorded %q, want %q", missing.Recorded, recordedToolchain)
	}
	if !errors.Is(err, errToolchainAbsent) {
		t.Errorf("the missing-toolchain error hides its cause %v", errToolchainAbsent)
	}
	outcome, refused := ToolchainRefusal(err)
	if !refused || outcome.Cause != ciparity.CauseEnv || !strings.Contains(outcome.Tail, recordedToolchain) {
		t.Errorf("refusal = %+v refused=%v, want cause %q naming %q", outcome, refused, ciparity.CauseEnv, recordedToolchain)
	}
	if got := composedRedClass([]string{"compile"}, map[string]ciparity.GateOutcome{"compile": outcome}); got != composedOutcomeInfra {
		t.Errorf("composedRedClass = %q, want %q", got, composedOutcomeInfra)
	}
}

func TestToolchainPin_AWaveThatCannotReadTheToolchainAtStartReportsIt(t *testing.T) {
	t.Parallel()
	failing := func(context.Context, string, []string) (string, error) { return "", errToolchainAbsent }

	pin, err := NewToolchainPin(context.Background(), failing, t.TempDir())

	if pin != nil || !errors.Is(err, errToolchainAbsent) {
		t.Errorf("NewToolchainPin = %v, %v, want no pin and the reader error", pin, err)
	}
}

func TestToolchainPin_ThePinOffNeverAsksForAToolchainByName(t *testing.T) {
	t.Parallel()
	host := &hostToolchain{version: recordedToolchain}
	pin := recordedPin(t, host)

	if _, err := pin.Admit(context.Background(), t.TempDir(), false); err != nil {
		t.Fatal(err)
	}

	for _, env := range host.envSeen {
		for _, kv := range env {
			if strings.HasPrefix(kv, "GOTOOLCHAIN=") {
				t.Errorf("the reader was given %q although the pin policy is off", kv)
			}
		}
	}
}

func TestToolchainPin_TheHostReaderReadsTheGoOnThePath(t *testing.T) {
	t.Parallel()
	got, err := GoVersionReader(context.Background(), t.TempDir(), nil)

	if err != nil {
		t.Fatalf("GoVersionReader: %v", err)
	}
	if !strings.HasPrefix(got, "go version go") || strings.ContainsAny(got, "\r\n") {
		t.Errorf("GoVersionReader = %q, want the one line of go version", got)
	}
}

var (
	_ ToolchainReader = GoVersionReader
	_ ToolchainAdmission
)

func TestToolchainPin_ADoneContextIsNoToolchainChangeAndLeavesTheCauseToTheGate(t *testing.T) {
	t.Parallel()
	host := &hostToolchain{version: movedToolchain}
	pin, err := NewToolchainPin(context.Background(), (&hostToolchain{version: recordedToolchain}).read, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	pin.read = host.read

	admission, err := pin.Admit(ctx, t.TempDir(), false)
	if err != nil {
		t.Fatalf("Admit on a done context: %v", err)
	}
	if admission.Version != recordedToolchain || len(host.envSeen) != 0 {
		t.Errorf("admission %+v, reads %d: a done context must neither read nor refuse", admission, len(host.envSeen))
	}
}

func TestToolchainPin_AnUnreadableToolchainAtAdmissionIsRefusedAsChanged(t *testing.T) {
	t.Parallel()
	pin := &ToolchainPin{recorded: recordedToolchain, read: func(context.Context, string, []string) (string, error) {
		return "", errToolchainAbsent
	}}

	_, err := pin.Admit(context.Background(), t.TempDir(), false)

	var changed *ToolchainChangedError
	if !errors.As(err, &changed) || !strings.Contains(changed.Current, "unreadable") {
		t.Errorf("Admit = %v, want a ToolchainChangedError naming an unreadable toolchain", err)
	}
}

func TestToolchainPin_ARecordedVersionThatNamesNoToolchainCannotBePinned(t *testing.T) {
	t.Parallel()
	pin := &ToolchainPin{recorded: "go", read: (&hostToolchain{version: "go"}).read}

	_, err := pin.Admit(context.Background(), t.TempDir(), true)

	var missing *ToolchainMissingError
	if !errors.As(err, &missing) {
		t.Errorf("Admit = %v, want a ToolchainMissingError", err)
	}
}

func TestToolchainPin_TheHostReaderReportsAFailingGoWithItsOutput(t *testing.T) {
	t.Parallel()

	_, err := GoVersionReader(context.Background(), t.TempDir(), []string{"GOFLAGS=-unknown-flag-of-go"})

	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Errorf("GoVersionReader = %v, want an exit error of go version", err)
	}
}
