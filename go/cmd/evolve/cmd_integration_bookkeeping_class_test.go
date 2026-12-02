package main

import (
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/dossier"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
)

func TestBookkeepingIsAReviewClassThatCoversOnlyCloseoutPaths(t *testing.T) {
	t.Parallel()
	covers, ok := reviewClasses[closeoutClass]
	if !ok {
		t.Fatalf("%s is not in reviewClasses, so record --class %s refuses a closeout unit", closeoutClass, closeoutClass)
	}
	if !covers([]string{dossier.Home + "/cycle-1.json"}) || covers([]string{".evolve/inbox/item.json"}) {
		t.Error("the class must cover a dossier path and must not cover an inbox path")
	}
	bind := classBinder(closeoutClass)
	if _, err := bind(integration.Evidence{Commits: []string{"a"}, Paths: []string{dossier.Home + "/cycle-1.json"}}); err != nil {
		t.Errorf("classBinder refused a closeout path: %v", err)
	}
	if _, err := bind(integration.Evidence{Commits: []string{"a"}, Paths: []string{".evolve/inbox/item.json"}}); err == nil {
		t.Error("classBinder bound an inbox path under the bookkeeping class")
	}
}
