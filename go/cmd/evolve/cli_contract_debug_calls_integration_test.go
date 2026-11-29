//go:build integration

package main

import (
	"strings"
	"testing"
)

func TestContractHashes_CoversSuccessOfEachAlwaysVerbAndEachCallOfADebugVerb(t *testing.T) {
	t.Parallel()
	always := coreVerb{path: "dossier show", class: availAlways}
	debug := coreVerb{path: "debug cycle", class: availAlways}
	other := coreVerb{path: "inbox add", class: availQueued}
	debugQueued := coreVerb{path: "debug cycle", class: availQueued}
	cases := []struct {
		name string
		v    coreVerb
		c    contractCall
		want bool
	}{
		{"success of an always verb", always, contractCall{kind: contractSuccess}, true},
		{"failure of an always verb", always, contractCall{kind: contractNegative}, false},
		{"failure of a debug verb", debug, contractCall{kind: contractNegative}, true},
		{"usage error of a debug verb", debug, contractCall{kind: contractUsage}, true},
		{"success of a verb that is not always", other, contractCall{kind: contractSuccess}, false},
		{"failure of a debug verb of another class", debugQueued, contractCall{kind: contractNegative}, true},
		{"success of a debug verb of another class", debugQueued, contractCall{kind: contractSuccess}, true},
	}
	for _, tc := range cases {
		if got := contractHashes(tc.v, tc.c); got != tc.want {
			t.Errorf("%s: contractHashes = %t, want %t", tc.name, got, tc.want)
		}
	}
}

func debugCallProblems(t *testing.T, cases []contractVerbCases) []string {
	t.Helper()
	var problems []string
	for _, vc := range cases {
		if !strings.HasPrefix(vc.verb, "debug ") {
			continue
		}
		for _, c := range vc.calls {
			if !c.silent {
				problems = append(problems, vc.verb+" "+c.kind+": the call is not silent, so no shim guards git and gh")
			}
			if c.prep == nil || c.prep(t)["root"] == "" {
				problems = append(problems, vc.verb+" "+c.kind+": the prep returns no root, so the snapshot is off")
			}
		}
	}
	return problems
}

func plantedDebugCases(prep func(t *testing.T) map[string]string, silent bool) []contractVerbCases {
	return []contractVerbCases{{
		verb:  "debug cycle",
		calls: []contractCall{{kind: contractSuccess, prep: prep, silent: silent}},
	}}
}

func TestDebugCallProblems_FlagsACallWithoutSilentShims(t *testing.T) {
	t.Parallel()
	withRoot := func(*testing.T) map[string]string { return map[string]string{"root": "/x"} }

	problems := debugCallProblems(t, plantedDebugCases(withRoot, false))

	if len(problems) != 1 || !strings.Contains(problems[0], "silent") {
		t.Errorf("problems = %v, want one that names silent", problems)
	}
}

func TestDebugCallProblems_FlagsACallWhosePrepReturnsNoRoot(t *testing.T) {
	t.Parallel()
	noRoot := func(*testing.T) map[string]string { return map[string]string{} }

	problems := debugCallProblems(t, plantedDebugCases(noRoot, true))

	if len(problems) != 1 || !strings.Contains(problems[0], "root") {
		t.Errorf("problems = %v, want one that names root", problems)
	}
}

func TestDebugCallProblems_FlagsACallWithNoPrepAtAll(t *testing.T) {
	t.Parallel()

	problems := debugCallProblems(t, plantedDebugCases(nil, true))

	if len(problems) != 1 || !strings.Contains(problems[0], "root") {
		t.Errorf("problems = %v, want one that names root", problems)
	}
}

func TestDebugCallProblems_AcceptsASilentCallWithARootAndIgnoresOtherVerbs(t *testing.T) {
	t.Parallel()
	withRoot := func(*testing.T) map[string]string { return map[string]string{"root": "/x"} }
	cases := append(plantedDebugCases(withRoot, true), contractVerbCases{
		verb:  "inbox add",
		calls: []contractCall{{kind: contractSuccess}},
	})

	if problems := debugCallProblems(t, cases); len(problems) != 0 {
		t.Errorf("problems = %v, want none", problems)
	}
}

func TestCLIContract_EachDebugCallIsSilentAndHasARoot(t *testing.T) {
	t.Parallel()
	if problems := debugCallProblems(t, contractCases); len(problems) != 0 {
		t.Errorf("debug calls without a guard: %v", problems)
	}
}
