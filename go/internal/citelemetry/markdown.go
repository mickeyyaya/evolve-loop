package citelemetry

import (
	"fmt"
	"strconv"
	"strings"
)

func (r Report) Markdown() string {
	var b strings.Builder
	b.WriteString("# CI critical path\n\n| Level | Unit | Seconds |\n|---|---|---|\n")
	for _, s := range r.CriticalPath {
		fmt.Fprintf(&b, "| %s | %s | %.0f |\n", s.Level, s.Unit, s.Seconds)
	}
	fmt.Fprintf(&b, "\n## G1\n\n- macOS job: %.0f s\n- ubuntu test step: %.0f s\n", r.G1.MacosJobS, r.G1.UbuntuTestStepS)
	if len(r.Packages) > 0 {
		b.WriteString("\n## Packages\n\n| Package | Result | Wall s | Limit | Git spawns | Go spawns |\n|---|---|---|---|---|---|\n")
		for _, p := range r.Packages {
			gitSpawns, goSpawns := p.Spawns.cells()
			fmt.Fprintf(&b, "| %s | %s | %.0f | %s | %s | %s |\n", p.Package, p.Result, p.WallS, p.Limit, gitSpawns, goSpawns)
		}
	}
	if len(r.Incomplete) > 0 {
		b.WriteString("\n## Incomplete\n\n")
		for _, name := range r.Incomplete {
			fmt.Fprintf(&b, "- %s\n", name)
		}
	}
	return b.String()
}

func (c *SpawnCounts) cells() (string, string) {
	if c == nil {
		return "-", "-"
	}
	return strconv.Itoa(c.Git), strconv.Itoa(c.Go)
}
