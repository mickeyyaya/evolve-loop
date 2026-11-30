package commitgate

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/incidentbundle"
	"github.com/mickeyyaya/evolve-loop/go/internal/incidentcheck"
	"github.com/mickeyyaya/evolve-loop/go/internal/incidentkb"
)

const checkIncident = "incident:check"

var incidentPrefixes = []string{incidentbundle.RootDir + "/", incidentkb.RelDir + "/"}

func touchesIncidents(files []string) bool {
	for _, f := range files {
		for _, prefix := range incidentPrefixes {
			if strings.HasPrefix(f, prefix) {
				return true
			}
		}
	}
	return false
}

func (o Options) runIncidentCheck(files []string, res *Result) int {
	if !touchesIncidents(files) {
		return ExitPass
	}
	report, err := incidentcheck.Repo(o.RepoRoot)
	if err != nil {
		res.log("incident check: %v", err)
		return ExitFail
	}
	problems := flattenProblems(report.Problems)
	for _, problem := range problems {
		res.log("incident check: %s", problem)
	}
	if len(problems) > 0 {
		return ExitFail
	}
	res.pass(checkIncident)
	return ExitPass
}

func flattenProblems(byID map[string][]string) []string {
	var out []string
	for id, probs := range byID {
		for _, p := range probs {
			out = append(out, fmt.Sprintf("%s: %s", id, p))
		}
	}
	sort.Strings(out)
	return out
}
