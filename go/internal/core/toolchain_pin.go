package core

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/ciparity"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

type ToolchainReader func(ctx context.Context, dir string, env []string) (string, error)

type ToolchainAdmission struct {
	Version string
	Env     []string
}

type ToolchainChangedError struct {
	Recorded string
	Current  string
}

func (e *ToolchainChangedError) Error() string {
	return fmt.Sprintf("the Go toolchain changed during the wave: recorded %q, current %q", e.Recorded, e.Current)
}

type ToolchainMissingError struct {
	Recorded string
	Err      error
}

func (e *ToolchainMissingError) Error() string {
	return fmt.Sprintf("the recorded Go toolchain %q cannot run: %v", e.Recorded, e.Err)
}

func (e *ToolchainMissingError) Unwrap() error { return e.Err }

func ToolchainRefusal(err error) (ciparity.GateOutcome, bool) {
	var changed *ToolchainChangedError
	var missing *ToolchainMissingError
	if !errors.As(err, &changed) && !errors.As(err, &missing) {
		return ciparity.GateOutcome{}, false
	}
	return ciparity.GateOutcome{Status: "fail", Cause: ciparity.CauseEnv, Tail: "ENV: " + err.Error()}, true
}

func GoVersionReader(ctx context.Context, dir string, env []string) (string, error) {
	cmd := sysexec.Command(ctx, "go", "version")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("go version: %w: %s", err, strings.TrimSpace(out.String()))
	}
	return strings.TrimSpace(out.String()), nil
}

type ToolchainPin struct {
	recorded string
	read     ToolchainReader
}

func NewToolchainPin(ctx context.Context, read ToolchainReader, dir string) (*ToolchainPin, error) {
	version, err := read(ctx, dir, nil)
	if err != nil {
		return nil, err
	}
	return &ToolchainPin{recorded: version, read: read}, nil
}

func (p *ToolchainPin) Recorded() string { return p.recorded }

func (p *ToolchainPin) Admit(ctx context.Context, dir string, pinned bool) (ToolchainAdmission, error) {
	if ctx.Err() != nil {
		return ToolchainAdmission{Version: p.recorded}, nil
	}
	if pinned {
		return p.admitPinned(ctx, dir)
	}
	current, err := p.read(ctx, dir, nil)
	if err != nil {
		return ToolchainAdmission{}, &ToolchainChangedError{Recorded: p.recorded, Current: fmt.Sprintf("unreadable (%v)", err)}
	}
	if current != p.recorded {
		return ToolchainAdmission{}, &ToolchainChangedError{Recorded: p.recorded, Current: current}
	}
	return ToolchainAdmission{Version: p.recorded}, nil
}

func (p *ToolchainPin) admitPinned(ctx context.Context, dir string) (ToolchainAdmission, error) {
	fields := strings.Fields(p.recorded)
	if len(fields) < 3 {
		return ToolchainAdmission{}, &ToolchainMissingError{Recorded: p.recorded, Err: errors.New("the recorded version names no toolchain")}
	}
	env := []string{"GOTOOLCHAIN=" + fields[2]}
	if _, err := p.read(ctx, dir, env); err != nil {
		return ToolchainAdmission{}, &ToolchainMissingError{Recorded: p.recorded, Err: err}
	}
	return ToolchainAdmission{Version: p.recorded, Env: env}, nil
}
