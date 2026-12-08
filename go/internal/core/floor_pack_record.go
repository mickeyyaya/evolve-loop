package core

import (
	"context"
)

type recordedPack struct {
	run    RepoContractPackFn
	digest func(changed []string) string
	key    keyFn
}

func RecordedRepoContractFloorChecks(run RepoContractPackFn, digest func(changed []string) string) BuildFloorCheckFn {
	return recordedPack{run: run, digest: digest, key: ReceiptTreeKey}.check
}

func (r recordedPack) check(ctx context.Context, in ReviewInput) []string {
	obs := &packObserver{in: in, key: r.key, digest: r.digest}
	if ctx.Err() != nil {
		obs.skip = causeParentEnd
		obs.record(ctx, tierPack, FloorPackReceiptFile)
		return nil
	}
	lines := FailOpen("repo-contract", RepoContractFloorJudge(obs.wrap(r.run)))(ctx, in)
	obs.record(ctx, tierPack, FloorPackReceiptFile)
	return lines
}
