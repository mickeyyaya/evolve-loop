// Package runnerroute decides which host class runs each test package and sums a rusage stream by route.
// See docs/architecture/packages/internal-runnerroute.md.
package runnerroute

import "sort"

type Route string

type Rule string

const (
	RouteMac   Route = "mac"
	RouteLinux Route = "linux"

	RuleDarwinSet  Rule = "darwin_set"
	RuleSplitOfMac Rule = "split_of_mac"
	RulePortable   Rule = "portable"
)

func Routes() []Route { return []Route{RouteMac, RouteLinux} }

type Sets struct {
	Darwin map[string]bool
	Splits map[string]string
}

type Decision struct {
	Package string
	Route   Route
	Rule    Rule
}

func Classify(pkg string, s Sets) Decision {
	if s.Darwin[pkg] {
		return Decision{Package: pkg, Route: RouteMac, Rule: RuleDarwinSet}
	}
	if target, ok := s.Splits[pkg]; ok && s.Darwin[target] {
		return Decision{Package: pkg, Route: RouteMac, Rule: RuleSplitOfMac}
	}
	return Decision{Package: pkg, Route: RouteLinux, Rule: RulePortable}
}

type Usage struct {
	CPUSeconds, WallSeconds float64
	Unavailable             bool
}

type Share struct {
	Packages    map[Route]int     `json:"packages"`
	Runs        map[Route]int     `json:"runs"`
	CPU         map[Route]float64 `json:"cpu_s"`
	Wall        map[Route]float64 `json:"wall_s"`
	Unavailable map[Route]int     `json:"unavailable"`
	Absent      []string          `json:"absent"`
}

func (s Share) CPUShare(r Route) float64 {
	total := 0.0
	for _, cpu := range s.CPU {
		total += cpu
	}
	if total == 0 {
		return 0
	}
	return s.CPU[r] / total
}

func Summarize(decisions []Decision, runs map[string][]Usage, s Sets) Share {
	share := Share{
		Packages:    map[Route]int{},
		Runs:        map[Route]int{},
		CPU:         map[Route]float64{},
		Wall:        map[Route]float64{},
		Unavailable: map[Route]int{},
		Absent:      []string{},
	}
	for _, r := range Routes() {
		share.Packages[r], share.Runs[r], share.CPU[r], share.Wall[r], share.Unavailable[r] = 0, 0, 0, 0, 0
	}
	for _, d := range decisions {
		lines := runs[d.Package]
		if len(lines) == 0 {
			continue
		}
		share.Packages[d.Route]++
		for _, u := range lines {
			share.Runs[d.Route]++
			share.CPU[d.Route] += u.CPUSeconds
			share.Wall[d.Route] += u.WallSeconds
			if u.Unavailable {
				share.Unavailable[d.Route]++
			}
		}
	}
	for dir := range s.Darwin {
		if len(runs[dir]) == 0 {
			share.Absent = append(share.Absent, dir)
		}
	}
	sort.Strings(share.Absent)
	return share
}
