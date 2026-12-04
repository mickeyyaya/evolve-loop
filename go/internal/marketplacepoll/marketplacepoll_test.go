package marketplacepoll

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/semvercheck"
)

func makeMarketplace(t *testing.T, version string) string {
	t.Helper()
	d := t.TempDir()
	if err := os.MkdirAll(filepath.Join(d, ".claude-plugin"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	body := fmt.Sprintf(`{"name":"evo","version":"%s"}`, version)
	if err := os.WriteFile(filepath.Join(d, ".claude-plugin", "plugin.json"),
		[]byte(body), 0o644); err != nil {
		t.Fatalf("write plugin.json: %v", err)
	}
	return d
}

func stubClock(start time.Time) (now func() time.Time, advance func(time.Duration)) {
	var t atomic.Int64
	t.Store(start.UnixNano())
	return func() time.Time {
			return time.Unix(0, t.Load())
		},
		func(d time.Duration) {
			t.Add(int64(d))
		}
}

func TestRun_MatchOnFirstPoll(t *testing.T) {
	m := makeMarketplace(t, "1.2.3")
	now, _ := stubClock(time.Now())
	var buf bytes.Buffer

	res, err := Run(Options{
		Target:         "1.2.3",
		MarketplaceDir: m,
		MaxWait:        5 * time.Second,
		PollInterval:   1 * time.Second,
		Now:            now,
		Sleep:          func(time.Duration) {},
		Pull:           func(string) error { return nil },
		Stderr:         &buf,
	})
	if err != nil {
		t.Fatalf("Run err = %v", err)
	}
	if !res.Converged {
		t.Error("want Converged=true")
	}
	if res.Attempts != 1 {
		t.Errorf("Attempts = %d, want 1", res.Attempts)
	}
	log := buf.String()
	if !strings.Contains(log, "converged to v1.2.3") {
		t.Errorf("log missing converged line: %s", log)
	}
	if !strings.Contains(log, "does not refresh installed_plugins.json") {
		t.Errorf("log missing non-refresh statement: %s", log)
	}
	if strings.Contains(strings.ToLower(log), "refreshed") || strings.Contains(log, "release.sh") {
		t.Errorf("log must not claim a refresh or name release.sh: %s", log)
	}
}

func TestRun_MatchAfterDelay(t *testing.T) {
	m := makeMarketplace(t, "0.9.0")
	now, advance := stubClock(time.Now())
	pullCalls := 0

	res, err := Run(Options{
		Target:         "1.2.3",
		MarketplaceDir: m,
		MaxWait:        10 * time.Second,
		PollInterval:   1 * time.Second,
		Now:            now,
		Sleep:          func(d time.Duration) { advance(d) },
		Pull: func(dir string) error {
			pullCalls++
			if pullCalls == 3 {
				body := []byte(`{"name":"evo","version":"1.2.3"}`)
				if err := os.WriteFile(filepath.Join(dir, ".claude-plugin", "plugin.json"),
					body, 0o644); err != nil {
					return err
				}
			}
			return nil
		},
	})
	if err != nil {
		t.Fatalf("Run err = %v", err)
	}
	if !res.Converged {
		t.Error("want Converged=true")
	}
	if res.Attempts != 3 {
		t.Errorf("Attempts = %d, want 3", res.Attempts)
	}
}

func TestRun_StaleVersionTimeout(t *testing.T) {
	m := makeMarketplace(t, "0.9.0")
	now, advance := stubClock(time.Now())

	res, err := Run(Options{
		Target:         "1.2.3",
		MarketplaceDir: m,
		MaxWait:        4 * time.Second,
		PollInterval:   1 * time.Second,
		Now:            now,
		Sleep:          func(d time.Duration) { advance(d) },
		Pull:           func(string) error { return nil },
	})
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("Run err = %v, want ErrTimeout", err)
	}
	if res.Converged {
		t.Error("want Converged=false")
	}
	if res.FinalVersion != "0.9.0" {
		t.Errorf("FinalVersion = %q, want 0.9.0", res.FinalVersion)
	}
}

func TestRun_MissingMarketplaceDir(t *testing.T) {
	now, _ := stubClock(time.Now())
	_, err := Run(Options{
		Target:         "1.0.0",
		MarketplaceDir: "/tmp/does-not-exist-mkpoll-test-xyz",
		MaxWait:        2 * time.Second,
		PollInterval:   1 * time.Second,
		Now:            now,
		Sleep:          func(time.Duration) {},
	})
	if !errors.Is(err, ErrRuntime) {
		t.Fatalf("Run err = %v, want ErrRuntime", err)
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Errorf("err = %v, want contains 'not found'", err)
	}
}

func TestRun_ProductionDefaults_NoFalseRefreshClaim(t *testing.T) {
	m := makeMarketplace(t, "1.2.3")
	var buf bytes.Buffer

	res, err := Run(Options{
		Target:         "1.2.3",
		MarketplaceDir: m,
		MaxWait:        5 * time.Second,
		PollInterval:   1 * time.Second,
		Stderr:         &buf,
	})
	if err != nil {
		t.Fatalf("Run err = %v", err)
	}
	if !res.Converged {
		t.Error("want Converged=true")
	}
	log := buf.String()
	if !strings.Contains(log, "does not refresh installed_plugins.json") {
		t.Errorf("log missing non-refresh line: %s", log)
	}
	if strings.Contains(strings.ToLower(log), "refreshed") || strings.Contains(log, "release.sh") {
		t.Errorf("log claims a refresh or names release.sh: %s", log)
	}
}

func TestRun_MissingPluginJSON(t *testing.T) {
	d := t.TempDir()
	if err := os.MkdirAll(filepath.Join(d, ".claude-plugin"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	now, _ := stubClock(time.Now())
	_, err := Run(Options{
		Target:         "1.0.0",
		MarketplaceDir: d,
		MaxWait:        2 * time.Second,
		PollInterval:   1 * time.Second,
		Now:            now,
		Sleep:          func(time.Duration) {},
	})
	if !errors.Is(err, ErrRuntime) {
		t.Fatalf("Run err = %v, want ErrRuntime", err)
	}
}

func TestRun_DryRun(t *testing.T) {
	m := makeMarketplace(t, "0.9.0")
	pullCalls := 0
	var buf bytes.Buffer

	res, err := Run(Options{
		Target:         "1.2.3",
		MarketplaceDir: m,
		MaxWait:        60 * time.Second,
		PollInterval:   1 * time.Second,
		DryRun:         true,
		Pull:           func(string) error { pullCalls++; return nil },
		Stderr:         &buf,
	})
	if err != nil {
		t.Fatalf("Run err = %v", err)
	}
	if res.Attempts != 0 {
		t.Errorf("Attempts = %d, want 0 (no polling in dry-run)", res.Attempts)
	}
	if pullCalls != 0 {
		t.Errorf("Pull calls = %d, want 0", pullCalls)
	}
	log := buf.String()
	if !strings.Contains(log, "DRY-RUN") {
		t.Errorf("log missing DRY-RUN: %s", log)
	}
	if !strings.Contains(log, "does not refresh installed_plugins.json") {
		t.Errorf("log missing non-refresh statement: %s", log)
	}
	if strings.Contains(log, "release.sh") {
		t.Errorf("dry-run log must not name release.sh: %s", log)
	}
}

func TestRun_InvalidSemver(t *testing.T) {
	now, _ := stubClock(time.Now())
	_, err := Run(Options{
		Target:         "garbage",
		MarketplaceDir: t.TempDir(),
		MaxWait:        2 * time.Second,
		PollInterval:   1 * time.Second,
		Now:            now,
	})
	if !errors.Is(err, ErrRuntime) {
		t.Fatalf("Run err = %v, want ErrRuntime", err)
	}
}

func TestRun_ZeroMaxWait(t *testing.T) {
	_, err := Run(Options{
		Target:         "1.0.0",
		MarketplaceDir: t.TempDir(),
		MaxWait:        0,
		PollInterval:   1 * time.Second,
	})
	if !errors.Is(err, ErrRuntime) {
		t.Fatalf("Run err = %v, want ErrRuntime", err)
	}
}

func TestRun_ZeroPollInterval(t *testing.T) {
	_, err := Run(Options{
		Target:         "1.0.0",
		MarketplaceDir: t.TempDir(),
		MaxWait:        1 * time.Second,
		PollInterval:   0,
	})
	if !errors.Is(err, ErrRuntime) {
		t.Fatalf("Run err = %v, want ErrRuntime", err)
	}
}

func TestIsSemver(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"1.2.3", true},
		{"11.7.2", true},
		{"0.0.0", true},
		{"v1.2.3", false},
		{"1.2", false},
		{"1.2.3.4", false},
		{"1.2.3-alpha", false},
		{"", false},
		{"garbage", false},
	}
	for _, tc := range cases {
		if got := semvercheck.IsSemver(tc.in); got != tc.want {
			t.Errorf("IsSemver(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestParseVersionField(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"basic", `{"version":"1.2.3"}`, "1.2.3"},
		{"with spaces", `{"version"  :  "9.9.9"}`, "9.9.9"},
		{"first match", `{"version":"1.0.0","other":"2.0.0"}`, "1.0.0"},
		{"no field", `{"name":"foo"}`, ""},
		{"empty", "", ""},
		{"malformed", `version: 1.2.3`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseVersionField(tc.in); got != tc.want {
				t.Errorf("parseVersionField(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestReadMarketplaceVersion(t *testing.T) {
	d := makeMarketplace(t, "5.5.5")
	v, err := ReadMarketplaceVersion(d)
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if v != "5.5.5" {
		t.Errorf("version = %q, want 5.5.5", v)
	}
}

func TestReadMarketplaceVersion_MissingFile(t *testing.T) {
	d := t.TempDir()
	_, err := ReadMarketplaceVersion(d)
	if err == nil {
		t.Error("want err, got nil")
	}
}

func TestDefaultPull_NonGitDir(t *testing.T) {
	d := t.TempDir()
	if err := DefaultPull(d); err != nil {
		t.Errorf("DefaultPull on non-git dir err = %v, want nil", err)
	}
}

func TestDefaultPull_GitDirPresent_ExecutesGit_ErrorsSwallowed(t *testing.T) {
	d := t.TempDir()
	if err := os.Mkdir(filepath.Join(d, ".git"), 0o755); err != nil {
		t.Fatalf("mkdir .git: %v", err)
	}
	if err := DefaultPull(d); err != nil {
		t.Errorf("DefaultPull with .git dir = %v, want nil (errors must be swallowed)", err)
	}
}
