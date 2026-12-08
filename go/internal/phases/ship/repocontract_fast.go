package ship

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"slices"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/repocontract"
)

func FastSelections(changed []string) []repocontract.TestSelection {
	return selectionsWhere(changed, func(pkg string) bool { return !repocontract.HeavyPackage(pkg) })
}

func HeavySelections(changed []string) []repocontract.TestSelection {
	return selectionsWhere(changed, repocontract.HeavyPackage)
}

func selectionsWhere(changed []string, keep func(pkg string) bool) []repocontract.TestSelection {
	return slices.DeleteFunc(repoContractSelectionsFor(changed), func(s repocontract.TestSelection) bool { return !keep(s.Package) })
}

func RunRepoContractFastPack(ctx context.Context, projectRoot, root string, changed []string) (reds []string, diagnostic string, err error) {
	test := func(ctx context.Context, moduleDir string, out packLog) packOutcome {
		whole := runRepoContractPackages(ctx, moduleDir, out, repoContractPackages)
		return whole.merged(goTestJSONFn(ctx, moduleDir, out, repoContractSelectionArgs(FastSelections(changed))))
	}
	return runRecordedPack(ctx, nil, root, test, os.Stderr)
}

func PackSelectionDigest(changed []string) string {
	var b strings.Builder
	b.WriteString(strings.Join(repoContractPackages, "\n"))
	for _, s := range repoContractSelectionsFor(changed) {
		tests := slices.Clone(s.Tests)
		slices.Sort(tests)
		b.WriteString("\n" + s.Package + ":" + strings.Join(tests, ","))
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}
