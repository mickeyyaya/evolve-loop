package core

import "testing"

func TestTriageDropReasons_MissingDecisionFileReturnsNil(t *testing.T) {
	t.Parallel()
	if got := triageDropReasons(t.TempDir()); got != nil {
		t.Errorf("triageDropReasons on missing file = %v, want nil", got)
	}
}
