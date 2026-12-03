package inboxcurator

import (
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"strings"
)

func (p Proposal) SeenKey() string {
	return strings.Join([]string{string(p.Kind), p.ID, p.Target}, "\x00")
}

func (p Proposal) Digest() string {
	sum := sha256.Sum256([]byte(strings.Join(append([]string{p.Reason}, p.Evidence...), "\x00")))
	return hex.EncodeToString(sum[:])
}

func IsRepeat(p Proposal, seen map[string]string) bool {
	digest, ok := seen[p.SeenKey()]
	return !p.Deterministic && ok && digest == p.Digest()
}

func Remember(seen map[string]string, proposals []Proposal) map[string]string {
	next := maps.Clone(seen)
	if next == nil {
		next = map[string]string{}
	}
	for _, p := range proposals {
		if !p.Deterministic {
			next[p.SeenKey()] = p.Digest()
		}
	}
	return next
}
