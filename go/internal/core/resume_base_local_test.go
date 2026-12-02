package core

import (
	"context"
	"errors"
	"io"
	"strconv"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
)

func countingRunner(calls *[]string, stdout string) func(context.Context, string, string, []string, []string, io.Reader, io.Writer, io.Writer) (int, error) {
	return func(_ context.Context, _, _ string, args, _ []string, _ io.Reader, out, _ io.Writer) (int, error) {
		*calls = append(*calls, strings.Join(args, " "))
		_, err := io.WriteString(out, stdout)
		return 0, err
	}
}

func TestDefaultMainAhead_AtLocalCountsTheCommitsOfTheLocalMainPastTheBase(t *testing.T) {
	t.Parallel()
	var calls []string

	n, err := mainAheadVia(resolvesTo(localMain(), nil), countingRunner(&calls, "2\n"), t.TempDir(), "BASE")

	if err != nil || n != 2 {
		t.Fatalf("mainAheadVia = %d, %v; want 2", n, err)
	}
	if want := "rev-list --count BASE..refs/heads/main"; len(calls) != 1 || calls[0] != want {
		t.Fatalf("git calls = %v; want the one count %q against refs/heads/main", calls, want)
	}
}

func TestDefaultMainAhead_RefusesASourceThatDoesNotResolve(t *testing.T) {
	t.Parallel()
	var calls []string

	n, err := mainAheadVia(resolvesTo(mainsource.Main{}, mainsource.ErrMainSourceConflict), countingRunner(&calls, "2\n"), t.TempDir(), "BASE")

	if !errors.Is(err, mainsource.ErrMainSourceConflict) || n != 0 || len(calls) != 0 {
		t.Fatalf("mainAheadVia = %d, %v, calls %v; want the conflict error and no git command", n, err, calls)
	}
}

func TestDefaultMainAhead_AFailingCountIsTheErrorNotAParseOfItsEmptyOutput(t *testing.T) {
	t.Parallel()
	failing := func(_ context.Context, _, _ string, _, _ []string, _ io.Reader, _, errw io.Writer) (int, error) {
		_, err := io.WriteString(errw, "fatal: bad revision\n")
		return 128, err
	}

	n, err := mainAheadVia(resolvesTo(localMain(), nil), failing, t.TempDir(), "BASE")

	if n != 0 || err == nil || errors.Is(err, strconv.ErrSyntax) {
		t.Fatalf("mainAheadVia = %d, %v; want the failed git count as the error, never a parse of its empty output", n, err)
	}
}

func TestDefaultMainAhead_ARunnerThatCannotStartGitIsTheError(t *testing.T) {
	t.Parallel()
	boom := errors.New("git cannot start")
	unstartable := func(context.Context, string, string, []string, []string, io.Reader, io.Writer, io.Writer) (int, error) {
		return 0, boom
	}

	n, err := mainAheadVia(resolvesTo(localMain(), nil), unstartable, t.TempDir(), "BASE")

	if n != 0 || !errors.Is(err, boom) {
		t.Fatalf("mainAheadVia = %d, %v; want the runner error", n, err)
	}
}

func TestWarnMainMoved_AtLocalNamesTheLocalMain(t *testing.T) {
	t.Parallel()
	var log strings.Builder
	opts := ResumeOptions{Log: &log, MainAhead: func(string, string) (int, error) { return 2, nil }}

	reportMainMoved(integrationMainName(resolvesTo(localMain(), nil), "/root"), "/root", "BASE", opts)

	if got := log.String(); !strings.Contains(got, "WARN: main is 2 commit(s) past the base BASE") || strings.Contains(got, "origin/") {
		t.Fatalf("log %q; want the warning to name main and never origin/main", got)
	}
}

func TestWarnMainMoved_NamesTheGitHubMainWhenTheSourceDoesNotResolve(t *testing.T) {
	t.Parallel()
	var log strings.Builder
	opts := ResumeOptions{Log: &log, MainAhead: func(string, string) (int, error) { return 0, errors.New("boom") }}

	reportMainMoved(integrationMainName(resolvesTo(mainsource.Main{}, mainsource.ErrMainSourceConflict), "/root"), "/root", "BASE", opts)

	if got := log.String(); !strings.Contains(got, "could not compare the base BASE with origin/main") {
		t.Fatalf("log %q; want the name of today", got)
	}
}

func TestWarnMainMoved_SkipsAnEmptyBase(t *testing.T) {
	t.Parallel()
	var log strings.Builder

	warnMainMoved("/root", "", ResumeOptions{Log: &log, MainAhead: func(string, string) (int, error) { return 9, nil }})

	if log.Len() != 0 {
		t.Fatalf("log %q; want nothing for an empty base", log.String())
	}
}
