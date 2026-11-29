package docrefs

import "github.com/mickeyyaya/evolve-loop/go/internal/docmd"

func CheckAgainstBase(prefix string, atBase, onDisk func(string) ([]byte, error)) (string, error) {
	return docmd.GrownAgainst(docmd.Authority{Path: prefix + BaselineRelPath, Hint: "fix the cite", AtBase: atBase, OnDisk: onDisk})
}
