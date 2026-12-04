package gccmd

import (
	"context"
	"errors"
	"io"
	"reflect"
	"slices"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gc"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

const ghLookupRows = `[{"headRefName":"a","headRefOid":"oid1","state":"MERGED","updatedAt":"2026-10-01T00:00:00Z"},{"headRefName":"b","headRefOid":"oid2","state":"OPEN","updatedAt":"2026-10-02T00:00:00Z"},{"headRefName":"c","headRefOid":"oid3","state":"CLOSED","updatedAt":"2026-10-03T00:00:00Z"},{"headRefName":"d","headRefOid":"","state":"CLOSED","updatedAt":"2026-10-04T00:00:00Z"}]`

type ghRun struct {
	name string
	dir  string
	args []string
}

func ghRunner(stdout, stderr string, code int, runErr error) (sysexec.RunFunc, *[]ghRun) {
	var calls []ghRun
	run := func(_ context.Context, name, dir string, args, _ []string, _ io.Reader, out, errw io.Writer) (int, error) {
		calls = append(calls, ghRun{name: name, dir: dir, args: slices.Clone(args)})
		_, _ = io.WriteString(out, stdout)
		_, _ = io.WriteString(errw, stderr)
		return code, runErr
	}
	return run, &calls
}

func ghLookupsByName() map[string]func(context.Context, sysexec.RunFunc, string) error {
	discard := func(_ any, err error) error { return err }
	return map[string]func(context.Context, sysexec.RunFunc, string) error{
		"GhOpenPRUpdates": func(c context.Context, r sysexec.RunFunc, d string) error { return discard(GhOpenPRUpdates(c, r, d)) },
		"GhPullRequestHeads": func(c context.Context, r sysexec.RunFunc, d string) error {
			return discard(GhPullRequestHeads(c, r, d))
		},
		"GhMergedPullRequestTips": func(c context.Context, r sysexec.RunFunc, d string) error {
			return discard(GhMergedPullRequestTips(c, r, d))
		},
		"GhClosedPullRequestTips": func(c context.Context, r sysexec.RunFunc, d string) error {
			return discard(GhClosedPullRequestTips(c, r, d))
		},
	}
}

func TestGhLookups_ParseTheInjectedRunnersAnswer(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir := t.TempDir()
	run, calls := ghRunner(ghLookupRows, "", 0, nil)

	updates, err := GhOpenPRUpdates(ctx, run, dir)
	if err != nil || len(updates["a"]) != 1 || len(updates["b"]) != 1 {
		t.Fatalf("GhOpenPRUpdates = %v, err=%v", updates, err)
	}
	heads, err := GhPullRequestHeads(ctx, run, dir)
	if err != nil || !reflect.DeepEqual(heads, map[string]bool{"oid1": true, "oid2": true, "oid3": true}) {
		t.Fatalf("GhPullRequestHeads = %v, err=%v", heads, err)
	}
	merged, err := GhMergedPullRequestTips(ctx, run, dir)
	if err != nil || !reflect.DeepEqual(merged, map[string][]string{"a": {"oid1"}}) {
		t.Fatalf("GhMergedPullRequestTips = %v, err=%v", merged, err)
	}
	closed, err := GhClosedPullRequestTips(ctx, run, dir)
	if err != nil || !reflect.DeepEqual(closed, map[string][]string{"c": {"oid3"}}) {
		t.Fatalf("GhClosedPullRequestTips = %v, err=%v", closed, err)
	}
	if len(*calls) != 4 {
		t.Fatalf("%d runner calls, want 4", len(*calls))
	}
	for _, c := range *calls {
		if c.name != "gh" || c.dir != dir || !slices.Equal(c.args[:2], []string{"pr", "list"}) {
			t.Errorf("runner call %+v, want gh pr list in %s", c, dir)
		}
	}
}

func TestGhLookups_ANonZeroExitIsAGhThatRanAndFailed(t *testing.T) {
	t.Parallel()
	for name, lookup := range ghLookupsByName() {
		run, _ := ghRunner("", "auth required", 4, nil)
		err := lookup(context.Background(), run, t.TempDir())
		if err == nil || errors.Is(err, gc.ErrPRLookupUnavailable) {
			t.Errorf("%s err = %v, want a failure that is not the unavailable sentinel", name, err)
		}
	}
}

func TestGhLookups_ARunnerThatCannotStartGhIsUnavailable(t *testing.T) {
	t.Parallel()
	cause := errors.New("gh not found")
	for name, lookup := range ghLookupsByName() {
		run, _ := ghRunner("", "", -1, cause)
		err := lookup(context.Background(), run, t.TempDir())
		if !errors.Is(err, gc.ErrPRLookupUnavailable) || !errors.Is(err, cause) {
			t.Errorf("%s err = %v, want the unavailable sentinel wrapping the cause", name, err)
		}
	}
}

func TestGhOpenPRUpdates_AnUnreadableAnswerFails(t *testing.T) {
	t.Parallel()
	run, _ := ghRunner("not json", "", 0, nil)
	if _, err := GhOpenPRUpdates(context.Background(), run, t.TempDir()); err == nil {
		t.Error("garbage answer: nil error")
	}
}

func TestBindPullRequestLookups_EachOptionReadsThroughTheGivenRunner(t *testing.T) {
	t.Parallel()
	run, calls := ghRunner(ghLookupRows, "", 0, nil)
	opts := BindPullRequestLookups(gc.DevOptions{}, run)
	ctx := context.Background()
	if got, err := opts.OpenPRs(ctx, "d"); err != nil || len(got) != 4 {
		t.Errorf("OpenPRs = %v, %v", got, err)
	}
	if got, err := opts.PRHeads(ctx, "d"); err != nil || len(got) != 3 {
		t.Errorf("PRHeads = %v, %v", got, err)
	}
	if got, err := opts.MergedPRs(ctx, "d"); err != nil || len(got) != 1 {
		t.Errorf("MergedPRs = %v, %v", got, err)
	}
	if got, err := opts.ClosedPRs(ctx, "d"); err != nil || len(got) != 1 {
		t.Errorf("ClosedPRs = %v, %v", got, err)
	}
	if len(*calls) != 4 {
		t.Errorf("%d runner calls, want 4", len(*calls))
	}
}
