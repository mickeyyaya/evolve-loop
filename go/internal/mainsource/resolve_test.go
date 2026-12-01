package mainsource

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func resolveFrom(t *testing.T, dir string) (Main, error) {
	t.Helper()
	return Resolve(context.Background(), dir)
}

func sameDir(t *testing.T, a, b string) bool {
	t.Helper()
	ra, _ := filepath.EvalSymlinks(a)
	rb, _ := filepath.EvalSymlinks(b)
	return ra == rb
}

func TestResolveFollowsThePlaneRule(t *testing.T) {
	t.Parallel()

	t.Run("R1 no git store reads the policy of the project root", func(t *testing.T) {
		t.Parallel()
		for body, want := range map[string]string{policyLocal: "local", policyGitHub: "github", "": "github"} {
			root := t.TempDir()
			if body != "" {
				writePolicy(t, root, body)
			}

			m, err := resolveFrom(t, root)

			if err != nil || m.Source != want || m.Plane != root {
				t.Errorf("policy %q: got %+v, %v; want source %s and plane %s", body, m, err, want, root)
			}
		}
	})

	t.Run("R2 github with no declaration, seen from a unit", func(t *testing.T) {
		t.Parallel()
		h := newScratchHub(t)

		m, err := resolveFrom(t, h.unit)

		if err != nil || m.Source != "github" || m.Ref != "refs/remotes/origin/main" || m.Name != "origin/main" || !sameDir(t, m.Plane, h.plane) {
			t.Fatalf("got %+v, %v; want github on origin/main with the plane %s", m, err, h.plane)
		}
	})

	t.Run("R2 local from the hub declaration, a unit policy with no key", func(t *testing.T) {
		t.Parallel()
		h := newScratchHub(t)
		h.declare("local")
		writePolicy(t, h.unit, policyEmpty)

		m, err := resolveFrom(t, h.unit)

		if err != nil || m.Source != "local" || m.Ref != "refs/heads/main" || m.Name != "main" || !sameDir(t, m.Plane, h.plane) {
			t.Fatalf("got %+v, %v; want local on main with the plane %s", m, err, h.plane)
		}
	})

	t.Run("R2 a unit that says local never decides", func(t *testing.T) {
		t.Parallel()
		h := newScratchHub(t)
		writePolicy(t, h.unit, policyLocal)

		m, err := resolveFrom(t, h.unit)

		if err != nil || m.Source != "github" {
			t.Fatalf("got %+v, %v; want github, because only the plane decides", m, err)
		}
	})

	t.Run("R3 no worktree holds main and each worktree reads github", func(t *testing.T) {
		t.Parallel()
		h := newScratchHub(t)
		h.bare.Git("-C", h.plane, "checkout", "-q", "--detach")
		writePolicy(t, h.plane, policyGitHub)

		m, err := resolveFrom(t, h.unit)

		if err != nil || m.Source != "github" || m.Plane != "" {
			t.Fatalf("got %+v, %v; want github with no plane", m, err)
		}
	})

	t.Run("R4 a detached plane that declares local stops the reader, whatever the unit says", func(t *testing.T) {
		t.Parallel()
		h := newScratchHub(t)
		h.bare.Git("-C", h.plane, "checkout", "-q", "--detach")
		writePolicy(t, h.plane, policyLocal)
		writePolicy(t, h.unit, policyGitHub)

		m, err := resolveFrom(t, h.unit)

		if !errors.Is(err, ErrNoPlane) || m.Source != "" {
			t.Fatalf("got %+v, %v; want ErrNoPlane and no source", m, err)
		}
	})

	t.Run("R4 a durable declaration local and no plane", func(t *testing.T) {
		t.Parallel()
		h := newScratchHub(t)
		h.declare("local")
		h.bare.Git("-C", h.plane, "checkout", "-q", "--detach")

		m, err := resolveFrom(t, h.unit)

		if !errors.Is(err, ErrNoPlane) || m.Source != "" {
			t.Fatalf("got %+v, %v; want ErrNoPlane and no source", m, err)
		}
	})

	t.Run("R4 a worktree with an unknown declaration", func(t *testing.T) {
		t.Parallel()
		h := newScratchHub(t)
		h.bare.Git("-C", h.plane, "checkout", "-q", "--detach")
		writePolicy(t, h.plane, `{"integration":`)

		_, err := resolveFrom(t, h.unit)

		if !errors.Is(err, ErrNoPlane) {
			t.Fatalf("err = %v; want ErrNoPlane", err)
		}
	})

	t.Run("R5 git cannot list the worktrees", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		writePolicy(t, root, policyGitHub)
		if err := os.WriteFile(filepath.Join(root, ".git"), []byte("gitdir: /no/such/place\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		m, err := resolveFrom(t, root)

		if err == nil || m.Source != "" {
			t.Fatalf("got %+v, %v; want an error and no source", m, err)
		}
	})

	t.Run("R6 the policy of the plane does not load or holds an unknown value", func(t *testing.T) {
		t.Parallel()
		for name, body := range map[string]string{"corrupt": `{"integration":`, "unknown value": `{"integration":{"main_source":"origin"}}`} {
			h := newScratchHub(t)
			h.declare("local")
			writePolicy(t, h.plane, body)

			m, err := resolveFrom(t, h.unit)

			if err == nil || errors.Is(err, ErrNoPlane) || m.Source != "" {
				t.Errorf("%s: got %+v, %v; want a load error and no source", name, m, err)
			}
		}
	})
}

func TestResolveRefusesAPlaneWhoseDirectoryIsGone(t *testing.T) {
	t.Parallel()

	for name, prepare := range map[string]func(t *testing.T, h scratchHub){
		"removed": func(t *testing.T, h scratchHub) {
			if err := os.RemoveAll(h.plane); err != nil {
				t.Fatal(err)
			}
		},
		"moved": func(t *testing.T, h scratchHub) {
			if err := os.Rename(h.plane, h.plane+"-moved"); err != nil {
				t.Fatal(err)
			}
		},
		"gitdir file removed and directory kept": func(t *testing.T, h scratchHub) {
			if err := os.Remove(filepath.Join(h.plane, ".git")); err != nil {
				t.Fatal(err)
			}
		},
		"locked and removed": func(t *testing.T, h scratchHub) {
			h.bare.Git("worktree", "lock", h.plane)
			if err := os.RemoveAll(h.plane); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newScratchHub(t)
			writePolicy(t, h.plane, policyLocal)
			prepare(t, h)

			m, err := resolveFrom(t, h.unit)
			plane, planeErr := Plane(context.Background(), SysGit(), h.unit)

			if !errors.Is(err, ErrPlaneMissing) || m.Source != "" {
				t.Errorf("Resolve = %+v, %v; want ErrPlaneMissing and never github", m, err)
			}
			if !errors.Is(planeErr, ErrPlaneMissing) || plane != "" {
				t.Errorf("Plane = %q, %v; want ErrPlaneMissing", plane, planeErr)
			}
		})
	}

	t.Run("a removed detached worktree that declared local gives ErrNoPlane", func(t *testing.T) {
		t.Parallel()
		h := newScratchHub(t)
		h.bare.Git("-C", h.plane, "checkout", "-q", "--detach")
		writePolicy(t, h.plane, policyLocal)
		h.bare.Git("worktree", "lock", h.plane)
		if err := os.RemoveAll(h.plane); err != nil {
			t.Fatal(err)
		}

		m, err := resolveFrom(t, h.unit)

		if !errors.Is(err, ErrNoPlane) || m.Source != "" {
			t.Fatalf("got %+v, %v; want ErrNoPlane", m, err)
		}
	})
}

func TestResolveReadsThePlaneOnlyWhenNoDurableDeclarationResolvesGitHub(t *testing.T) {
	t.Parallel()

	removePlane := func(t *testing.T, h scratchHub) {
		t.Helper()
		if err := os.RemoveAll(h.plane); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("a hub declaration github with a removed plane resolves github", func(t *testing.T) {
		t.Parallel()
		h := newScratchHub(t)
		h.declare("github")
		removePlane(t, h)

		m, err := resolveFrom(t, h.unit)

		if err != nil || m.Source != "github" || m.Ref != "refs/remotes/origin/main" {
			t.Fatalf("got %+v, %v; want github with no plane read", m, err)
		}
	})

	t.Run("a committed declaration github with a removed plane resolves github", func(t *testing.T) {
		t.Parallel()
		h := newScratchHubCommitting(t, policyGitHub)
		removePlane(t, h)

		m, err := resolveFrom(t, h.unit)

		if err != nil || m.Source != "github" {
			t.Fatalf("got %+v, %v; want github with no plane read", m, err)
		}
	})

	t.Run("a hub declaration local with a removed plane is ErrPlaneMissing", func(t *testing.T) {
		t.Parallel()
		h := newScratchHub(t)
		h.declare("local")
		removePlane(t, h)

		m, err := resolveFrom(t, h.unit)

		if !errors.Is(err, ErrPlaneMissing) || m.Source != "" {
			t.Fatalf("got %+v, %v; want ErrPlaneMissing and never github", m, err)
		}
	})

	t.Run("no durable declaration with a removed plane is ErrPlaneMissing", func(t *testing.T) {
		t.Parallel()
		h := newScratchHub(t)
		removePlane(t, h)

		m, err := resolveFrom(t, h.unit)

		if !errors.Is(err, ErrPlaneMissing) || m.Source != "" {
			t.Fatalf("got %+v, %v; want ErrPlaneMissing and never github", m, err)
		}
	})

	t.Run("durable declarations that disagree with a removed plane stay a conflict", func(t *testing.T) {
		t.Parallel()
		h := newScratchHubCommitting(t, policyLocal)
		h.declare("github")
		removePlane(t, h)

		m, err := resolveFrom(t, h.unit)

		if !errors.Is(err, ErrMainSourceConflict) || m.Source != "" {
			t.Fatalf("got %+v, %v; want ErrMainSourceConflict", m, err)
		}
	})
}

func TestResolveKeepsTheHubDeclarationAcrossAPruneAndAReAdd(t *testing.T) {
	t.Parallel()

	t.Run("with the hub declaration", func(t *testing.T) {
		t.Parallel()
		h := newScratchHub(t)
		h.declare("local")
		writePolicy(t, h.plane, policyLocal)
		if err := os.RemoveAll(h.plane); err != nil {
			t.Fatal(err)
		}
		h.bare.Git("worktree", "prune")

		_, err := resolveFrom(t, h.unit)
		if !errors.Is(err, ErrNoPlane) {
			t.Fatalf("after a prune: err = %v; want ErrNoPlane", err)
		}

		h.bare.Git("worktree", "add", "-q", h.plane, "main")
		m, err := resolveFrom(t, h.unit)
		if err != nil || m.Source != "local" {
			t.Fatalf("after a re-add with a policy of no key: got %+v, %v; want local", m, err)
		}
	})

	t.Run("a removal with --force", func(t *testing.T) {
		t.Parallel()
		h := newScratchHub(t)
		h.declare("local")
		h.bare.Git("worktree", "remove", "--force", h.plane)

		_, err := resolveFrom(t, h.unit)

		if !errors.Is(err, ErrNoPlane) {
			t.Fatalf("err = %v; want ErrNoPlane", err)
		}
	})

	t.Run("without the hub declaration the verb is needed", func(t *testing.T) {
		t.Parallel()
		h := newScratchHub(t)
		writePolicy(t, h.plane, policyLocal)

		m, err := resolveFrom(t, h.unit)
		if !errors.Is(err, ErrMainSourceNotDurable) || m.Source != "" {
			t.Fatalf("before the prune: got %+v, %v; want ErrMainSourceNotDurable", m, err)
		}

		h.bare.Git("worktree", "remove", "--force", h.plane)
		h.bare.Git("worktree", "add", "-q", h.plane, "main")
		m, err = resolveFrom(t, h.unit)
		if err != nil || m.Source != "github" {
			t.Fatalf("after the re-add: got %+v, %v; want github, the reason for the verb", m, err)
		}
	})

	t.Run("the verb writes only the config of the common dir", func(t *testing.T) {
		t.Parallel()
		h := newScratchHub(t)

		if err := SetHubDeclaration(context.Background(), SysGit(), h.unit, "local"); err != nil {
			t.Fatal(err)
		}

		if got := h.hubValues(); got != "local" {
			t.Fatalf("hub values = %q; want local in the common dir", got)
		}
		if got := h.worktreeValues(); got != "" {
			t.Fatalf("worktree config holds %q; the verb must write only the config of the common dir", got)
		}
	})
}

func TestResolveFailsClosedWhenTheDeclarationsDisagreeOrDoNotRead(t *testing.T) {
	t.Parallel()

	failing := map[string]func(t *testing.T) (scratchHub, error){
		"hub local and plane github": func(t *testing.T) (scratchHub, error) {
			h := newScratchHub(t)
			h.declare("local")
			writePolicy(t, h.plane, policyGitHub)
			return h, ErrMainSourceConflict
		},
		"hub github and plane local": func(t *testing.T) (scratchHub, error) {
			h := newScratchHub(t)
			h.declare("github")
			writePolicy(t, h.plane, policyLocal)
			return h, ErrMainSourceConflict
		},
		"hub local and committed github": func(t *testing.T) (scratchHub, error) {
			h := newScratchHubCommitting(t, policyGitHub)
			h.declare("local")
			return h, ErrMainSourceConflict
		},
		"two hub values": func(t *testing.T) (scratchHub, error) {
			h := newScratchHub(t)
			h.declare("local")
			h.addHubValue("github")
			return h, ErrMainSourceConflict
		},
		"two equal hub values": func(t *testing.T) (scratchHub, error) {
			h := newScratchHub(t)
			h.declare("local")
			h.addHubValue("local")
			return h, ErrMainSourceConflict
		},
		"a hub value that is not a source": func(t *testing.T) (scratchHub, error) {
			h := newScratchHub(t)
			h.declare("origin")
			return h, nil
		},
		"a committed policy that does not parse": func(t *testing.T) (scratchHub, error) {
			return newScratchHubCommitting(t, `{"integration":`), nil
		},
	}
	for name, build := range failing {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h, want := build(t)

			m, err := resolveFrom(t, h.unit)

			if err == nil || m.Source != "" || (want != nil && !errors.Is(err, want)) {
				t.Fatalf("got %+v, %v; want an error (%v) and no source, never github", m, err, want)
			}
		})
	}

	t.Run("agreeing declarations give the source", func(t *testing.T) {
		t.Parallel()
		h := newScratchHubCommitting(t, policyLocal)
		h.declare("local")
		writePolicy(t, h.plane, policyLocal)

		m, err := resolveFrom(t, h.unit)

		if err != nil || m.Source != "local" {
			t.Fatalf("got %+v, %v; want local", m, err)
		}
	})

	t.Run("a worktree config beside the hub declaration does not decide", func(t *testing.T) {
		t.Parallel()
		h := newScratchHub(t)
		h.declare("local")
		h.bare.Git("config", "extensions.worktreeConfig", "true")
		h.bare.Git("-C", h.unit, "config", "--worktree", "evolve.mainSource", "github")

		m, err := resolveFrom(t, h.unit)

		if err != nil || m.Source != "local" {
			t.Fatalf("got %+v, %v; want local, because --local does not read the worktree config", m, err)
		}
	})

	t.Run("the verb refuses a value that is not github or local and writes nothing", func(t *testing.T) {
		t.Parallel()
		h := newScratchHub(t)

		err := SetHubDeclaration(context.Background(), SysGit(), h.unit, "origin")

		if err == nil || h.hubValues() != "" {
			t.Fatalf("err = %v, hub values %q; want a refusal that writes nothing", err, h.hubValues())
		}
	})
}
