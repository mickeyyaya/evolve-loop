package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/ship"
)

const (
	githubPolicy = `{"integration":{"main_source":"github"}}`
	shipLocal    = `{"integration":{"main_source":"local"}}`
)

func writeShipPolicy(t *testing.T, root, body string) {
	t.Helper()
	if body == "" {
		return
	}
	path := filepath.Join(root, ".evolve", "policy.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func declareHubLocalWhenPolicyIs(t *testing.T, dir, body string) {
	t.Helper()
	if body != shipLocal {
		return
	}
	if err := mainsource.SetHubDeclaration(context.Background(), mainsource.SysGit(), dir, "local"); err != nil {
		t.Fatal(err)
	}
}

func shipRootWithPolicy(t *testing.T, body string) string {
	t.Helper()
	root := t.TempDir()
	writeShipPolicy(t, root, body)
	return root
}

type shipHub struct {
	hub  *gittest.Repo
	unit string
}

func newShipHub(t *testing.T, hubPolicy, unitPolicy string) shipHub {
	t.Helper()
	hub := gittest.Fixture(t)
	hub.Write("base.txt", "base\n")
	hub.Git("add", ".")
	hub.Git("commit", "-q", "-m", "base")
	writeShipPolicy(t, hub.Dir, hubPolicy)
	declareHubLocalWhenPolicyIs(t, hub.Dir, hubPolicy)
	unit := filepath.Join(t.TempDir(), "unit")
	hub.Git("worktree", "add", "-q", "-b", "cl/unit", unit)
	writeShipPolicy(t, unit, unitPolicy)
	return shipHub{hub: hub, unit: unit}
}

func TestResolveShipPlan_CarriesTheMainSourceAndKeepsTheRefusalOfABadPullRequestRequest(t *testing.T) {
	t.Parallel()
	var stderr bytes.Buffer

	plan, rc := resolveShipPlan(shipPlanRequest{class: "manual", root: shipRootWithPolicy(t, shipLocal)}, &stderr)
	if rc != 0 || plan.mainSource != "local" || plan.prBranch != "" {
		t.Fatalf("plan = %+v, rc = %d; want the local source and no branch", plan, rc)
	}
	plan, rc = resolveShipPlan(shipPlanRequest{pr: shipPrRequest{enabled: true}, class: "cycle", root: shipRootWithPolicy(t, "")}, &stderr)
	if rc != shipPrRefusedExit || plan != (shipPlan{}) {
		t.Fatalf("plan = %+v, rc = %d; want the refusal %d of --pr outside the manual class", plan, rc, shipPrRefusedExit)
	}
	plan, rc = resolveShipPlan(shipPlanRequest{class: "manual", root: shipRootWithPolicy(t, `{"integration":`)}, &stderr)
	if rc != 1 || plan != (shipPlan{}) {
		t.Fatalf("plan = %+v, rc = %d; want rc 1 for a policy that does not parse", plan, rc)
	}
}

func TestResolveShipPlan_RefusesThePullRequestWhereTheHubMainSourceIsLocal(t *testing.T) {
	t.Parallel()
	var stderr bytes.Buffer

	plan, rc := resolveShipPlan(shipPlanRequest{pr: shipPrRequest{enabled: true}, class: "manual", root: shipRootWithPolicy(t, shipLocal)}, &stderr)

	if rc != shipPrRefusedExit || plan != (shipPlan{}) {
		t.Fatalf("plan = %+v, rc = %d; want the refusal %d of --pr at the local source", plan, rc, shipPrRefusedExit)
	}
	if stderr.Len() == 0 {
		t.Fatal("the refusal printed nothing")
	}
}

func TestRefuseShipPrAtLocalSource_RefusesOnlyAPullRequestAtTheLocalSource(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		enabled bool
		source  string
		refused bool
	}{
		"pr at local":     {true, "local", true},
		"pr at github":    {true, "github", false},
		"no pr at local":  {false, "local", false},
		"no pr at github": {false, "github", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := refuseShipPrAtLocalSource(shipPrRequest{enabled: tc.enabled}, tc.source)

			if got := errors.Is(err, errShipPrAtLocalSource); got != tc.refused || (err != nil) != tc.refused {
				t.Fatalf("err = %v, want refused = %v", err, tc.refused)
			}
		})
	}
}

func TestResolveShipMainSource_ReadsTheMainSourceOfThePolicy(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ policy, want string }{
		"no policy":  {"", "github"},
		"github":     {githubPolicy, "github"},
		"local":      {shipLocal, "local"},
		"no setting": {`{}`, "github"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			source, rc := resolveShipMainSource(shipRootWithPolicy(t, tc.policy), &bytes.Buffer{})

			if rc != 0 || source != tc.want {
				t.Fatalf("source = %q, rc = %d; want %q", source, rc, tc.want)
			}
		})
	}
}

func TestResolveShipMainSource_RefusesAnUnknownMainSourceAndAPolicyThatDoesNotParse(t *testing.T) {
	t.Parallel()
	for name, body := range map[string]string{
		"an unknown word":  `{"integration":{"main_source":"origin"}}`,
		"a corrupt policy": `{"integration":`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var stderr bytes.Buffer

			source, rc := resolveShipMainSource(shipRootWithPolicy(t, body), &stderr)

			if rc != 1 || source != "" || !strings.HasPrefix(stderr.String(), "evolve ship: ") {
				t.Fatalf("source = %q, rc = %d, stderr = %q; want rc 1, no source and a message on stderr", source, rc, stderr.String())
			}
		})
	}
}

func TestHubMainSource_ReadsThePolicyOfTheHubAndNotOfTheUnitWorktree(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ hub, unit, want string }{
		"the hub says local, the unit says github": {shipLocal, githubPolicy, "local"},
		"the hub says local, the unit has none":    {shipLocal, "", "local"},
		"the hub says github, the unit says local": {githubPolicy, shipLocal, "github"},
		"the hub has none, the unit says local":    {"", shipLocal, "github"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newShipHub(t, tc.hub, tc.unit)

			source, err := mainSourceOf(h.unit)

			if err != nil || source != tc.want {
				t.Fatalf("hubMainSource = %q, %v; want %q from the hub", source, err, tc.want)
			}
		})
	}
}

func TestHubMainSource_RefusesWhenTheHubPolicyIsBadEvenIfTheUnitPolicyIsGood(t *testing.T) {
	t.Parallel()
	for name, body := range map[string]string{
		"an unknown word":  `{"integration":{"main_source":"origin"}}`,
		"a corrupt policy": `{"integration":`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newShipHub(t, body, githubPolicy)

			source, err := mainSourceOf(h.unit)

			if err == nil || source != "" {
				t.Fatalf("hubMainSource = %q, %v; want a refusal, never a fall back to the unit policy", source, err)
			}
		})
	}
}

func TestHubMainSource_ADetachedHubThatDeclaresLocalRefusesInsteadOfReadingGitHub(t *testing.T) {
	t.Parallel()
	h := newShipHub(t, shipLocal, githubPolicy)
	h.hub.Git("checkout", "-q", "--detach")

	source, err := mainSourceOf(h.unit)

	if !errors.Is(err, mainsource.ErrNoPlane) || source != "" {
		t.Fatalf("mainSourceOf = %q, %v; want ErrNoPlane by rule R4, never github", source, err)
	}
}

func TestHubMainSource_RefusesWhenGitCannotListTheWorktrees(t *testing.T) {
	t.Parallel()
	root := shipRootWithPolicy(t, githubPolicy)
	if err := os.WriteFile(filepath.Join(root, ".git"), []byte("gitdir: /no/such/place\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	source, err := mainSourceOf(root)

	if err == nil || source != "" {
		t.Fatalf("hubMainSource = %q, %v; want a refusal when git cannot say where the hub is", source, err)
	}
}

func TestRunShipCmd_AUnitWorktreeOfAGithubPolicyTakesTheLocalSourceOfTheHub(t *testing.T) {
	calls := stubShipRun(t, ship.RunResult{}, nil)
	h := newShipHub(t, shipLocal, githubPolicy)

	rc := runShipCmd([]string{"--class", "manual", "--project-root", h.unit, "feat: unit"}, nil, io.Discard, io.Discard)

	if rc != 0 || len(*calls) != 1 || (*calls)[0].MainSource != "local" {
		t.Fatalf("rc = %d, calls = %+v; want one ship call with the main source local of the hub, so the unit pushes nothing", rc, *calls)
	}
}

func TestRunShipCmd_RefusesBeforeShipWhenTheHubPolicyIsBad(t *testing.T) {
	calls := stubShipRun(t, ship.RunResult{}, nil)
	h := newShipHub(t, `{"integration":{"main_source":"origin"}}`, githubPolicy)
	var stderr bytes.Buffer

	rc := runShipCmd([]string{"--class", "manual", "--project-root", h.unit, "feat: unit"}, nil, io.Discard, &stderr)

	if rc != 1 || len(*calls) != 0 || !strings.Contains(stderr.String(), "integration.main_source must be github or local") {
		t.Fatalf("rc = %d, calls = %d, stderr = %q; want rc 1, no ship run and the named error", rc, len(*calls), stderr.String())
	}
}
