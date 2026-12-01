package treeidentity

const (
	StageKey = "gates.identical_rebase.stage"

	OutcomeGreen = "green"
	OutcomeRed   = "red"

	ResolutionNone       = "none"
	ResolutionUnresolved = "unresolved"

	ClassAgree     = "agree"
	ClassKept      = "kept"
	ClassCaught    = "caught"
	ClassNoise     = "noise"
	ClassBaseRed   = "base-red"
	ClassEscape    = "escape"
	ClassConflict  = "conflict"
	ClassFalseStop = "false-stop"
	ClassOther     = "other"

	fieldWouldSkip  = "would_skip"
	fieldTreeProof  = "tree_proof"
	fieldScanScope  = "scan_scope"
	fieldOutcome    = "outcome"
	fieldResolution = "resolution"

	resolutionCaught  = "caught"
	resolutionNoise   = "noise"
	resolutionBaseRed = "base-red"

	valueTrue  = "true"
	valueFalse = "false"
)

func Classify(fields map[string]string) string {
	proof, outcome := fields[fieldTreeProof], fields[fieldOutcome]
	wouldSkip := fields[fieldWouldSkip] == valueTrue
	switch {
	case proof == ProofSharedPaths || proof == ProofTreeDiffers:
		return ClassConflict
	case wouldSkip && outcome == OutcomeGreen:
		return ClassAgree
	case wouldSkip && outcome == OutcomeRed:
		return redClass(fields[fieldResolution])
	case !wouldSkip && proof == ProofError && outcome == OutcomeGreen:
		return ClassFalseStop
	case fields[fieldWouldSkip] == valueFalse && fields[fieldScanScope] == ScopeGap && proof == ProofIdentical:
		return ClassKept
	}
	return ClassOther
}

func redClass(resolution string) string {
	switch resolution {
	case resolutionCaught:
		return ClassCaught
	case resolutionNoise:
		return ClassNoise
	case resolutionBaseRed:
		return ClassBaseRed
	}
	return ClassEscape
}
