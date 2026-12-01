package ship

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/credsource"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/ship/landing"
)

type stubSource struct{ err error }

func (stubSource) Name() string { return "stub" }

func (s stubSource) Env(context.Context) ([]string, error) { return []string{"GH_TOKEN=secret"}, s.err }

func TestWiredLanding_ARealPushGivesOneCredentialReport(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		src  credsource.Source
		dry  bool
		want string
	}{
		{"source answers", stubSource{}, false, "credsource shadow: stub: ok\n"},
		{"source fails", stubSource{err: credsource.ErrItemMissing}, false, "credsource shadow: stub: " + credsource.ErrItemMissing.Error() + "\n"},
		{"dry run", stubSource{}, true, ""},
		{"no source", nil, false, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			opts, _, stderr := pinOptions(t, ClassCycle)
			opts.CredentialSource = c.src
			r := newArgvRecorder(opts)
			scriptGreenPost(r)
			req := landing.PushRequest{Branch: pinBranch, Site: landing.SiteDirect, DryRun: c.dry}
			if _, err := opts.landing().Push(context.Background(), req); err != nil {
				t.Fatal(err)
			}
			if got := stderr.String(); got != c.want || strings.Contains(got, "secret") {
				t.Fatalf("stderr = %q, want %q", got, c.want)
			}
		})
	}
}

func TestShipOptions_CarryTheConfiguredCredentialSource(t *testing.T) {
	t.Parallel()
	src := stubSource{}
	opts := New(Config{CredentialSource: src}).shipOptions(core.PhaseRequest{ProjectRoot: t.TempDir(), Cycle: 3}, "msg")
	if opts.CredentialSource != src {
		t.Fatalf("CredentialSource = %v, want the configured source", opts.CredentialSource)
	}
}

func TestWiredLanding_AnUnsetStderrAndASleepSeamStillPush(t *testing.T) {
	t.Parallel()
	opts, _, _ := pinOptions(t, ClassCycle)
	opts.Stderr = nil
	opts.Sleep = func(time.Duration) {}
	opts.CredentialSource = stubSource{err: errors.New("down")}
	r := newArgvRecorder(opts)
	scriptGreenPost(r)
	out, err := opts.landing().Push(context.Background(), landing.PushRequest{Branch: pinBranch, Site: landing.SiteDirect})
	if err != nil || out.Head != pinHead {
		t.Fatalf("Push = %+v, %v; want head %s", out, err, pinHead)
	}
}

func TestHostCredentialSource_WarnsAndReturnsNilWhenTheHostCannotBeResolved(t *testing.T) {
	t.Parallel()
	var warn strings.Builder
	noHome := func() (string, error) { return "", errors.New("no home") }
	if src := hostCredentialSource("linux", noHome, &warn); src != nil || !strings.Contains(warn.String(), "no home") {
		t.Fatalf("no home: src=%v warn=%q", src, warn.String())
	}
	warn.Reset()
	home := func() (string, error) { return t.TempDir(), nil }
	if src := hostCredentialSource("plan9", home, &warn); src != nil || !strings.Contains(warn.String(), "plan9") {
		t.Fatalf("plan9: src=%v warn=%q", src, warn.String())
	}
	if src := hostCredentialSource("linux", home, &warn); src == nil || src.Name() != "libsecret" {
		t.Fatalf("linux: src=%v", src)
	}
	if HostCredentialSource(&warn) == nil && warn.Len() == 0 {
		t.Fatal("HostCredentialSource returned nil without a warning")
	}
}

type deadlineSource struct{ deadline *time.Time }

func (deadlineSource) Name() string { return "deadline" }

func (s deadlineSource) Env(ctx context.Context) ([]string, error) {
	if d, ok := ctx.Deadline(); ok {
		*s.deadline = d
	}
	return nil, nil
}

func TestObserveCredential_BoundsTheLookupByTheProbeTimeout(t *testing.T) {
	t.Parallel()
	var got time.Time
	opts := Options{CredentialSource: deadlineSource{deadline: &got}}
	before := time.Now()
	opts.observeCredential(context.Background())
	if got.IsZero() {
		t.Fatal("the source ran without a deadline")
	}
	if left := got.Sub(before); left <= 0 || left > credentialProbeTimeout+time.Second {
		t.Fatalf("deadline in %v, want within %v", left, credentialProbeTimeout)
	}
}

func TestPhase_HasCredentialSourceReportsTheConfiguredSource(t *testing.T) {
	t.Parallel()
	if New(Config{}).HasCredentialSource() {
		t.Fatal("a phase with no source reports one")
	}
	if !New(Config{CredentialSource: stubSource{}}).HasCredentialSource() {
		t.Fatal("a phase with a source reports none")
	}
}
