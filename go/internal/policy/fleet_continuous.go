package policy

import (
	"errors"
	"fmt"
)

var ErrFleetContinuous = errors.New("fleet.orchestrator.continuous")

var ErrContinuousEnforceUnbuilt = fmt.Errorf("%w: stage \"enforce\" has no enforce branch yet: built in slice S4", ErrFleetContinuous)

type ContinuousStage string

const (
	ContinuousStageOff    ContinuousStage = "off"
	ContinuousStageShadow ContinuousStage = "shadow"
)

type FleetContinuousPolicy struct {
	Stage ContinuousStage `json:"stage,omitempty"`
}

func (c *FleetContinuousPolicy) validate() error {
	if c == nil {
		return nil
	}
	switch c.Stage {
	case "", ContinuousStageOff, ContinuousStageShadow:
		return nil
	case "enforce":
		return ErrContinuousEnforceUnbuilt
	}
	return fmt.Errorf("%w: stage %q is not \"off\" or \"shadow\"", ErrFleetContinuous, c.Stage)
}

func (c OrchestratorConfig) ContinuousStage() string {
	return orString(c.Continuous, string(ContinuousStageOff))
}

func (c *FleetContinuousPolicy) resolve() string {
	if c == nil {
		return ""
	}
	return string(c.Stage)
}
