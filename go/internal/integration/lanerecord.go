package integration

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"
)

const (
	LaneProfile   = "lane"
	LocalCIDir    = "local-ci"
	LaneFloorTier = "ship-floor"
)

func WriteLaneRecord(dir, commit string, tiers []TierResult, at time.Time) (bool, error) {
	if err := fullObjectID(commit); err != nil {
		return false, err
	}
	if len(tiers) == 0 {
		return false, fmt.Errorf("integration: the lane record of %s has no tier", commit)
	}
	for _, tier := range tiers {
		if !tier.Green {
			return false, fmt.Errorf("integration: the lane record of %s holds the red tier %s", commit, tier.Name)
		}
	}
	rec := VerdictRecord{Schema: LocalCISchema, Commit: commit, Profile: LaneProfile, Verdict: Green, Tiers: tiers, FinishedAt: at.UTC()}
	err := publishVerdict(dir, rec, os.Link)
	if errors.Is(err, fs.ErrExist) {
		return false, nil
	}
	return err == nil, err
}
