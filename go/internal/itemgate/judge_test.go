package itemgate

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func codeInput() Input {
	return Input{
		Acceptance: []string{"the gate sends the card back"},
		ItemFiles:  []string{"go/internal/a/a.go"},
		Interface:  []string{"go:internal/itemgate.Judge(in Input, c Config) Decision"},
		CardFiles:  []string{"go/internal/a/a.go"},
		ItemFound:  true,
	}
}

func filesNamed(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "go/internal/pkg/f" + strconv.Itoa(i) + ".go"
	}
	return out
}

func TestJudge_AnItemWithNoInterfaceEntryGivesSpecNoInterface(t *testing.T) {
	t.Parallel()
	in := codeInput()
	in.Interface = nil
	got := Judge(in, Config{MaxFiles: 5})
	if !slices.Equal(got.Spec.Reasons, []string{ReasonNoInterface}) || !got.Spec.WouldSendBack {
		t.Errorf("spec = %+v, want only %s and would_send_back", got.Spec, ReasonNoInterface)
	}
	if got.Size.WouldSendBack {
		t.Errorf("size = %+v, want a pass", got.Size)
	}
}

func TestJudge_ACardOverTheCapGivesSizeFilesOverCap(t *testing.T) {
	t.Parallel()
	in := codeInput()
	in.CardFiles = filesNamed(6)
	got := Judge(in, Config{MaxFiles: 5})
	if !slices.Equal(got.Size.Reasons, []string{ReasonOverCap}) || !got.Size.WouldSendBack {
		t.Errorf("size = %+v, want %s and would_send_back", got.Size, ReasonOverCap)
	}
	if got.Size.DeclaredFiles != 6 || got.Size.Cap != 5 {
		t.Errorf("size counts = %+v, want 6 declared files and cap 5", got.Size)
	}
}

func TestJudge_ASoundItemPassesBothRules(t *testing.T) {
	t.Parallel()
	got := Judge(codeInput(), Config{MaxFiles: 5})
	if got.Spec.WouldSendBack || got.Size.WouldSendBack || len(got.Spec.Reasons) != 0 || len(got.Size.Reasons) != 0 {
		t.Errorf("decision = %+v, want both rules to pass", got)
	}
	if got.Spec.AcceptanceLines != 1 || got.Spec.InterfaceEntries != 1 || !got.Spec.ItemFound {
		t.Errorf("spec counts = %+v, want 1 acceptance line, 1 interface entry, item found", got.Spec)
	}
}

func TestJudge_TheSpecRuleListsEachAbsentPart(t *testing.T) {
	t.Parallel()
	in := Input{Acceptance: []string{"  ", ""}, ItemFound: true}
	got := Judge(in, Config{MaxFiles: 5})
	want := []string{ReasonNoAcceptance, ReasonNoFiles, ReasonNoInterface}
	if !slices.Equal(got.Spec.Reasons, want) {
		t.Errorf("reasons = %v, want %v (a blank acceptance line does not count)", got.Spec.Reasons, want)
	}
	if got.Spec.AcceptanceLines != 0 {
		t.Errorf("acceptance lines = %d, want 0", got.Spec.AcceptanceLines)
	}
}

func TestAcceptanceLines_CountsOnlyLinesWithText(t *testing.T) {
	t.Parallel()
	if got := AcceptanceLines([]string{"one", " ", "", "\ttwo\n"}); got != 2 {
		t.Errorf("AcceptanceLines = %d, want 2", got)
	}
	if got := AcceptanceLines(nil); got != 0 {
		t.Errorf("AcceptanceLines(nil) = %d, want 0", got)
	}
}

func TestJudge_ACardAtTheCapPassesAndOneMoreFails(t *testing.T) {
	t.Parallel()
	at := codeInput()
	at.CardFiles = filesNamed(5)
	if got := Judge(at, Config{MaxFiles: 5}); got.Size.WouldSendBack {
		t.Errorf("5 files at cap 5 = %+v, want a pass", got.Size)
	}
	over := codeInput()
	over.CardFiles = filesNamed(6)
	if got := Judge(over, Config{MaxFiles: 5}); !got.Size.WouldSendBack {
		t.Errorf("6 files at cap 5 = %+v, want a send back", got.Size)
	}
}

func TestJudge_PathsThatAreNotRepoRelativeDoNotCount(t *testing.T) {
	t.Parallel()
	in := codeInput()
	in.CardFiles = []string{"../x/y.go", "go/internal/*.go", "main.go", "/abs/path.go", "go/internal/ok.go"}
	got := Judge(in, Config{MaxFiles: 5})
	if got.Size.DeclaredFiles != 1 {
		t.Errorf("declared files = %d, want 1 usable path", got.Size.DeclaredFiles)
	}
}

func TestJudge_AnInterfaceEntryNeedsAKnownPrefixAndAValue(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		entries []string
		want    int
	}{
		"unknown prefix":  {[]string{"func:Foo()"}, 0},
		"no prefix":       {[]string{"internal/itemgate.Judge"}, 0},
		"empty value":     {[]string{"go:", "cli:   "}, 0},
		"each known one":  {[]string{"go:a.B", "cli:evolve x", "policy:a.b", "signal:A_B", "file:docs/x.md#1"}, 5},
		"mixed with junk": {[]string{"go:a.B", "junk", "policy:"}, 1},
	}
	for name, c := range cases {
		in := codeInput()
		in.Interface = c.entries
		if got := Judge(in, Config{MaxFiles: 5}).Spec.InterfaceEntries; got != c.want {
			t.Errorf("%s: interface entries = %d, want %d", name, got, c.want)
		}
	}
}

func TestJudge_ACodeItemNeedsAnEntryThatIsNotAFile(t *testing.T) {
	t.Parallel()
	in := codeInput()
	in.Interface = []string{"file:docs/architecture/throughput-t4b.md#7"}
	if got := Judge(in, Config{MaxFiles: 5}); !slices.Equal(got.Spec.Reasons, []string{ReasonNoInterface}) {
		t.Errorf("code item with only a file entry: reasons = %v, want %s", got.Spec.Reasons, ReasonNoInterface)
	}
	in.IsDocument = true
	if got := Judge(in, Config{MaxFiles: 5}); got.Spec.WouldSendBack {
		t.Errorf("document item with one file entry = %+v, want a pass", got.Spec)
	}
}

func TestJudge_ADocumentItemWithNoEntryStillFails(t *testing.T) {
	t.Parallel()
	in := codeInput()
	in.IsDocument = true
	in.Interface = nil
	if got := Judge(in, Config{MaxFiles: 5}); !slices.Equal(got.Spec.Reasons, []string{ReasonNoInterface}) {
		t.Errorf("document item with no entry: reasons = %v, want %s", got.Spec.Reasons, ReasonNoInterface)
	}
}

func TestJudge_TheCardPathsCountBeforeTheItemPaths(t *testing.T) {
	t.Parallel()
	in := codeInput()
	in.CardFiles = filesNamed(2)
	in.ItemFiles = filesNamed(4)
	got := Judge(in, Config{MaxFiles: 5})
	if got.Size.DeclaredFiles != 2 || got.Size.Source != SourceCard {
		t.Errorf("size = %+v, want 2 files from the card", got.Size)
	}
}

func TestJudge_WithNoUsableCardPathTheItemPathsCount(t *testing.T) {
	t.Parallel()
	in := codeInput()
	in.CardFiles = []string{"main.go", "../x.go"}
	in.ItemFiles = filesNamed(4)
	got := Judge(in, Config{MaxFiles: 5})
	if got.Size.DeclaredFiles != 4 || got.Size.Source != SourceItem {
		t.Errorf("size = %+v, want 4 files from the item", got.Size)
	}
}

func TestJudge_WithNoUsablePathAnywhereTheSpecRuleReportsNoFiles(t *testing.T) {
	t.Parallel()
	in := codeInput()
	in.CardFiles = nil
	in.ItemFiles = []string{"main.go"}
	got := Judge(in, Config{MaxFiles: 5})
	if got.Size.DeclaredFiles != 0 || got.Size.Source != SourceItem {
		t.Errorf("size = %+v, want 0 files from the item", got.Size)
	}
	if !slices.Equal(got.Spec.Reasons, []string{ReasonNoFiles}) {
		t.Errorf("spec reasons = %v, want %s", got.Spec.Reasons, ReasonNoFiles)
	}
}

func TestJudge_ACardWithNoItemIsNotASpecFailureAndTheSizeRuleJudgesTheCard(t *testing.T) {
	t.Parallel()
	in := Input{CardFiles: filesNamed(6)}
	got := Judge(in, Config{MaxFiles: 5})
	if got.Spec.ItemFound || got.Spec.WouldSendBack || !slices.Equal(got.Spec.Reasons, []string{ReasonItemNotFound}) {
		t.Errorf("spec = %+v, want item_found=false, no send back and %s", got.Spec, ReasonItemNotFound)
	}
	if !got.Size.WouldSendBack || got.Size.DeclaredFiles != 6 || got.Size.Source != SourceCard {
		t.Errorf("size = %+v, want the card judged alone", got.Size)
	}
}

func TestJudge_ReturnsFreshSlicesForEachCall(t *testing.T) {
	t.Parallel()
	first := Judge(Input{ItemFound: true}, Config{MaxFiles: 5})
	first.Spec.Reasons[0] = "mutated"
	second := Judge(Input{ItemFound: true}, Config{MaxFiles: 5})
	if second.Spec.Reasons[0] == "mutated" {
		t.Error("Judge shares its reason slice across calls")
	}
}

func TestDecision_CarriesTheSpecAndTheSizeVerdictsIndependently(t *testing.T) {
	t.Parallel()
	in := codeInput()
	in.Interface = nil
	in.CardFiles = filesNamed(6)
	var got Decision = Judge(in, Config{MaxFiles: 5})
	if !got.Spec.WouldSendBack || !got.Size.WouldSendBack {
		t.Errorf("decision = %+v, want both verdicts to send back", got)
	}
	if !slices.Equal(got.Spec.Reasons, []string{ReasonNoInterface}) || !slices.Equal(got.Size.Reasons, []string{ReasonOverCap}) {
		t.Errorf("decision = %+v, want spec %s and size %s", got, ReasonNoInterface, ReasonOverCap)
	}
}

func TestSizeDecision_NamesTheCountTheSourceAndTheCap(t *testing.T) {
	t.Parallel()
	in := codeInput()
	in.CardFiles = nil
	in.ItemFiles = filesNamed(2)
	var got SizeDecision = Judge(in, Config{MaxFiles: 7}).Size
	if got.DeclaredFiles != 2 || got.Source != SourceItem || got.Cap != 7 || got.WouldSendBack {
		t.Errorf("size = %+v, want 2 files from %s under cap 7 and a pass", got, SourceItem)
	}
}

func TestSpecDecision_ReportsAnItemThatIsNotFound(t *testing.T) {
	t.Parallel()
	in := codeInput()
	in.ItemFound = false
	var got SpecDecision = Judge(in, Config{MaxFiles: 5}).Spec
	if got.ItemFound || !slices.Equal(got.Reasons, []string{ReasonItemNotFound}) {
		t.Errorf("spec = %+v, want item not found with only %s", got, ReasonItemNotFound)
	}
}

func TestDefaultMaxFiles_IsFive(t *testing.T) {
	t.Parallel()
	if DefaultMaxFiles != 5 {
		t.Errorf("DefaultMaxFiles = %d, want 5", DefaultMaxFiles)
	}
}

func TestInterfacePrefixes_AreTheFiveClassesOfTheSpec(t *testing.T) {
	t.Parallel()
	want := []string{"go:", "cli:", "policy:", "signal:", "file:"}
	if got := InterfacePrefixes(); !slices.Equal(got, want) {
		t.Errorf("InterfacePrefixes = %v, want %v", got, want)
	}
}

func TestNonTestFilesImportNothingButTheStandardLibraryAndTriagedecision(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, spec := range parsed.Imports {
			path, _ := strconv.Unquote(spec.Path.Value)
			if strings.Contains(strings.SplitN(path, "/", 2)[0], ".") && !strings.HasSuffix(path, "/go/internal/triagedecision") {
				t.Errorf("%s imports %s; the decider may import only triagedecision", file, path)
			}
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("no non-test file was checked")
	}
}
