package inboxcmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"

	"github.com/mickeyyaya/evolve-loop/go/internal/atomicwrite"
)

const curatorSeenFile = "inbox-curator-seen.json"

func (r *curatorRun) loadSeen() map[string]string {
	raw, err := os.ReadFile(filepath.Join(r.req.root, ".evolve", curatorSeenFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		fmt.Fprintf(r.stderr, "inbox curate: WARN read the seen file %s: %v; every judgment proposal is published again\n", curatorSeenFile, err)
		return nil
	}
	var seen map[string]string
	if err := json.Unmarshal(raw, &seen); err != nil {
		fmt.Fprintf(r.stderr, "inbox curate: WARN the seen file %s does not decode (%v); every judgment proposal is published again\n", curatorSeenFile, err)
		return nil
	}
	return seen
}

func (r *curatorRun) saveSeen(prior, next map[string]string) {
	if maps.Equal(prior, next) {
		return
	}
	if err := atomicwrite.JSON(filepath.Join(r.req.root, ".evolve", curatorSeenFile), next); err != nil {
		fmt.Fprintf(r.stderr, "inbox curate: WARN write the seen file %s: %v; the next run publishes the judgment proposals again\n", curatorSeenFile, err)
	}
}
