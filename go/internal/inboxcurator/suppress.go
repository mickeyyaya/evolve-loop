package inboxcurator

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/inboxbatch"
)

const keySep = "\x00"

func (p Proposal) Key() string {
	return string(p.Kind) + keySep + p.ID
}

func (p Proposal) Digest() string {
	sum := sha256.Sum256([]byte(strings.Join(append([]string{p.Reason, p.Target}, p.Evidence...), keySep)))
	return hex.EncodeToString(sum[:])
}

func IsRepeat(p Proposal, seen map[string]string) bool {
	digest, ok := seen[p.Key()]
	return !p.Deterministic && ok && digest == p.Digest()
}

func Remember(seen map[string]string, proposals []Proposal, open []inboxbatch.Item) map[string]string {
	live := make(map[string]bool, len(open))
	for _, it := range open {
		live[it.ID] = true
	}
	next := map[string]string{}
	for key, digest := range seen {
		if _, id, _ := strings.Cut(key, keySep); live[id] {
			next[key] = digest
		}
	}
	for _, p := range proposals {
		if !p.Deterministic {
			next[p.Key()] = p.Digest()
		}
	}
	return next
}
