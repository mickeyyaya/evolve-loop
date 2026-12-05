package incidentkb

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
)

const (
	TriggerBrake    = "brake"
	TriggerRepeat   = "repeat"
	TriggerShare    = "share"
	TriggerOperator = "operator"
)

var (
	RetroStates = []string{"scoped", "timeline-frozen", "analyzed", "actions-filed", "restart-gated", "verified", "closed"}

	ErrRetroCheckFailed  = errors.New("the check of this state did not pass")
	ErrRetroUnknownState = errors.New("unknown retrospective state")

	retroTriggerKinds = []string{TriggerBrake, TriggerRepeat, TriggerShare, TriggerOperator}
)

const (
	firstAmendableState = 2
	firstRecurringState = 5
)

type RetroFacts struct {
	Unmapped            int
	TimelineRowsResolve bool
	ThemesCited         bool
	VerifierSigned      bool
	ActionsPassStrength bool
	RestartGatePassed   bool
	NoBrakeEngaged      bool
	ClassesEffective    bool
	RecordsVerified     bool
	OperatorClosed      bool
	NewEventInWindow    bool
	ClassRecurs         bool
}

type RetroTransition struct {
	From      string
	To        string
	Amendment bool
}

type retroStep struct {
	to   string
	pass func(RetroFacts) bool
}

var retroSteps = map[string]retroStep{
	"scoped":          {"timeline-frozen", func(f RetroFacts) bool { return f.Unmapped == 0 && f.TimelineRowsResolve }},
	"timeline-frozen": {"analyzed", func(f RetroFacts) bool { return f.ThemesCited && f.VerifierSigned }},
	"analyzed":        {"actions-filed", func(f RetroFacts) bool { return f.ActionsPassStrength }},
	"actions-filed":   {"restart-gated", func(f RetroFacts) bool { return f.RestartGatePassed || f.NoBrakeEngaged }},
	"restart-gated":   {"verified", func(f RetroFacts) bool { return f.ClassesEffective && f.RecordsVerified }},
	"verified":        {"closed", func(f RetroFacts) bool { return f.OperatorClosed }},
}

func NextRetroState(from string, f RetroFacts) (RetroTransition, error) {
	at := slices.Index(RetroStates, from)
	if at < 0 {
		return RetroTransition{From: from, To: from}, fmt.Errorf("%w: %q", ErrRetroUnknownState, from)
	}
	if at >= firstAmendableState && (f.NewEventInWindow || (at >= firstRecurringState && f.ClassRecurs)) {
		return RetroTransition{From: from, To: RetroStates[0], Amendment: true}, nil
	}
	step, ok := retroSteps[from]
	if !ok || !step.pass(f) {
		return RetroTransition{From: from, To: from}, fmt.Errorf("%w: %s", ErrRetroCheckFailed, from)
	}
	return RetroTransition{From: from, To: step.to}, nil
}

type RetroClassCount struct {
	Records int
	Cycles  int
}

type RetroDueInputs struct {
	Brake      bool
	Operator   bool
	WaveCycles int
	Classes    map[string]RetroClassCount
}

type RetroDueConfig struct {
	RepeatRecords int
	ShareTrigger  float64
}

type RetroDueTrigger struct {
	Kind   string
	Fired  bool
	Inputs map[string]string
}

func RetroDue(in RetroDueInputs, cfg RetroDueConfig) []RetroDueTrigger {
	repeat := RetroDueTrigger{Kind: TriggerRepeat, Inputs: map[string]string{"threshold_records": strconv.Itoa(cfg.RepeatRecords)}}
	share := RetroDueTrigger{Kind: TriggerShare, Inputs: map[string]string{"threshold_share": strconv.FormatFloat(cfg.ShareTrigger, 'f', -1, 64), "wave_cycles": strconv.Itoa(in.WaveCycles)}}
	for class, c := range in.Classes {
		repeat.Inputs[class] = "records=" + strconv.Itoa(c.Records)
		share.Inputs[class] = "cycles=" + strconv.Itoa(c.Cycles)
		repeat.Fired = repeat.Fired || c.Records >= cfg.RepeatRecords
		share.Fired = share.Fired || (in.WaveCycles > 0 && float64(c.Cycles)/float64(in.WaveCycles) >= cfg.ShareTrigger)
	}
	return []RetroDueTrigger{
		{Kind: TriggerBrake, Fired: in.Brake, Inputs: map[string]string{"brake_engaged": strconv.FormatBool(in.Brake)}},
		repeat,
		share,
		{Kind: TriggerOperator, Fired: in.Operator, Inputs: map[string]string{"operator_asked": strconv.FormatBool(in.Operator)}},
	}
}
