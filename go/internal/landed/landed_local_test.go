package landed_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gitexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/landed"
)

func writeUnder(t *testing.T, dir, name, body string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func landOnLocalMain(hub gittest.LocalHub, name, body string) {
	hub.Bare.Git("-C", hub.Plane, "config", "user.name", "t")
	hub.Bare.Git("-C", hub.Plane, "config", "user.email", "t@example.com")
	writeFile := filepath.Join(hub.Plane, name)
	if err := os.WriteFile(writeFile, []byte(body), 0o644); err != nil {
		panic(err)
	}
	hub.Bare.Git("-C", hub.Plane, "add", name)
	hub.Bare.Git("-C", hub.Plane, "commit", "-q", "-m", "main moves on")
}

func TestChanges_AtLocalComparesWithTheLocalMainWithNoRemoteCommand(t *testing.T) {
	hub := gittest.NewLocalHub(t)
	base := hub.Bare.Git("-C", hub.Unit, "rev-parse", "HEAD")
	writeUnder(t, hub.Unit, "base.txt", "lane edit\n")
	landOnLocalMain(hub, "base.txt", "lane edit\n")
	guard := gittest.GuardRemote(t)
	t.Setenv("PATH", guard.Path())

	v, err := landed.Changes(context.Background(), gitexec.Default(hub.Unit), base)

	if err != nil || !v.Landed {
		t.Fatalf("Changes at local = %+v, %v; want landed, because refs/heads/main carries the same edit", v, err)
	}
	if calls := guard.Calls(); len(calls) != 0 {
		t.Fatalf("Changes ran remote commands %q", calls)
	}
}

func TestChanges_AtLocalReadsTheModeOfTheLocalMainNotOfHEAD(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		mainMode   os.FileMode
		wantLanded bool
	}{
		{name: "the local main carries the mode change", mainMode: 0o755, wantLanded: true},
		{name: "the local main lacks the mode change", mainMode: 0o644, wantLanded: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hub := gittest.NewLocalHub(t)
			base := hub.Bare.Git("-C", hub.Unit, "rev-parse", "HEAD")
			if err := os.Chmod(filepath.Join(hub.Unit, "base.txt"), 0o755); err != nil {
				t.Fatal(err)
			}
			hub.Bare.Git("-C", hub.Plane, "config", "user.name", "t")
			hub.Bare.Git("-C", hub.Plane, "config", "user.email", "t@example.com")
			if err := os.Chmod(filepath.Join(hub.Plane, "base.txt"), tc.mainMode); err != nil {
				t.Fatal(err)
			}
			writeUnder(t, hub.Plane, "other.txt", "main moves on\n")
			hub.Bare.Git("-C", hub.Plane, "add", "base.txt", "other.txt")
			hub.Bare.Git("-C", hub.Plane, "commit", "-q", "-m", "main moves on")

			v, err := landed.Changes(context.Background(), gitexec.Default(hub.Unit), base)

			if err != nil || v.Landed != tc.wantLanded {
				t.Fatalf("Changes = %+v, %v; want landed=%v from the mode of refs/heads/main, not of HEAD", v, err, tc.wantLanded)
			}
		})
	}
}

func TestChanges_AtLocalIsNotLandedWhenTheLocalMainLacksTheEdit(t *testing.T) {
	hub := gittest.NewLocalHub(t)
	base := hub.Bare.Git("-C", hub.Unit, "rev-parse", "HEAD")
	writeUnder(t, hub.Unit, "base.txt", "lane edit\n")

	v, err := landed.Changes(context.Background(), gitexec.Default(hub.Unit), base)

	if err != nil || v.Landed {
		t.Fatalf("Changes at local = %+v, %v; want not landed", v, err)
	}
}

func TestUntracked_AtLocalNamesTheLocalMainInTheReason(t *testing.T) {
	hub := gittest.NewLocalHub(t)
	writeUnder(t, hub.Unit, "same.txt", "same\n")
	writeUnder(t, hub.Unit, "new.txt", "new\n")
	landOnLocalMain(hub, "same.txt", "same\n")
	guard := gittest.GuardRemote(t)
	t.Setenv("PATH", guard.Path())
	git := gitexec.Default(hub.Unit)
	all, err := landed.ListUntracked(context.Background(), git)
	if err != nil {
		t.Fatal(err)
	}

	for name, want := range map[string]string{"same.txt": "", "new.txt": "untracked new.txt is not in main"} {
		var pick []landed.UntrackedFile
		for _, f := range all {
			if f.Name == name {
				pick = append(pick, f)
			}
		}
		v, err := landed.Untracked(context.Background(), git, pick)
		if err != nil || v.Landed != (want == "") || v.Reason != want {
			t.Errorf("%s: Untracked = %+v, %v; want landed=%v reason %q", name, v, err, want == "", want)
		}
	}
	if calls := guard.Calls(); len(calls) != 0 {
		t.Fatalf("Untracked ran remote commands %q", calls)
	}
}

func TestUntracked_RefusesASourceThatDoesNotResolve(t *testing.T) {
	hub := gittest.NewLocalHub(t)
	hub.Bare.Git("config", "--local", "--add", "evolve.mainSource", "github")
	writeUnder(t, hub.Unit, "new.txt", "new\n")
	git := gitexec.Default(hub.Unit)
	files, err := landed.ListUntracked(context.Background(), git)
	if err != nil {
		t.Fatal(err)
	}

	v, err := landed.Untracked(context.Background(), git, files)

	if err == nil || v.Landed {
		t.Fatalf("Untracked = %+v, %v; want the error of the resolver and never landed", v, err)
	}
}

func TestChanges_RefusesASourceThatDoesNotResolve(t *testing.T) {
	hub := gittest.NewLocalHub(t)
	hub.Bare.Git("config", "--local", "--add", "evolve.mainSource", "github")
	base := hub.Bare.Git("-C", hub.Unit, "rev-parse", "HEAD")
	writeUnder(t, hub.Unit, "base.txt", "lane edit\n")

	v, err := landed.Changes(context.Background(), gitexec.Default(hub.Unit), base)

	if err == nil || v.Landed {
		t.Fatalf("Changes = %+v, %v; want the error of the resolver and never landed", v, err)
	}
}
