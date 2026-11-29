package gotreeskip

import "testing"

func TestSkipDir_NamesTheExportedPredicate(t *testing.T) {
	t.Parallel()
	if !SkipDir("vendor") || SkipDir("cmd") {
		t.Error("SkipDir must skip vendor and keep a normal directory")
	}
}
