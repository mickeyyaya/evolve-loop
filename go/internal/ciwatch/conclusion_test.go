package ciwatch

import "testing"

func TestConclusionVocabularyIsTheGitHubWireValue(t *testing.T) {
	t.Parallel()
	if ConclusionFailure != "failure" || ConclusionSuccess != "success" {
		t.Fatalf("conclusions = %q and %q, want the GitHub values failure and success", ConclusionFailure, ConclusionSuccess)
	}
}
