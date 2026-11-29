package stageevidence

import (
	"errors"
	"fmt"

	"github.com/mickeyyaya/evolve-loop/go/internal/gatecontract"
)

var (
	ErrNotReady                 = errors.New("stage verdict is not ready")
	ErrNoEnforceActor           = errors.New("stage entry has no enforce actor")
	ErrEnforceWithoutFlipRecord = errors.New("stage is enforce with no accepted flip record")
)

type NotReadyError struct {
	Key    string
	Reason NotReadyReason
	Code   string
}

func (e *NotReadyError) Error() string {
	return fmt.Sprintf("%v: %s reason %q code %q", ErrNotReady, e.Key, e.Reason, e.Code)
}

func (e *NotReadyError) Unwrap() error { return ErrNotReady }

type UnrecordedError struct {
	Keys []string
}

func (e *UnrecordedError) Error() string {
	return fmt.Sprintf("%v: %v", ErrEnforceWithoutFlipRecord, e.Keys)
}

func (e *UnrecordedError) Unwrap() error { return ErrEnforceWithoutFlipRecord }

func RequireEnforceActor(entry gatecontract.Entry) error {
	if entry.Shadow == nil || entry.Shadow.Enforce == nil {
		return fmt.Errorf("%w: %s", ErrNoEnforceActor, entry.Name)
	}
	return nil
}

func GateFlip(entry gatecontract.Entry, res Result) error {
	if err := RequireEnforceActor(entry); err != nil {
		return err
	}
	if !res.Ready {
		return &NotReadyError{Key: res.Key, Reason: res.NotReady, Code: res.Error}
	}
	return nil
}

func (r CheckResult) Err() error {
	switch {
	case r.Mode == ModeRefuse:
		return ErrGenesisRequired
	case r.Mode == ModeActive && len(r.Findings) > 0:
		keys := make([]string, 0, len(r.Findings))
		for _, f := range r.Findings {
			keys = append(keys, f.Key)
		}
		return &UnrecordedError{Keys: keys}
	}
	return nil
}

type FlipState string

const (
	StateVerified      FlipState = "verified"
	StateGrandfathered FlipState = "grandfathered"
	StateUnrecorded    FlipState = "unrecorded"
	StateFlipPending   FlipState = "flip pending"
	StateNotEnforced   FlipState = "not enforced"
)

func HasVerifiedFlip(key string, set FlipSet) bool {
	for i := len(set.Flips) - 1; i >= 0; i-- {
		if f := set.Flips[i]; f.Key == key {
			return f.Value == valueEnforce && f.Origin == OriginVerified
		}
	}
	return false
}

func StateOf(key, effective string, set FlipSet) FlipState {
	verified := HasVerifiedFlip(key, set)
	switch {
	case effective != valueEnforce && verified:
		return StateFlipPending
	case effective != valueEnforce:
		return StateNotEnforced
	case verified:
		return StateVerified
	case recorded(key, set):
		return StateGrandfathered
	}
	return StateUnrecorded
}
