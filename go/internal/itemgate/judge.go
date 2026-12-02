package itemgate

import (
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/triagedecision"
)

const DefaultMaxFiles = 5

const (
	ReasonNoAcceptance = "spec:no-acceptance"
	ReasonNoFiles      = "spec:no-files"
	ReasonNoInterface  = "spec:no-interface"
	ReasonItemNotFound = "spec:item-not-found"
	ReasonOverCap      = "size:files>cap"
)

const (
	SourceCard = "card"
	SourceItem = "item"
)

const filePrefix = "file:"

var interfacePrefixes = []string{"go:", "cli:", "policy:", "signal:", filePrefix}

type Input struct {
	Acceptance []string
	ItemFiles  []string
	Interface  []string
	CardFiles  []string
	IsDocument bool
	ItemFound  bool
}

type Config struct {
	MaxFiles int
}

type SpecDecision struct {
	Reasons          []string
	WouldSendBack    bool
	ItemFound        bool
	AcceptanceLines  int
	InterfaceEntries int
}

type SizeDecision struct {
	Reasons       []string
	WouldSendBack bool
	DeclaredFiles int
	Source        string
	Cap           int
}

type Decision struct {
	Spec SpecDecision
	Size SizeDecision
}

func InterfacePrefixes() []string {
	return append([]string(nil), interfacePrefixes...)
}

func AcceptanceLines(lines []string) int {
	n := 0
	for _, line := range lines {
		if strings.TrimSpace(line) != "" {
			n++
		}
	}
	return n
}

func Judge(in Input, c Config) Decision {
	size := judgeSize(in, c)
	return Decision{Spec: judgeSpec(in, size.DeclaredFiles), Size: size}
}

func judgeSize(in Input, c Config) SizeDecision {
	declared, source := usablePaths(in.CardFiles), SourceCard
	if declared == 0 {
		declared, source = usablePaths(in.ItemFiles), SourceItem
	}
	size := SizeDecision{Reasons: []string{}, DeclaredFiles: declared, Source: source, Cap: c.MaxFiles}
	if declared > c.MaxFiles {
		size.Reasons = append(size.Reasons, ReasonOverCap)
		size.WouldSendBack = true
	}
	return size
}

func usablePaths(files []string) int {
	n := 0
	for _, f := range files {
		if _, ok := triagedecision.DeclaredFilePath(f); ok {
			n++
		}
	}
	return n
}

func judgeSpec(in Input, declaredFiles int) SpecDecision {
	if !in.ItemFound {
		return SpecDecision{Reasons: []string{ReasonItemNotFound}}
	}
	entries, nonFile := interfaceEntries(in.Interface)
	spec := SpecDecision{
		Reasons:          []string{},
		ItemFound:        true,
		AcceptanceLines:  AcceptanceLines(in.Acceptance),
		InterfaceEntries: entries,
	}
	if spec.AcceptanceLines == 0 {
		spec.Reasons = append(spec.Reasons, ReasonNoAcceptance)
	}
	if declaredFiles == 0 {
		spec.Reasons = append(spec.Reasons, ReasonNoFiles)
	}
	if (in.IsDocument && entries == 0) || (!in.IsDocument && nonFile == 0) {
		spec.Reasons = append(spec.Reasons, ReasonNoInterface)
	}
	spec.WouldSendBack = len(spec.Reasons) > 0
	return spec
}

func interfaceEntries(entries []string) (valid, nonFile int) {
	for _, e := range entries {
		prefix, ok := knownPrefix(e)
		if !ok || strings.TrimSpace(strings.TrimPrefix(e, prefix)) == "" {
			continue
		}
		valid++
		if prefix != filePrefix {
			nonFile++
		}
	}
	return valid, nonFile
}

func knownPrefix(entry string) (string, bool) {
	for _, p := range interfacePrefixes {
		if strings.HasPrefix(entry, p) {
			return p, true
		}
	}
	return "", false
}
