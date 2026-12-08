package treeidentity

import (
	"path"
	"slices"
	"strings"
)

const (
	ScopeCovered = "covered"
	ScopeGap     = "gap"

	goRoot        = "go/"
	regressionDir = "acs/regression/"
)

type Scope struct {
	Result  string
	GapPath string
}

func ScopeOf(changePaths []string) Scope {
	for _, p := range changePaths {
		if isGap(p) {
			return Scope{Result: ScopeGap, GapPath: p}
		}
	}
	return Scope{Result: ScopeCovered}
}

func isGap(p string) bool {
	rel, underGo := strings.CutPrefix(p, goRoot)
	if !underGo {
		return false
	}
	return strings.ContainsAny(rel, " \t\n") ||
		!strings.Contains(rel, "/") ||
		strings.HasPrefix(rel, "vendor/") ||
		strings.HasPrefix(rel, regressionDir) ||
		!strings.HasSuffix(rel, ".go") ||
		slices.Contains(strings.Split(path.Dir(rel), "/"), "testdata")
}

type Decision struct {
	WouldSkip bool
	TreeProof string
	ScanScope string
	GapPath   string
	Guards    GuardVerdict
}

func Decide(proof Proof, textProof bool, guards GuardVerdict) Decision {
	scope := ScopeOf(proof.ChangePaths)
	return Decision{
		WouldSkip: textProof && guards == GuardGreen && proof.Result == ProofIdentical && scope.Result == ScopeCovered,
		TreeProof: proof.Result,
		ScanScope: scope.Result,
		GapPath:   scope.GapPath,
		Guards:    guards,
	}
}
