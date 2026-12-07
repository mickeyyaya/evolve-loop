package qualitypanel

import (
	"path"
	"strings"
)

type AcceptanceCheck struct {
	Path, Writer, HandoffHash, AuditHash string
}

type HeldOutShareInput struct {
	Checks         []AcceptanceCheck
	BuilderScope   []string
	Window, Source string
	Cycle          int
}

type HeldOutShareResult struct {
	Held, Total int
	TQ4         Reading
}

func MeasureHeldOutShare(in HeldOutShareInput) HeldOutShareResult {
	res := HeldOutShareResult{Total: len(in.Checks)}
	for _, c := range in.Checks {
		if isHeldOut(c, in.BuilderScope) {
			res.Held++
		}
	}
	res.TQ4 = Reading{
		Index: "TQ4", Interval: Wilson(res.Held, res.Total), Method: MethodWilson95,
		N: res.Total, Window: in.Window, Source: in.Source, Cycle: in.Cycle,
		Origin: "qualitypanel.MeasureHeldOutShare",
	}
	return res
}

func isHeldOut(c AcceptanceCheck, builderScope []string) bool {
	return c.Writer != "" &&
		c.Writer != "build" &&
		c.HandoffHash != "" &&
		c.HandoffHash == c.AuditHash &&
		!inBuilderScope(c.Path, builderScope)
}

func inBuilderScope(checkPath string, scope []string) bool {
	clean := path.Clean(checkPath)
	for _, dir := range scope {
		base := path.Clean(dir)
		if clean == base || strings.HasPrefix(clean, base+"/") {
			return true
		}
	}
	return false
}
