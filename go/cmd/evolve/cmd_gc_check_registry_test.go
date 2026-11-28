package main

import "testing"

func TestCoreVerbOf_GCCheckIsNotWrapped(t *testing.T) {
	t.Parallel()
	if _, ok := coreVerbOf("gc", []string{"check", "--json"}); ok {
		t.Errorf("coreVerbOf(gc check) must return false so json is not wrapped")
	}
}
