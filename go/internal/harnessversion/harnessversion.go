// Package harnessversion gives the version of the judge surface of the loop eval.
// See docs/architecture/packages/internal-harnessversion.md.
package harnessversion

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/gitexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/guards"
)

var metricReaderDirs = []string{
	"go/internal/lanetime",
	"go/internal/pipelinerates",
	"go/internal/qualitypanel",
	"go/internal/wavemeasure",
	"go/internal/stagescore",
}

const regularBlobModePrefix = "100"

func Of(root string) (string, error) {
	listing, err := gitexec.Default(root).Output(context.Background(), "ls-tree", "-r", "-z", "HEAD")
	if err != nil {
		return "", fmt.Errorf("harness version: %w", err)
	}
	digest := sha256.New()
	for _, record := range strings.Split(listing, "\x00") {
		meta, path, _ := strings.Cut(record, "\t")
		fields := strings.Fields(meta)
		if len(fields) == 3 && strings.HasPrefix(fields[0], regularBlobModePrefix) && isJudgeFile(path) {
			fmt.Fprintf(digest, "%s\x00%s\n", path, fields[2])
		}
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}

func isJudgeFile(rel string) bool {
	return guards.ClassOf(rel) == guards.AuditVerdictGuarantee || inMetricReaders(rel)
}

func inMetricReaders(rel string) bool {
	for _, dir := range metricReaderDirs {
		if rel == dir || strings.HasPrefix(rel, dir+"/") {
			return true
		}
	}
	return false
}
