package mainsource

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

const policyUnknownKey = `{"zz_future_block":{"x":1},"integration":{"main_source":"local"}}`

func TestTolerantSourceReadsOnlyTheMainSourceKey(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{"local", policyLocal, "local"},
		{"github", policyGitHub, "github"},
		{"empty object", policyEmpty, ""},
		{"no integration block", `{"fleet":{}}`, ""},
		{"a key the binary does not know beside it", policyUnknownKey, "local"},
		{"a key the binary does not know elsewhere", `{"future_block":{"x":1}}`, ""},
	}
	for _, tc := range cases {
		got, err := TolerantSource([]byte(tc.raw))

		if err != nil || got != tc.want {
			t.Errorf("%s: TolerantSource = %q, %v; want %q and no error", tc.name, got, err, tc.want)
		}
	}
}

func TestTolerantSourceRefusesAValueOrASyntaxItCannotUse(t *testing.T) {
	t.Parallel()
	for name, raw := range map[string]string{
		"an unknown source":      `{"integration":{"main_source":"svn"}}`,
		"a json syntax error":    `{"integration":`,
		"an integration string":  `{"integration":"local"}`,
		"a source that is a num": `{"integration":{"main_source":3}}`,
	} {
		got, err := TolerantSource([]byte(raw))

		if err == nil || got != "" {
			t.Errorf("%s: TolerantSource = %q, %v; want an error and no source", name, got, err)
		}
	}
}

func TestStrictSourceStillRefusesAKeyTheBinaryDoesNotKnow(t *testing.T) {
	t.Parallel()
	if _, err := strictSource([]byte(`{"future_block":{"x":1}}`)); err == nil {
		t.Fatal("the strict decoder accepted an unknown key; Resolve lost its validation")
	}
}

func TestDeclaredSourceAgreesWithResolveOnEachSourceDecision(t *testing.T) {
	cases := []struct {
		name  string
		build func(t *testing.T) string
	}{
		{"hub only", func(t *testing.T) string {
			hub := newScratchHub(t)
			hub.declare("local")
			return hub.plane
		}},
		{"committed only", func(t *testing.T) string {
			hub := newScratchHubCommitting(t, policyLocal)
			writePolicy(t, hub.plane, policyEmpty)
			return hub.plane
		}},
		{"plane only", func(t *testing.T) string {
			hub := newScratchHub(t)
			writePolicy(t, hub.plane, policyLocal)
			return hub.plane
		}},
		{"plane github only", func(t *testing.T) string {
			hub := newScratchHub(t)
			writePolicy(t, hub.plane, policyGitHub)
			return hub.plane
		}},
		{"conflict", func(t *testing.T) string {
			hub := newScratchHubCommitting(t, policyLocal)
			hub.declare("github")
			return hub.plane
		}},
		{"none", func(t *testing.T) string {
			return newScratchHub(t).plane
		}},
		{"unreadable", func(t *testing.T) string {
			hub := newScratchHub(t)
			policyPath := filepath.Join(hub.plane, ".evolve", "policy.json")
			if err := os.Remove(policyPath); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(policyPath, 0o755); err != nil {
				t.Fatal(err)
			}
			return hub.plane
		}},
	}
	sentinels := []error{ErrMainSourceConflict, ErrMainSourceNotDurable, ErrPlaneMissing, ErrNoPlane}
	for _, tc := range cases {
		root := tc.build(t)

		resolved, resolveErr := ResolveWith(context.Background(), SysGit(), root)
		declared, declaredErr := DeclaredSource(context.Background(), SysGit(), root)

		if (resolveErr == nil) != (declaredErr == nil) || resolved.Source != declared {
			t.Errorf("%s: Resolve = %q, %v; DeclaredSource = %q, %v; want the same decision", tc.name, resolved.Source, resolveErr, declared, declaredErr)
		}
		for _, sentinel := range sentinels {
			if errors.Is(resolveErr, sentinel) != errors.Is(declaredErr, sentinel) {
				t.Errorf("%s: Resolve err %v and DeclaredSource err %v disagree on %v", tc.name, resolveErr, declaredErr, sentinel)
			}
		}
	}
}

func TestDeclaredSourceDeclaresLocalOnlyInTheCommittedPolicy(t *testing.T) {
	hub := newScratchHubCommitting(t, policyLocal)
	writePolicy(t, hub.plane, policyEmpty)

	got, err := DeclaredSource(context.Background(), SysGit(), hub.plane)

	if err != nil || got != "local" {
		t.Fatalf("DeclaredSource = %q, %v; want local from the committed policy alone", got, err)
	}
}

func TestDeclaredSourceReadsAPlanePolicyHoldingAKeyTheBinaryDoesNotKnow(t *testing.T) {
	hub := newScratchHub(t)
	hub.declare("local")
	writePolicy(t, hub.plane, policyUnknownKey)

	got, err := DeclaredSource(context.Background(), SysGit(), hub.plane)

	if err != nil || got != "local" {
		t.Fatalf("DeclaredSource = %q, %v; want local with no strict parse", got, err)
	}
	if _, rerr := ResolveWith(context.Background(), SysGit(), hub.plane); rerr == nil {
		t.Fatal("Resolve parsed the unknown key without an error; the fixture does not probe the strict parse")
	}
}

func TestDeclaredSourceReportsAGitErrorAndAHubConflict(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		reply    fakeReply
		conflict bool
	}{
		{"git fails to run", fakeReply{err: errors.New("exec failed")}, false},
		{"git config exits 128", fakeReply{code: 128}, false},
		{"unknown value", fakeReply{out: "svn\n"}, false},
		{"two hub values", fakeReply{out: "local\ngithub\n"}, true},
	}
	for _, tc := range cases {
		root := t.TempDir()
		if err := osMkdirGit(root); err != nil {
			t.Fatal(err)
		}
		git := &fakeGit{replies: map[string]fakeReply{"config": tc.reply}}

		got, err := DeclaredSource(context.Background(), git.run, root)

		if err == nil || got != "" || errors.Is(err, ErrMainSourceConflict) != tc.conflict {
			t.Errorf("%s: DeclaredSource = %q, %v; want an error, no source, conflict=%v", tc.name, got, err, tc.conflict)
		}
	}
}

func TestDeclaredSourceWithoutAGitStoreReadsThePolicyOfTheRoot(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writePolicy(t, root, policyUnknownKey)

	got, err := DeclaredSource(context.Background(), (&fakeGit{}).run, root)

	if err != nil || got != "local" {
		t.Fatalf("DeclaredSource = %q, %v; want local from the policy file with no git call", got, err)
	}
}
