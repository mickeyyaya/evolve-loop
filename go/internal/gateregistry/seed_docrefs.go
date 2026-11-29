package gateregistry

import (
	"context"

	"github.com/mickeyyaya/evolve-loop/go/internal/docrefs"
	"github.com/mickeyyaya/evolve-loop/go/internal/gatecontract"
)

func docrefsEntry() gatecontract.Entry {
	return gatecontract.Entry{
		Name:   "doc-citations",
		Kind:   gatecontract.KindScanner,
		Files:  []string{"go/internal/docrefs/", "go/internal/docmd/"},
		Owners: []gatecontract.Owner{{Pattern: "*", Phase: "build"}},
		Inputs: []gatecontract.Declared{
			{Path: "go/", Class: gatecontract.ClassSubject},
			{Path: "docs/", Class: gatecontract.ClassSubject},
			{Path: "skills/", Class: gatecontract.ClassSubject},
			{Path: "agents/", Class: gatecontract.ClassSubject},
			{Path: "go/" + docrefs.BaselineRelPath, Class: gatecontract.ClassAuthority},
		},
		Stage: gatecontract.StageEnforce,
		Run:   runDocrefs,
	}
}

func runDocrefs(_ context.Context, in gatecontract.Input) (gatecontract.Verdict, error) {
	problems, err := docrefs.Scan(in.Root)
	if err != nil {
		return gatecontract.Verdict{}, err
	}
	return gatecontract.Verdict{Reds: problems}, nil
}
