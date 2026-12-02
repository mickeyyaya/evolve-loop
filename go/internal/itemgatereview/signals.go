package itemgatereview

import (
	"strconv"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/config"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/itemgate"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const (
	CodeSpecGate signalcenter.Code = "TRIAGE_SPEC_GATE"
	CodeSizeGate signalcenter.Code = "TRIAGE_SIZE_GATE"
)

const origin = "Reviewer.Review"

func init() {
	signalcenter.RegisterCode(signalcenter.ModuleTriage, CodeSpecGate, "item gate spec rule decision for one committed triage card: would the card be sent back for a missing acceptance, files or interface. INFO for a pass, WARN for a fail. Shadow records only. Fields name the stage, the item, would_send_back, sent_back, the reasons and the counts that the rule read")
	signalcenter.RegisterCode(signalcenter.ModuleTriage, CodeSizeGate, "item gate size rule decision for one committed triage card: would the card be sent back for more declared files than the cap. INFO for a pass, WARN for a fail. Shadow records only. Fields name the stage, the item, would_send_back, sent_back, the reasons, the declared files, their source and the cap")
}

func severityOf(wouldSendBack bool) signalcenter.Severity {
	if wouldSendBack {
		return signalcenter.SeverityWarn
	}
	return signalcenter.SeverityInfo
}

func emitSpecDecision(in core.ReviewInput, stage config.Stage, id string, d itemgate.SpecDecision) {
	reasons := strings.Join(d.Reasons, ";")
	in.Signals.Emit(signalcenter.Event{
		Cycle: in.Cycle, RunID: in.RunID, Phase: in.Phase,
		Module: signalcenter.ModuleTriage, Origin: origin, Kind: signalcenter.KindGatePassed,
		Severity: severityOf(d.WouldSendBack), Code: CodeSpecGate,
		Reason: "item gate spec rule for " + id + ": " + reasons,
		Fields: map[string]string{
			"stage":             stage.String(),
			"item":              id,
			"would_send_back":   strconv.FormatBool(d.WouldSendBack),
			"sent_back":         "false",
			"reasons":           reasons,
			"item_found":        strconv.FormatBool(d.ItemFound),
			"acceptance_lines":  strconv.Itoa(d.AcceptanceLines),
			"interface_entries": strconv.Itoa(d.InterfaceEntries),
		},
	})
}

func emitSizeDecision(in core.ReviewInput, stage config.Stage, id string, d itemgate.SizeDecision) {
	reasons := strings.Join(d.Reasons, ";")
	in.Signals.Emit(signalcenter.Event{
		Cycle: in.Cycle, RunID: in.RunID, Phase: in.Phase,
		Module: signalcenter.ModuleTriage, Origin: origin, Kind: signalcenter.KindGatePassed,
		Severity: severityOf(d.WouldSendBack), Code: CodeSizeGate,
		Reason: "item gate size rule for " + id + ": " + strconv.Itoa(d.DeclaredFiles) + " files, cap " + strconv.Itoa(d.Cap),
		Fields: map[string]string{
			"stage":           stage.String(),
			"item":            id,
			"would_send_back": strconv.FormatBool(d.WouldSendBack),
			"sent_back":       "false",
			"reasons":         reasons,
			"declared_files":  strconv.Itoa(d.DeclaredFiles),
			"size_source":     d.Source,
			"cap":             strconv.Itoa(d.Cap),
		},
	})
}
