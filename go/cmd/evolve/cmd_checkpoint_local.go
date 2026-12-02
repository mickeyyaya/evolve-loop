package main

import (
	"errors"

	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

var errCheckpointPushAtLocal = errors.New("refused: the main source is local, so a checkpoint stays in the hub until an official release")

func refuseCheckpointPush(projectRoot string) error {
	source, err := mainSourceOf(projectRoot)
	if err != nil {
		return err
	}
	if source == policy.MainSourceLocal {
		return errCheckpointPushAtLocal
	}
	return nil
}
