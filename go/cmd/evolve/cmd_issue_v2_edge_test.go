package main

import "testing"

func TestBuildIncidentResolver_EdgeCasesAndHelpers(t *testing.T) {
	t.Parallel()

	r := buildIncidentResolver(t.TempDir())
	if r.Commit("") || r.Commit("-bad") {
		t.Fatal("empty and flag-prefixed commits must be rejected")
	}
	if r.PR(0) || r.PR(101) {
		t.Fatal("non-positive PR or non-git root PR lookup must return false")
	}
	if r.Test("TestAnything") {
		t.Fatal("missing go directory must fail closed for test resolution")
	}
	if r.Item("") {
		t.Fatal("empty item slug must return false")
	}

	defined := []string{"TestAlpha_Case", "TestBeta"}
	if !resolveTestName(defined, "TestAl*") || resolveTestName(defined, "TestZz*") {
		t.Fatal("wildcard suffix resolution mismatch")
	}
	if !resolveTestName(defined, "TestAlpha_") || resolveTestName(defined, "TestGamma_") {
		t.Fatal("underscore prefix resolution mismatch")
	}
	if !resolveTestName(defined, "TestBeta") || resolveTestName(defined, "TestBet") {
		t.Fatal("exact test name resolution mismatch")
	}

	if !inboxHasSlug([]string{"exact-item.json"}, "exact-item") {
		t.Fatal("exact <slug>.json must match")
	}
	if inboxHasSlug([]string{"not-a-timestamp-exact-item.json"}, "exact-item") {
		t.Fatal("non-timestamp prefix must not match")
	}
}
