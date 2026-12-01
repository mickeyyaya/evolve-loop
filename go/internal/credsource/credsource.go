// Package credsource gives the pipeline its own git and gh credential, never a cell.
package credsource

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"
)

const (
	EnvToken = "GH_TOKEN"

	osDarwin  = "darwin"
	osLinux   = "linux"
	osWindows = "windows"

	privateFileMask fs.FileMode = 0o077
)

var (
	ErrItemMissing   = errors.New("credsource: the credential item is missing or empty")
	ErrFileMode      = errors.New("credsource: the credential file is readable by others")
	ErrUnsupportedOS = errors.New("credsource: no credential source for this operating system")
)

type Source interface {
	Name() string
	Env(ctx context.Context) ([]string, error)
}

type Runner func(ctx context.Context, name string, args ...string) ([]byte, error)

type FileReader func(path string) ([]byte, fs.FileMode, error)

func ForOS(goos string, run Runner, read FileReader) (Source, error) {
	switch goos {
	case osDarwin:
		return Keychain{Run: run, Service: defaultService}, nil
	case osLinux:
		return LibSecret{Run: run, Service: defaultService, Path: defaultFilePath, Read: read}, nil
	case osWindows:
		return CredentialManager{Run: run, Target: defaultService}, nil
	}
	return nil, fmt.Errorf("%w: %s", ErrUnsupportedOS, goos)
}

func Observe(ctx context.Context, src Source, report func(name string, err error)) {
	_, err := src.Env(ctx)
	report(src.Name(), err)
}

func tokenEnv(out []byte) ([]string, error) {
	token := strings.TrimSpace(string(out))
	if token == "" {
		return nil, ErrItemMissing
	}
	return []string{EnvToken + "=" + token}, nil
}

func lookup(ctx context.Context, run Runner, name string, args ...string) ([]string, error) {
	out, err := run(ctx, name, args...)
	if err != nil {
		return nil, fmt.Errorf("%w: %s did not answer: %w", ErrItemMissing, name, err)
	}
	return tokenEnv(out)
}
