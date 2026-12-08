package treeidentity

type GuardVerdict int

const (
	GuardUnjudged GuardVerdict = iota
	GuardGreen
	GuardRed
)

func (g GuardVerdict) String() string {
	switch g {
	case GuardGreen:
		return "green"
	case GuardRed:
		return "red"
	default:
		return "unjudged"
	}
}
