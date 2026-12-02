package policy

import (
	"errors"
	"fmt"

	"github.com/mickeyyaya/evolve-loop/go/internal/config"
	"github.com/mickeyyaya/evolve-loop/go/internal/itemgate"
)

const (
	itemGateMinFiles = 1
	itemGateMaxFiles = 20
)

var (
	ErrItemGateCapRange           = errors.New("the cap is outside its range")
	ErrItemGateEnforceUnavailable = errors.New("enforce is not available before slice 3 of the item gate adds the send-back actor")
)

type ItemGateSpecPolicy struct {
	Stage config.GateStageSetting `json:"stage,omitempty"`
}

type ItemGateSizePolicy struct {
	Stage    config.GateStageSetting `json:"stage,omitempty"`
	MaxFiles *int                    `json:"max_files,omitempty"`
}

type ItemGatePolicy struct {
	Spec *ItemGateSpecPolicy `json:"spec,omitempty"`
	Size *ItemGateSizePolicy `json:"size,omitempty"`
}

type ItemGateConfig struct {
	SpecStage config.Stage
	SizeStage config.Stage
	MaxFiles  int
}

func (w *WorkflowPolicy) validateItemGate() error {
	if w == nil || w.ItemGate == nil {
		return nil
	}
	g := w.ItemGate
	if g.Spec != nil {
		if err := refuseEnforce("workflow.item_gate.spec.stage", g.Spec.Stage); err != nil {
			return err
		}
	}
	if g.Size == nil {
		return nil
	}
	if err := refuseEnforce("workflow.item_gate.size.stage", g.Size.Stage); err != nil {
		return err
	}
	if n := g.Size.MaxFiles; n != nil && (*n < itemGateMinFiles || *n > itemGateMaxFiles) {
		return fmt.Errorf("workflow.item_gate.size.max_files %d is outside %d to %d: %w", *n, itemGateMinFiles, itemGateMaxFiles, ErrItemGateCapRange)
	}
	return nil
}

func refuseEnforce(key string, stage config.GateStageSetting) error {
	if stage.Stage() == config.StageEnforce {
		return fmt.Errorf("%s: %w", key, ErrItemGateEnforceUnavailable)
	}
	return nil
}

func (p Policy) itemGateConfig() ItemGateConfig {
	c := ItemGateConfig{SpecStage: config.StageShadow, SizeStage: config.StageShadow, MaxFiles: itemgate.DefaultMaxFiles}
	if p.Workflow == nil || p.Workflow.ItemGate == nil {
		return c
	}
	g := p.Workflow.ItemGate
	if g.Spec != nil {
		c.SpecStage = stageOr(string(g.Spec.Stage), c.SpecStage)
	}
	if g.Size != nil {
		c.SizeStage = stageOr(string(g.Size.Stage), c.SizeStage)
		c.MaxFiles = valueOr(g.Size.MaxFiles, c.MaxFiles)
	}
	return c
}

func stageWord(s config.Stage) string {
	if s == config.StageOff {
		return stageWordOff
	}
	return s.String()
}

func stageOr(word string, fallback config.Stage) config.Stage {
	if set, ok := config.GateStage(word); ok {
		return set
	}
	return fallback
}
