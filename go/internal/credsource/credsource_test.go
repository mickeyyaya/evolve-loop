package credsource_test

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/credsource"
	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
)

type call struct {
	name string
	args []string
}

type scriptedRunner struct {
	out   string
	err   error
	calls []call
}

func TestCredentialSource_ATimedOutLookupKeepsItsCause(t *testing.T) {
	t.Parallel()
	r := &scriptedRunner{err: context.DeadlineExceeded}
	src, err := credsource.ForOS("darwin", r.run, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = src.Env(context.Background())
	if !errors.Is(err, credsource.ErrItemMissing) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Env error = %v, want the missing-item sentinel and the deadline cause", err)
	}
}

func (s *scriptedRunner) run(_ context.Context, name string, args ...string) ([]byte, error) {
	s.calls = append(s.calls, call{name, args})
	return []byte(s.out), s.err
}

func failingFile(string) ([]byte, fs.FileMode, error) { return nil, 0, fs.ErrNotExist }

func fileOf(data string, mode fs.FileMode) credsource.FileReader {
	return func(string) ([]byte, fs.FileMode, error) { return []byte(data), mode, nil }
}

func TestCredentialSource_TheMacOSKeychainAnswersWithTheTokenOrAnExplicitError(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		out     string
		err     error
		want    []string
		wantErr error
	}{
		{"token", "ghp_abc\n", nil, []string{"GH_TOKEN=ghp_abc"}, nil},
		{"missing item", "", errors.New("exit status 44"), nil, credsource.ErrItemMissing},
		{"empty item", " \n", nil, nil, credsource.ErrItemMissing},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := &scriptedRunner{out: c.out, err: c.err}
			src := credsource.Keychain{Run: r.run, Service: "evolve-gh"}
			got, err := src.Env(context.Background())
			if !errors.Is(err, c.wantErr) || !slices.Equal(got, c.want) {
				t.Fatalf("Env = %v, %v; want %v, %v", got, err, c.want, c.wantErr)
			}
			wantArgs := []string{"find-generic-password", "-s", "evolve-gh", "-w"}
			if r.calls[0].name != "security" || !slices.Equal(r.calls[0].args, wantArgs) {
				t.Fatalf("call = %v, want security %v", r.calls[0], wantArgs)
			}
			if src.Name() != "keychain" {
				t.Fatalf("Name = %q", src.Name())
			}
		})
	}
}

func TestCredentialSource_TheLinuxSourceReadsLibSecretThenAFileOnlyThePipelineReads(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		out     string
		runErr  error
		file    credsource.FileReader
		want    []string
		wantErr error
	}{
		{"libsecret answers", "tok\n", nil, failingFile, []string{"GH_TOKEN=tok"}, nil},
		{"file answers when the tool is absent", "", errors.New("not found"), fileOf("filetok\n", 0o600), []string{"GH_TOKEN=filetok"}, nil},
		{"file with open mode is refused", "", errors.New("not found"), fileOf("x", 0o644), nil, credsource.ErrFileMode},
		{"file with group mode is refused", "", errors.New("not found"), fileOf("x", 0o640), nil, credsource.ErrFileMode},
		{"file with group write mode is refused", "", errors.New("not found"), fileOf("x", 0o620), nil, credsource.ErrFileMode},
		{"no tool and no reader", "", errors.New("not found"), nil, nil, credsource.ErrItemMissing},
		{"no tool and no file", "", errors.New("not found"), failingFile, nil, credsource.ErrItemMissing},
		{"empty file", "", errors.New("not found"), fileOf("\n", 0o600), nil, credsource.ErrItemMissing},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := &scriptedRunner{out: c.out, err: c.runErr}
			src := credsource.LibSecret{Run: r.run, Service: "evolve-gh", Path: "/p/token", Read: c.file}
			got, err := src.Env(context.Background())
			if !errors.Is(err, c.wantErr) || !slices.Equal(got, c.want) {
				t.Fatalf("Env = %v, %v; want %v, %v", got, err, c.want, c.wantErr)
			}
			if r.calls[0].name != "secret-tool" || !slices.Equal(r.calls[0].args, []string{"lookup", "service", "evolve-gh"}) {
				t.Fatalf("call = %v", r.calls[0])
			}
			if src.Name() != "libsecret" {
				t.Fatalf("Name = %q", src.Name())
			}
		})
	}
}

func TestCredentialSource_TheLinuxSourceKeepsBothCausesWhenNothingAnswers(t *testing.T) {
	t.Parallel()
	readErr := errors.New("keyring file unreadable")
	read := func(string) ([]byte, fs.FileMode, error) { return nil, 0, readErr }
	r := &scriptedRunner{err: context.DeadlineExceeded}
	src := credsource.LibSecret{Run: r.run, Service: "evolve-gh", Path: "/p/token", Read: read}
	_, err := src.Env(context.Background())
	if !errors.Is(err, credsource.ErrItemMissing) || !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, readErr) {
		t.Fatalf("Env error = %v, want ErrItemMissing, the lookup cause and the read cause", err)
	}
}

func TestCredentialSource_TheLinuxSourceWithNoFileReaderKeepsTheLookupCause(t *testing.T) {
	t.Parallel()
	r := &scriptedRunner{err: context.DeadlineExceeded}
	src := credsource.LibSecret{Run: r.run, Service: "evolve-gh", Path: "/p/token"}
	_, err := src.Env(context.Background())
	if !errors.Is(err, credsource.ErrItemMissing) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Env error = %v, want ErrItemMissing and the lookup cause", err)
	}
}

func TestCredentialSource_TheWindowsCredentialManagerAnswersWithTheTokenOrAnExplicitError(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		out     string
		err     error
		want    []string
		wantErr error
	}{
		{"token", "wintok\r\n", nil, []string{"GH_TOKEN=wintok"}, nil},
		{"missing item", "", errors.New("exit status 1"), nil, credsource.ErrItemMissing},
		{"empty item", "", nil, nil, credsource.ErrItemMissing},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := &scriptedRunner{out: c.out, err: c.err}
			src := credsource.CredentialManager{Run: r.run, Target: "evolve-gh"}
			got, err := src.Env(context.Background())
			if !errors.Is(err, c.wantErr) || !slices.Equal(got, c.want) {
				t.Fatalf("Env = %v, %v; want %v, %v", got, err, c.want, c.wantErr)
			}
			if r.calls[0].name != "powershell" || !strings.Contains(strings.Join(r.calls[0].args, " "), "evolve-gh") {
				t.Fatalf("call = %v", r.calls[0])
			}
			if src.Name() != "credential-manager" {
				t.Fatalf("Name = %q", src.Name())
			}
		})
	}
}

func TestForOS_PicksOneSourcePerPlatformAndRefusesTheRest(t *testing.T) {
	t.Parallel()
	want := map[string]string{"darwin": "keychain", "linux": "libsecret", "windows": "credential-manager"}
	for goos, name := range want {
		src, err := credsource.ForOS(goos, (&scriptedRunner{}).run, failingFile)
		if err != nil || src.Name() != name {
			t.Errorf("ForOS(%s) = %v, %v; want %s", goos, src, err, name)
		}
	}
	if _, err := credsource.ForOS("plan9", (&scriptedRunner{}).run, failingFile); !errors.Is(err, credsource.ErrUnsupportedOS) {
		t.Fatalf("ForOS(plan9) error = %v, want ErrUnsupportedOS", err)
	}
}

func TestForOS_ReadsTheOperatorItemNameAndTheHomeFilePath(t *testing.T) {
	t.Parallel()
	for _, goos := range []string{"darwin", "linux", "windows"} {
		r := &scriptedRunner{err: errors.New("down")}
		var path string
		read := func(p string) ([]byte, fs.FileMode, error) { path = p; return nil, 0, fs.ErrNotExist }
		src, err := credsource.ForOS(goos, r.run, read)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := src.Env(context.Background()); !errors.Is(err, credsource.ErrItemMissing) {
			t.Fatalf("%s: Env error = %v", goos, err)
		}
		if got := strings.Join(r.calls[0].args, " "); !strings.Contains(got, "evolve-gh") {
			t.Errorf("%s: runner args %q do not name the item evolve-gh", goos, got)
		}
		if goos == "linux" && path != ".config/evolve/gh-token" {
			t.Errorf("linux: fallback path = %q", path)
		}
	}
}

func TestCredentialManager_DoublesASingleQuoteInTheTarget(t *testing.T) {
	t.Parallel()
	r := &scriptedRunner{out: "tok"}
	if _, err := (credsource.CredentialManager{Run: r.run, Target: "a'b"}).Env(context.Background()); err != nil {
		t.Fatal(err)
	}
	if script := strings.Join(r.calls[0].args, " "); !strings.Contains(script, "'a''b'") {
		t.Fatalf("script %q does not double the quote", script)
	}
}

func TestObserve_ReportsWhichSourceAnsweredAndItsError(t *testing.T) {
	t.Parallel()
	type report struct {
		name string
		err  error
	}
	var got []report
	sink := func(name string, err error) { got = append(got, report{name, err}) }
	ok := &scriptedRunner{out: "secret-token"}
	credsource.Observe(context.Background(), credsource.Keychain{Run: ok.run, Service: "s"}, sink)
	bad := &scriptedRunner{err: errors.New("boom")}
	credsource.Observe(context.Background(), credsource.Keychain{Run: bad.run, Service: "s"}, sink)
	if len(got) != 2 || got[0].name != "keychain" || got[0].err != nil || !errors.Is(got[1].err, credsource.ErrItemMissing) {
		t.Fatalf("reports = %+v", got)
	}
}

func TestCredentialSource_ACellEnvironmentHasNoSourceVariable(t *testing.T) {
	t.Parallel()
	r := &scriptedRunner{out: "tok"}
	sourceEnv, err := credsource.Keychain{Run: r.run, Service: "s"}.Env(context.Background())
	if err != nil || len(sourceEnv) == 0 {
		t.Fatalf("source env = %v, %v", sourceEnv, err)
	}
	cell := ipcenv.CredentialIsolation("/ws/gh", "/ws/gitconfig")
	cellKeys := map[string]bool{}
	for _, kv := range cell.Env() {
		cellKeys[strings.SplitN(kv, "=", 2)[0]] = true
	}
	for _, kv := range sourceEnv {
		key := strings.SplitN(kv, "=", 2)[0]
		if cellKeys[key] {
			t.Errorf("the cell environment sets %s, which the credential source sets", key)
		}
		if !slices.Contains(cell.Unset, key) {
			t.Errorf("the cell environment does not unset %s, which the credential source sets", key)
		}
	}
}
