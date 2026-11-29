package main

import (
	"context"
	"fmt"
	"io"

	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/ledger"
	"github.com/mickeyyaya/evolve-loop/go/internal/gatecontract"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/stageevidence"
)

type stageView struct {
	root        string
	policyBytes []byte
	effective   map[string]string
	set         stageevidence.FlipSet
	reader      stageevidence.ChainReader
}

func loadStageView(root string, policyBytes []byte, chainPath string, stderr io.Writer) (stageView, int) {
	p, err := policy.Parse(policyBytes)
	if err != nil {
		fmt.Fprintf(stderr, "evolve stage: parse policy.json: %v\n", err)
		return stageView{}, cliExitIO
	}
	effective, err := p.EffectiveStages()
	if err != nil {
		fmt.Fprintf(stderr, "evolve stage: %v\n", err)
		return stageView{}, cliExitFailed
	}
	set, err := ledger.New(stageEvolveDir(root)).FlipRecords(context.Background())
	if err != nil {
		fmt.Fprintf(stderr, "evolve stage: flip records: %v\n", err)
		return stageView{}, cliExitIO
	}
	return stageView{root: root, policyBytes: policyBytes, effective: effective, set: set, reader: stageChainReader(chainPath, root)}, cliExitOK
}

func (v stageView) verify(entry gatecontract.Entry) (stageevidence.Result, int, error) {
	return verifyStageEntry(v.root, v.policyBytes, entry, v.reader)
}

func (v stageView) statusOf(entry gatecontract.Entry) stageStatusRow {
	key := entry.Shadow.PolicyKey
	res, rc, err := v.verify(entry)
	if rc != cliExitOK {
		res = stageevidence.Result{Key: key, Error: stageevidence.ErrorCode(err)}
	}
	row := stageStatusRow{Key: key, Stage: v.effective[key], State: stageevidence.StateOf(key, v.effective[key], v.set), Rules: stageRules(entry, res), Verdict: "not_ready", NotReady: string(res.NotReady), Error: res.Error}
	if res.Ready {
		row.Verdict = "ready"
	}
	return row
}
