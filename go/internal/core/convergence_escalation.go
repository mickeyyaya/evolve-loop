package core

import (
	"fmt"
	"strconv"

	"github.com/mickeyyaya/evolve-loop/go/internal/convergence"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const (
	CodeConvergenceRedesign   signalcenter.Code = "CONVERGENCE_REDESIGN"
	CodeConvergenceToOperator signalcenter.Code = "CONVERGENCE_TO_OPERATOR"

	convergenceBlockLimit    = 3
	redesignSignalNextStep   = "Console: write a design card for the subject and run the architecture review before any new code (ADR-0126 decision 15)"
	toOperatorSignalNextStep = "Operator: decide the subject; no second automatic redesign runs (ADR-0126 decision 15)"
)

func init() {
	signalcenter.RegisterCode(signalcenter.ModuleConvergence, CodeConvergenceRedesign, "the convergence policy chose Redesign for a subject past the block limit of 3 with no prior redesign. fields.entry is audit-repair, code-review, or console-lane, fields.stage is shadow or enforce, fields.subject names the item, and fields.blocks gives the count")
	signalcenter.RegisterCode(signalcenter.ModuleConvergence, CodeConvergenceToOperator, "the convergence policy chose ToOperator for a subject past the block limit of 3 after 1 redesign. fields.entry is audit-repair, code-review, or console-lane, fields.stage is shadow or enforce, fields.subject names the item, and fields.blocks gives the count")
}

func ConvergenceEscalationSignal(action convergence.Action, operation, subject string, blocks, redesigns, round int, evidenceSource, impact string) (signalcenter.Code, signalcenter.SixParts, bool) {
	var code signalcenter.Code
	var cause, nextStep string
	switch action {
	case convergence.ActionRedesign:
		code = CodeConvergenceRedesign
		cause = fmt.Sprintf("the subject has %d blocks, past the limit of %d, and the findings of round %d are still open at the blocking bar", blocks, convergenceBlockLimit, round)
		nextStep = redesignSignalNextStep
	case convergence.ActionToOperator:
		code = CodeConvergenceToOperator
		cause = fmt.Sprintf("the subject has %d blocks after %s, past the limit of %d again, and the findings of round %d are still open at the blocking bar", blocks, redesignCountLabel(redesigns), convergenceBlockLimit, round)
		nextStep = toOperatorSignalNextStep
	default:
		return "", signalcenter.SixParts{}, false
	}
	return code, signalcenter.SixParts{
		Operation: operation,
		Item:      "subject " + subject + ", " + strconv.Itoa(blocks) + " blocks",
		Cause:     cause,
		Evidence:  evidenceSource + " and blockCounts[" + subject + "] in .evolve/state.json",
		Impact:    impact,
		NextStep:  nextStep,
	}, true
}

func redesignCountLabel(redesigns int) string {
	if redesigns == 1 {
		return "1 redesign"
	}
	return strconv.Itoa(redesigns) + " redesigns"
}
