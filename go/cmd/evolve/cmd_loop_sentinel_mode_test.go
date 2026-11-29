package main

import "testing"

func TestObserveMode_OnlyTheFullModeReadsTheFullScope(t *testing.T) {
	t.Parallel()
	cases := map[observeMode]readScope{observeLight: readLight, observeFull: readFull, observePrime: readLight}
	for mode, want := range cases {
		if got := mode.scope(); got != want {
			t.Fatalf("mode %d reads scope %d, want %d", mode, got, want)
		}
	}
}

func TestTickMode_EveryTenthTickIsFull(t *testing.T) {
	t.Parallel()
	for tick := 1; tick <= 2*sentinelFullEvery; tick++ {
		want := observeLight
		if tick%sentinelFullEvery == 0 {
			want = observeFull
		}
		if got := tickMode(tick); got != want {
			t.Fatalf("tick %d mode %d, want %d", tick, got, want)
		}
	}
}
