package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/ship"
)

type s3aHub struct {
	bare  *gittest.Repo
	plane string
	unit  string
}

func newS3aHub(t *testing.T) s3aHub {
	t.Helper()
	seed := gittest.Fixture(t)
	seed.Write(".evolve/policy.json", "{}")
	seed.Write("base.txt", "base\n")
	seed.Git("add", ".")
	seed.Git("commit", "-q", "-m", "base")
	root := t.TempDir()
	bare := seed.CloneBare(seed.Dir, filepath.Join(root, ".repo.git"))
	plane, unit := filepath.Join(root, "runtime"), filepath.Join(root, "console")
	bare.Git("worktree", "add", "-q", plane, "main")
	bare.Git("worktree", "add", "-q", "-b", "console", unit, "main")
	return s3aHub{bare: bare, plane: plane, unit: unit}
}

func (h s3aHub) runVerb(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	env := integrationEnv{Git: integration.SysGit(), Root: h.unit}
	rc := runIntegrationEnv(env, append([]string{"main-source"}, args...), &stdout, &stderr)
	return rc, stdout.String(), stderr.String()
}

func TestIntegrationRerunOnADetachedLocalHubFailsClosed(t *testing.T) {
	t.Parallel()
	h := newS3aHub(t)
	writeShipPolicy(t, h.plane, localPolicy)
	h.bare.Git("-C", h.plane, "checkout", "-q", "--detach")
	var stdout, stderr bytes.Buffer

	rc := runIntegrationEnv(integrationEnv{Git: integration.SysGit(), Root: h.unit}, []string{"rerun"}, &stdout, &stderr)

	if rc != exitIO || stderr.Len() == 0 {
		t.Fatalf("rc = %d, stderr = %q; want exit %d, the failure of the resolver, and never exit %d of the github advice", rc, stderr.String(), exitIO, exitRefused)
	}
}

func TestMainSourceOfRefusesAPlaneWhoseDirectoryIsGone(t *testing.T) {
	t.Parallel()
	h := newS3aHub(t)
	writeShipPolicy(t, h.plane, localPolicy)
	if err := os.RemoveAll(h.plane); err != nil {
		t.Fatal(err)
	}

	source, err := mainSourceOf(h.unit)

	if err == nil || source != "" {
		t.Fatalf("mainSourceOf = %q, %v; want an error and an empty source, never github", source, err)
	}
}

func TestMainSourceVerbKeepsTheHubDeclarationAcrossAPruneAndAReAdd(t *testing.T) {
	t.Parallel()
	h := newS3aHub(t)

	rc, _, stderr := h.runVerb(t, "set", "local", "--project-root", h.unit)
	if rc != 0 {
		t.Fatalf("set local: rc = %d, stderr = %q", rc, stderr)
	}
	if got := strings.TrimSpace(h.bare.Git("config", "--local", "--get-all", "evolve.mainSource")); got != "local" {
		t.Fatalf("the common dir holds %q; want local", got)
	}
	if err := os.RemoveAll(h.plane); err != nil {
		t.Fatal(err)
	}
	h.bare.Git("worktree", "prune")

	source, err := mainSourceOf(h.unit)
	if !errors.Is(err, mainsource.ErrNoPlane) || source != "" {
		t.Fatalf("after a prune: %q, %v; want ErrNoPlane", source, err)
	}
	h.bare.Git("worktree", "add", "-q", h.plane, "main")
	source, err = mainSourceOf(h.unit)
	if err != nil || source != "local" {
		t.Fatalf("after a re-add: %q, %v; want local", source, err)
	}
}

func TestMainSourceVerbRefusesABadValueAndWritesNothing(t *testing.T) {
	t.Parallel()
	h := newS3aHub(t)

	for _, args := range [][]string{{"set", "origin", "--project-root", h.unit}, {"set", "--project-root", h.unit}, {"get", "local"}, {}} {
		rc, _, _ := h.runVerb(t, args...)
		if rc == 0 {
			t.Errorf("args %v: rc = 0; want a refusal", args)
		}
	}

	if _, err := mainSourceOf(h.unit); err != nil {
		t.Fatal(err)
	}
	if got, _ := integration.SysGit()(context.Background(), h.unit, "", "config", "--local", "--get-all", "evolve.mainSource"); got != "" {
		t.Fatalf("the refused verbs wrote %q", got)
	}
}

func TestMainSourceDeclarationsThatDisagreeOrDoNotReadFailClosed(t *testing.T) {
	t.Parallel()
	for name, prepare := range map[string]func(h s3aHub){
		"hub local, plane github": func(h s3aHub) {
			h.bare.Git("config", "--local", "evolve.mainSource", "local")
			writeShipPolicy(t, h.plane, githubPolicy)
		},
		"two hub values": func(h s3aHub) {
			h.bare.Git("config", "--local", "evolve.mainSource", "local")
			h.bare.Git("config", "--local", "--add", "evolve.mainSource", "github")
		},
		"a hub value that is no source": func(h s3aHub) { h.bare.Git("config", "--local", "evolve.mainSource", "origin") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newS3aHub(t)
			prepare(h)

			source, err := mainSourceOf(h.unit)

			if err == nil || source != "" {
				t.Fatalf("mainSourceOf = %q, %v; want an error and no source", source, err)
			}
		})
	}
}

func TestCycleWiringStopsOnAMainSourceResolveError(t *testing.T) {
	for name, build := range map[string]func(t *testing.T) (root string){
		"a policy of the project root that does not parse": func(t *testing.T) string {
			root := t.TempDir()
			writeMalformedPolicy(t, root)
			return root
		},
		"an unknown main_source in the plane": func(t *testing.T) string {
			h := newS3aHub(t)
			writeShipPolicy(t, h.plane, `{"integration":{"main_source":"origin"}}`)
			return h.unit
		},
		"a detached plane that declares local": func(t *testing.T) string {
			h := newS3aHub(t)
			writeShipPolicy(t, h.plane, localPolicy)
			h.bare.Git("-C", h.plane, "checkout", "-q", "--detach")
			return h.unit
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := build(t)
			var console bytes.Buffer

			d := wireOrchestratorDeps(root, filepath.Join(root, ".evolve"), &console, routingRun{})

			if d.RoutingErr == nil || d.Orchestrator != nil || len(d.Runners) != 0 {
				t.Fatalf("RoutingErr = %v, orchestrator = %v, runners = %d; want an error and no ship runner", d.RoutingErr, d.Orchestrator, len(d.Runners))
			}
			if strings.Contains(console.String(), "WARN") {
				t.Fatalf("the source error was logged as a WARN: %q", console.String())
			}
			var syntax *json.SyntaxError
			if strings.HasPrefix(name, "a policy") && !errors.As(d.RoutingErr, &syntax) {
				t.Fatalf("RoutingErr = %v; want it to keep the parse error", d.RoutingErr)
			}
		})
	}
	t.Run("a unit with a malformed policy of its own still wires, and warns", func(t *testing.T) {
		h := newS3aHub(t)
		writeMalformedPolicy(t, h.unit)
		var console bytes.Buffer

		d := wireOrchestratorDeps(h.unit, filepath.Join(h.unit, ".evolve"), &console, routingRun{})

		if errors.Is(d.RoutingErr, mainsource.ErrNoPlane) || !strings.Contains(console.String(), "[policy] WARN") {
			t.Fatalf("RoutingErr = %v, console = %q; want the source of the plane to resolve and the policy WARN of the unit", d.RoutingErr, console.String())
		}
	})
}

func TestMainSourceVerbReportsUsageAnAbsentRootAndADisagreementAfterTheWrite(t *testing.T) {
	t.Parallel()
	h := newS3aHub(t)
	writeShipPolicy(t, h.plane, githubPolicy)

	help, helpOut, _ := h.runVerb(t, "--help")
	badFlag, _, _ := h.runVerb(t, "--no-such-flag")
	absent, _, _ := h.runVerb(t, "set", "local", "--project-root", filepath.Join(t.TempDir(), "absent"))
	noStore, _, _ := h.runVerb(t, "set", "local", "--project-root", t.TempDir())
	conflict, _, _ := h.runVerb(t, "set", "local", "--project-root", h.unit)
	agreed, agreedOut, _ := h.runVerb(t, "set", "github", "--project-root", h.unit)

	if help != 0 || helpOut != integrationMainSourceUsage+"\n" {
		t.Errorf("--help: rc = %d, out = %q", help, helpOut)
	}
	if badFlag != exitUsage {
		t.Errorf("a flag that does not exist: rc = %d; want %d", badFlag, exitUsage)
	}
	if absent == 0 {
		t.Error("an absent project root was accepted")
	}
	if noStore != exitIO {
		t.Errorf("a root with no git store: rc = %d; want %d, because git has nowhere to write", noStore, exitIO)
	}
	if conflict != exitIO {
		t.Errorf("a hub value local beside a plane policy github: rc = %d; want %d and no github reading", conflict, exitIO)
	}
	if agreed != 0 || agreedOut != "integration.main_source is github\n" {
		t.Errorf("set github: rc = %d, out = %q", agreed, agreedOut)
	}
}

func TestCycleRunAtLocalRefusesBeforeAnyPhase(t *testing.T) {
	t.Parallel()
	local := orchDeps{Main: mainsource.Main{Source: "local"}}

	for _, verb := range []string{"evolve cycle run", "evolve loop"} {
		var stderr bytes.Buffer

		rc, refused := refuseDeps(local, verb, &stderr)

		if !refused || rc != exitRoutingRefused || !strings.HasPrefix(stderr.String(), verb+": ") {
			t.Errorf("%s: rc = %d, refused = %v, stderr = %q; want exitRoutingRefused and a message with the verb", verb, rc, refused, stderr.String())
		}
	}
	if err := local.refusal(); !errors.Is(err, ship.ErrLanesNeedSliceS3) {
		t.Errorf("refusal at local = %v; want ErrLanesNeedSliceS3", err)
	}
	routing := errors.New("routing")
	if err := (orchDeps{RoutingErr: routing, Main: mainsource.Main{Source: "local"}}).refusal(); !errors.Is(err, routing) {
		t.Errorf("a routing error must come first; got %v", err)
	}
	var stderr bytes.Buffer
	if rc, refused := refuseDeps(orchDeps{Main: mainsource.Main{Source: "github"}}, "evolve loop", &stderr); refused || rc != 0 || stderr.Len() != 0 {
		t.Errorf("a github run was refused: rc = %d, stderr = %q", rc, stderr.String())
	}
}
