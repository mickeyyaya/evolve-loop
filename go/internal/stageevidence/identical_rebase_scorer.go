package stageevidence

import "github.com/mickeyyaya/evolve-loop/go/internal/treeidentity"

type identicalRebaseScorer struct{}

func (identicalRebaseScorer) Name() string {
	return "identical-rebase"
}

func (identicalRebaseScorer) Classify(rec Record, _ Outcome) Class {
	switch treeidentity.Classify(rec.Fields) {
	case treeidentity.ClassEscape:
		return ClassEscape
	case treeidentity.ClassConflict:
		return ClassConflict
	case treeidentity.ClassFalseStop:
		return ClassFalseStop
	}
	return ClassNone
}
