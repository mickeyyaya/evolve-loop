package policy

import (
	"errors"
	"fmt"
)

var ErrNegativePrebuildBrake = errors.New("prebuild brake value must not be negative")

const (
	defaultPrebuildBrakeItems        = 3
	defaultPrebuildBrakeWindowCycles = 15
)

type PrebuildBrakeConfig struct {
	Items        int
	WindowCycles int
}

func DefaultPrebuildBrakeConfig() PrebuildBrakeConfig {
	return PrebuildBrakeConfig{
		Items:        defaultPrebuildBrakeItems,
		WindowCycles: defaultPrebuildBrakeWindowCycles,
	}
}

func (p Policy) PrebuildBrakeConfig() PrebuildBrakeConfig {
	cfg := DefaultPrebuildBrakeConfig()
	if p.PrebuildBrakeItems > 0 {
		cfg.Items = p.PrebuildBrakeItems
	}
	if p.PrebuildBrakeWindowCycles > 0 {
		cfg.WindowCycles = p.PrebuildBrakeWindowCycles
	}
	return cfg
}

func (p Policy) validatePrebuildBrake() error {
	if p.PrebuildBrakeItems < 0 {
		return fmt.Errorf("%w: prebuild_brake_items %d", ErrNegativePrebuildBrake, p.PrebuildBrakeItems)
	}
	if p.PrebuildBrakeWindowCycles < 0 {
		return fmt.Errorf("%w: prebuild_brake_window_cycles %d", ErrNegativePrebuildBrake, p.PrebuildBrakeWindowCycles)
	}
	return nil
}
