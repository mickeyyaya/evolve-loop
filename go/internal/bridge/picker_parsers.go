package bridge

import "github.com/mickeyyaya/evolve-loop/go/internal/modelquery"

const (
	ParserPicker = "picker"
	ParserEffort = "effort"
)

func knownPickerFormat(id string) bool {
	_, ok := modelquery.PickerFormat(id)
	return ok
}

func knownEffortFormat(id string) bool {
	_, ok := modelquery.EffortFormat(id)
	return ok
}

func PickerParsers(set DriverSet) map[string]modelquery.PickerParser {
	out := map[string]modelquery.PickerParser{}
	for _, family := range set.Families() {
		r, err := Resolve(set, family)
		if err != nil {
			continue
		}
		if parse, ok := modelquery.PickerFormat(r.Manifest.Parsers[ParserPicker]); ok {
			out[family] = parse
		}
	}
	return out
}

func EffortListers(set DriverSet) map[string]modelquery.EffortLister {
	out := map[string]modelquery.EffortLister{}
	for _, family := range set.Families() {
		r, err := Resolve(set, family)
		if err != nil {
			continue
		}
		if lister, ok := modelquery.EffortFormat(r.Manifest.Parsers[ParserEffort]); ok {
			out[family] = lister
		}
	}
	return out
}
