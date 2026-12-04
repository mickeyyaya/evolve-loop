package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIntegrationBatchLocalPrintsTheMessageOfEachRedTest(t *testing.T) {
	t.Parallel()
	j := newLocalJourney(t, localPolicy)
	j.pr(t, 1, "docs: a", "a.md", "a\n")
	if rc, _, errb := j.run("record-pr", "--pr", "1", "--class", "docs-review"); rc != 0 {
		t.Fatalf("record-pr: rc=%d %s", rc, errb)
	}
	alpha := "--- FAIL: TestAlpha (0.00s)\n    alpha_test.go:11: alpha wanted 1 got 2\nFAIL\nFAIL\tgithub.com/x/y/alpha\t0.2s\n"
	beta := "--- FAIL: TestBeta (0.00s)\n    beta_test.go:21: beta wanted x got y\nFAIL\nFAIL\tgithub.com/x/y/beta\t0.3s\n"
	passing := "ok  \tgithub.com/x/y/quiet-passing-package\t0.5s\n"
	redOutput := strings.Repeat(passing, 150) + alpha + strings.Repeat(passing, 150) + beta + strings.Repeat(passing, 150)
	j.env.Run = func(_ context.Context, dir string, _ ...string) (string, int, error) {
		if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "a.md")); err != nil {
			return "", 0, nil
		}
		return redOutput, 1, nil
	}

	rc, out, errb := j.run("batch")

	if rc == 0 {
		t.Fatalf("batch rc=0 out=%q err=%q; want the red PR ejected with a failing exit", out, errb)
	}
	seen := out + errb
	for _, want := range []string{"alpha_test.go:11: alpha wanted 1 got 2", "beta_test.go:21: beta wanted x got y"} {
		if !strings.Contains(seen, want) {
			t.Errorf("the batch printed no %q:\n%s", want, seen)
		}
	}
	if strings.Contains(seen, "quiet-passing-package") {
		t.Errorf("the batch printed the lines of passing packages:\n%s", seen)
	}
}
