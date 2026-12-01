package credsource

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

const (
	defaultService  = "evolve-gh"
	defaultFilePath = ".config/evolve/gh-token"
)

type Keychain struct {
	Run     Runner
	Service string
}

func (Keychain) Name() string { return "keychain" }

func (k Keychain) Env(ctx context.Context) ([]string, error) {
	return lookup(ctx, k.Run, "security", "find-generic-password", "-s", k.Service, "-w")
}

type LibSecret struct {
	Run     Runner
	Service string
	Path    string
	Read    FileReader
}

func (LibSecret) Name() string { return "libsecret" }

func (l LibSecret) Env(ctx context.Context) ([]string, error) {
	env, lookupErr := lookup(ctx, l.Run, "secret-tool", "lookup", "service", l.Service)
	if lookupErr == nil {
		return env, nil
	}
	if l.Read == nil {
		return nil, fmt.Errorf("%w: no file reader: %w", ErrItemMissing, lookupErr)
	}
	data, mode, err := l.Read(l.Path)
	if err != nil {
		return nil, fmt.Errorf("%w: no readable file: %w", errors.Join(ErrItemMissing, lookupErr), err)
	}
	if mode&privateFileMask != 0 {
		return nil, fmt.Errorf("%w: mode %#o", ErrFileMode, mode)
	}
	return tokenEnv(data)
}

type CredentialManager struct {
	Run    Runner
	Target string
}

func (CredentialManager) Name() string { return "credential-manager" }

func (c CredentialManager) Env(ctx context.Context) ([]string, error) {
	script := fmt.Sprintf("(Get-StoredCredential -Target '%s').GetNetworkCredential().Password", strings.ReplaceAll(c.Target, "'", "''"))
	return lookup(ctx, c.Run, "powershell", "-NoProfile", "-Command", script)
}
