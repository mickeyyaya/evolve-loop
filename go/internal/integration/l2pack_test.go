package integration

import (
	"context"
	"slices"
	"strings"
	"testing"
)

func TestL2Pack_RunsEachStepInTheModuleDirOfItsCheckoutWithItsCommand(t *testing.T) {
	t.Parallel()
	var dirs, cmds []string
	var released int
	checkout := func(context.Context, string) (string, func(), error) {
		return "/tree", func() { released++ }, nil
	}
	var run Command = func(_ context.Context, dir string, argv ...string) (string, int, error) {
		dirs = append(dirs, dir)
		cmds = append(cmds, strings.Join(argv, " "))
		return "", 0, nil
	}
	for _, step := range L2Pack(checkout, run) {
		out, err := step.Run(context.Background(), "tip", step.Name)
		if err != nil || !out.Green {
			t.Fatalf("step %s = %+v, %v, want green", step.Name, out, err)
		}
	}
	if released != 6 || !slices.Equal(dirs, slices.Repeat([]string{"/tree/go"}, 6)) {
		t.Errorf("released %d, dirs %v, want six checkouts released and every command run in /tree/go", released, dirs)
	}
	for i, want := range []string{"go test -count=1 ./internal/", "make test-integration cover-changed", "make test-integration cover-strict", "go build ./...", "go vet ./...", "gofmt -l ."} {
		if !strings.HasPrefix(cmds[i], want) {
			t.Errorf("command %d = %q, want prefix %q", i, cmds[i], want)
		}
	}
}

func TestL2Pack_ANonZeroExitIsRedAndACheckoutFailureIsAnError(t *testing.T) {
	t.Parallel()
	checkout := func(context.Context, string) (string, func(), error) { return "/tree", func() {}, nil }
	failing := func(context.Context, string, ...string) (string, int, error) { return "boom\n", 2, nil }
	step := L2Pack(checkout, failing)[3]
	if out, err := step.Run(context.Background(), "tip", "build"); err != nil || out.Green || out.Output != "boom\n" {
		t.Errorf("build with exit 2 = %+v, %v, want red with its output", out, err)
	}
	noTree := func(context.Context, string) (string, func(), error) { return "", nil, context.Canceled }
	if _, err := L2Pack(noTree, failing)[3].Run(context.Background(), "tip", "build"); err == nil {
		t.Error("a failed checkout must be an error")
	}
}

func TestLocalPack_IsTheLayerPackAndTheDurableACSTierAtItsEnd(t *testing.T) {
	t.Parallel()
	checkout := func(context.Context, string) (string, func(), error) { return "/tree", func() {}, nil }
	var cmds []string
	var run Command = func(_ context.Context, _ string, argv ...string) (string, int, error) {
		cmds = append(cmds, strings.Join(argv, " "))
		return "", 0, nil
	}
	layer, local := L2Pack(checkout, run), LocalPack(checkout, run)
	if len(local) != len(layer)+1 || len(layer) != 6 {
		t.Fatalf("LocalPack has %d steps and L2Pack %d, want one more and six", len(local), len(layer))
	}
	for i, step := range layer {
		if local[i].Name != step.Name {
			t.Errorf("step %d = %q, want %q", i, local[i].Name, step.Name)
		}
	}
	last := local[len(local)-1]
	if _, err := last.Run(context.Background(), "tip", last.Name); err != nil {
		t.Fatal(err)
	}
	if last.Name != "acs-durable" || cmds[0] != "go test -count=1 -tags acs ./acs/regression/..." {
		t.Errorf("last step = %q running %q, want acs-durable running the durable ACS suite", last.Name, cmds)
	}
	if got := strings.Join(ACSDurableArgv(), " "); got != cmds[0] {
		t.Errorf("ACSDurableArgv = %q, want the argv that the tier ran: %q", got, cmds[0])
	}
}

func TestACSDurableArgvIsAFreshSliceOnEachCall(t *testing.T) {
	t.Parallel()
	first := ACSDurableArgv()
	first[0] = "changed"

	if got := ACSDurableArgv()[0]; got != "go" {
		t.Errorf("the argv head = %q after a caller changed its copy, want go", got)
	}
}
