package testhost

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

type StateT interface {
	Helper()
	Name() string
	Fatal(args ...any)
}

type isolation struct {
	goEnv     func() (modCache, goEnvFile string, err error)
	mkdirTemp func(dir, pattern string) (string, error)
	removeAll func(path string) error
}

var privateCache, privateHome string

var guardedKeys = []string{"GOCACHE", "HOME"}

func IsolateHostState() (restore func() error, err error) {
	return isolation{goEnv: goToolPaths, mkdirTemp: os.MkdirTemp, removeAll: os.RemoveAll}.isolate()
}

func (i isolation) isolate() (func() error, error) {
	modCache, goEnvFile, err := i.goEnv()
	if err != nil {
		return nil, fmt.Errorf("isolate host state: %w", err)
	}
	root, err := i.mkdirTemp("", "evhoststate")
	if err != nil {
		return nil, fmt.Errorf("isolate host state: %w", err)
	}
	cache, home := filepath.Join(root, "go-build"), filepath.Join(root, "home")
	set := map[string]string{"GOCACHE": cache, "HOME": home, "GOMODCACHE": modCache, "GOENV": goEnvFile}
	type backup struct {
		key, val string
		set      bool
	}
	var backups []backup
	for key := range set {
		val, ok := os.LookupEnv(key)
		backups = append(backups, backup{key, val, ok})
	}
	for key, val := range set {
		_ = os.Setenv(key, val)
	}
	privateCache, privateHome = cache, home
	return func() error {
		for _, b := range backups {
			if b.set {
				_ = os.Setenv(b.key, b.val)
			} else {
				_ = os.Unsetenv(b.key)
			}
		}
		privateCache, privateHome = "", ""
		if err := i.removeAll(root); err != nil {
			return fmt.Errorf("isolate host state restore: %w", err)
		}
		return nil
	}, nil
}

func goToolPaths() (string, string, error) {
	out, err := sysexec.Command(context.Background(), "go", "env", "GOMODCACHE", "GOENV").Output()
	if err != nil {
		return "", "", fmt.Errorf("go env: %w", err)
	}
	return parseGoEnv(string(out))
}

func parseGoEnv(out string) (string, string, error) {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 2 {
		return "", "", fmt.Errorf("go env printed %d line(s), want 2", len(lines))
	}
	return strings.TrimSpace(lines[0]), strings.TrimSpace(lines[1]), nil
}

func RequirePrivateHostState(t StateT) {
	t.Helper()
	private := map[string]string{"GOCACHE": privateCache, "HOME": privateHome}
	var leaks []string
	for _, key := range guardedKeys {
		if current := os.Getenv(key); private[key] == "" || current != private[key] {
			leaks = append(leaks, key+"="+current)
		}
	}
	if len(leaks) > 0 {
		t.Fatal(t.Name() + " runs on the host state: " + strings.Join(leaks, " ") + "; IsolateHostState in TestMain gives each test run a private GOCACHE and HOME")
	}
}
