package research

import (
	"errors"
	"fmt"
	"io"
	"time"
)

type RankerStage string

const (
	StageCurrent RankerStage = "current"
	StageShadow  RankerStage = "shadow"
)

const fusionPool = 20

var (
	ErrUnknownStage = errors.New("research: unknown ranker stage")
	ErrNoShadowPath = errors.New("research: shadow stage needs a shadow path")
	ErrNoGraph      = errors.New("research: shadow stage needs a graph")
)

type KBConfig struct {
	Roots      []string
	RecallK    int
	Stage      RankerStage
	ShadowPath string
	Graph      NeighborSource
	Now        func() time.Time
	Warn       io.Writer
}

func NewCandidateKB(cfg KBConfig) (KB, error) {
	if cfg.Graph == nil {
		return nil, ErrNoGraph
	}
	pool := max(fusionPool, cfg.RecallK)
	recall := cfg.RecallK
	if recall <= 0 {
		recall = maxResults
	}
	return newFusedKB(recall, RRFDefaultK, []KB{
		NewBM25KB(cfg.Roots, pool),
		newGraphKB(cfg.Graph, NewFileKBWithRecall(cfg.Roots, pool), pool),
	}), nil
}

func NewKB(cfg KBConfig) (KB, error) {
	current := NewFileKBWithRecall(cfg.Roots, cfg.RecallK)
	switch cfg.Stage {
	case "", StageCurrent:
		return current, nil
	case StageShadow:
		return newShadowStage(cfg, current)
	default:
		return nil, fmt.Errorf("%w: %q", ErrUnknownStage, string(cfg.Stage))
	}
}

func newShadowStage(cfg KBConfig, current *FileKB) (KB, error) {
	if cfg.ShadowPath == "" {
		return nil, ErrNoShadowPath
	}
	candidate, err := NewCandidateKB(cfg)
	if err != nil {
		return nil, err
	}
	sink := ShadowSink(NewNDJSONShadowSink(cfg.ShadowPath))
	if cfg.Warn != nil {
		sink = warnSink{inner: sink, warn: cfg.Warn}
	}
	return NewShadowKB(current, candidate, sink, cfg.Now)
}
