package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/gatecontract"
	"github.com/mickeyyaya/evolve-loop/go/internal/gateregistry"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/stageevidence"
)

const (
	ruleDeclared       = "S1.declared"
	ruleDecider        = "S2.decider"
	ruleActor          = "S3.actor"
	ruleScorerMin      = "S4.scorer+min"
	ruleChainIntact    = "E1.chain-intact"
	ruleScopesComplete = "E2.scopes-complete"
	ruleScorerNamed    = "E3.scorer-named"
	ruleVersion        = "E4.version"
)

var stageRuleNames = []string{ruleDeclared, ruleDecider, ruleActor, ruleScorerMin, ruleChainIntact, ruleScopesComplete, ruleScorerNamed, ruleVersion}

type stageRuleRow struct {
	Rule string `json:"rule"`
	Pass bool   `json:"pass"`
}

type stageStatusRow struct {
	Key      string                  `json:"key"`
	Stage    string                  `json:"stage"`
	State    stageevidence.FlipState `json:"state"`
	Rules    []stageRuleRow          `json:"rules"`
	Verdict  string                  `json:"verdict"`
	NotReady string                  `json:"not_ready,omitempty"`
	Error    string                  `json:"error,omitempty"`
}

func stageRules(entry gatecontract.Entry, res stageevidence.Result) []stageRuleRow {
	shadow := entry.Shadow
	_, registered := signalcenter.IsRegistered(shadow.Signal)
	chainBroken := res.Error != "" && res.Error != stageevidence.ErrorCodeEmptyChain
	pass := map[string]bool{
		ruleDeclared:       registered && len(shadow.Fields) > 0 && len(shadow.EmitSites) > 0,
		ruleDecider:        shadow.Decide != nil,
		ruleActor:          stageevidence.RequireEnforceActor(entry) == nil,
		ruleScorerMin:      shadow.Score != nil && shadow.Promotion.MinDecisions > 0,
		ruleChainIntact:    !chainBroken,
		ruleScopesComplete: len(res.IncompleteScopes) == 0,
		ruleScorerNamed:    res.Scorer != "",
		ruleVersion:        res.Version != "",
	}
	rows := make([]stageRuleRow, 0, len(stageRuleNames))
	for _, rule := range stageRuleNames {
		rows = append(rows, stageRuleRow{Rule: rule, Pass: pass[rule]})
	}
	return rows
}

func writeStageStatusText(stdout io.Writer, rows []stageStatusRow) {
	for _, row := range rows {
		cells := make([]string, 0, len(row.Rules))
		for _, r := range row.Rules {
			word := "fail"
			if r.Pass {
				word = "pass"
			}
			cells = append(cells, r.Rule+"="+word)
		}
		fmt.Fprintf(stdout, "%s\tstage=%s\tstate=%s\tverdict=%s\t%s\tnot_ready=%s\terror=%s\n",
			row.Key, row.Stage, strings.ReplaceAll(string(row.State), " ", "_"), row.Verdict, strings.Join(cells, " "), row.NotReady, row.Error)
	}
}

func runStageStatus(args []string, stdout, stderr io.Writer) int {
	flags, rest, rc := parseStageFlags("status", args, stderr)
	if rc != cliExitOK {
		return rc
	}
	if len(rest) != 0 {
		fmt.Fprintf(stderr, "evolve stage status: unexpected argument %q\n", rest[0])
		return cliExitUsage
	}
	root, policyBytes, rc := loadStagePolicy(flags.projectRoot, stderr)
	if rc != cliExitOK {
		return rc
	}
	view, rc := loadStageView(root, policyBytes, flags.chainPath, stderr)
	if rc != cliExitOK {
		return rc
	}
	var rows []stageStatusRow
	for _, entry := range gateregistry.StageEntries() {
		rows = append(rows, view.statusOf(entry))
	}
	if flags.asJSON {
		return printVerbJSON("stage status", rows, stdout, stderr)
	}
	writeStageStatusText(stdout, rows)
	return cliExitOK
}
