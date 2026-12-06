package incidentkb_test

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/incidentkb"
)

func sampleCauseDoc(status, ruledOut, proof string) string {
	return "---\n" +
		"schema: incident-retro/1\n" +
		"id: 2026-11-29-wave-194-retrospective\n" +
		"title: wave 194 stopped on a shared verify-lock fault\n" +
		"wave: 194\n" +
		"window: {from: \"2026-11-29T08:00:00Z\", to: \"2026-11-29T20:00:00Z\"}\n" +
		"trigger: {kind: brake, step: A4, ev: src-01}\n" +
		"status: scoped\n" +
		"records: []\n" +
		"scope: {events: 0, mapped: 0, excluded: 0, unmapped: 0}\n" +
		"causes:\n" +
		"  - id: C1\n" +
		"    class: host-state-test\n" +
		"    claim: \"the build floor reads the host cache\"\n" +
		"    status: " + status + "\n" +
		"    deciding_step: \"plan review\"\n" +
		"    executing_step: \"build floor\"\n" +
		ruledOut +
		proof +
		"---\n\n# wave 194 stopped on a shared verify-lock fault\n"
}

func testDigestHex(body string) string {
	sum := sha256.Sum256([]byte(body))
	return hex.EncodeToString(sum[:])
}

func TestCheck_AConfirmedCauseWithNoProofFails(t *testing.T) {
	t.Parallel()
	const id = "2026-11-29-wave-194-retrospective"
	ruled := "    ruled_out: [{alt: \"disk was full\", ev: src-02}]\n"

	noProof := sampleCauseDoc("confirmed", ruled, "")
	if probs := incidentkb.CheckRetroBytes(id, []byte(noProof)); !anyContains(probs, "C1") || !anyContains(probs, "proof") {
		t.Errorf("confirmed cause with no proof: got %v, want problem naming C1 and proof", probs)
	}

	d := testDigestHex("out\n")
	allRed := "    proof:\n      kind: red-first\n      runs:\n" +
		"        - {tree: 0000000000000000000000000000000000000001, cmd: \"sh probe.sh\", exit: 1, out_sha256: " + d + ", ev: src-01}\n" +
		"        - {tree: 0000000000000000000000000000000000000002, cmd: \"sh probe.sh\", exit: 1, out_sha256: " + d + ", ev: src-02}\n" +
		"        - {tree: 0000000000000000000000000000000000000003, cmd: \"sh probe.sh\", exit: 1, out_sha256: " + d + ", ev: src-03}\n"
	if probs := incidentkb.CheckRetroBytes(id, []byte(sampleCauseDoc("confirmed", ruled, allRed))); !anyContains(probs, "C1") {
		t.Errorf("confirmed cause with all-red runs: got %v, want problem naming C1", probs)
	}

	valid := strings.Replace(allRed, "0000000000000000000000000000000000000002, cmd: \"sh probe.sh\", exit: 1", "0000000000000000000000000000000000000002, cmd: \"sh probe.sh\", exit: 0", 1)
	if probs := incidentkb.CheckRetroBytes(id, []byte(sampleCauseDoc("confirmed", ruled, valid))); len(probs) != 0 {
		t.Errorf("confirmed cause with valid red-first proof: got %v, want none", probs)
	}
}

func TestCheck_ACauseWithNoRuledOutAlternativeFails(t *testing.T) {
	t.Parallel()
	const id = "2026-11-29-wave-194-retrospective"
	for _, status := range []string{"hypothesis", "inconclusive"} {
		doc := sampleCauseDoc(status, "    ruled_out: []\n", "")
		probs := incidentkb.CheckRetroBytes(id, []byte(doc))
		if !anyContains(probs, "C1") || !anyContains(probs, "ruled_out") {
			t.Errorf("status %s with empty ruled_out: got %v, want problem naming C1 and ruled_out", status, probs)
		}
	}
	withAlt := sampleCauseDoc("hypothesis", "    ruled_out: [{alt: \"disk was full\", ev: src-02}]\n", "")
	if probs := incidentkb.CheckRetroBytes(id, []byte(withAlt)); len(probs) != 0 {
		t.Errorf("hypothesis with ruled_out alternative: got %v, want none", probs)
	}
}

func TestRetroCause_ValidationVariants(t *testing.T) {
	t.Parallel()
	const id = "2026-11-29-wave-194-retrospective"
	d := testDigestHex("out\n")
	ruled := "    ruled_out: [{alt: \"disk was full\", ev: src-02}]\n"

	ctrlValid := "    proof:\n      kind: controlled-rerun\n      factor: \"GOCACHE=/tmp/fresh\"\n      runs:\n" +
		"        - {tree: 0000000000000000000000000000000000000001, cmd: \"sh -c \\\"echo \\\\\\\"hi: there\\\\\\\"\\\"\", exit: 1, out_sha256: " + d + ", ev: src-01}\n" +
		"        - {tree: 0000000000000000000000000000000000000001, cmd: \"sh probe.sh\", exit: 0, out_sha256: " + d + ", ev: src-02}\n"
	if probs := incidentkb.CheckRetroBytes(id, []byte(sampleCauseDoc("confirmed", ruled, ctrlValid))); len(probs) != 0 {
		t.Errorf("valid controlled-rerun proof: got %v", probs)
	}
	if probs := incidentkb.CheckRetroBytes(id, []byte(sampleCauseDoc("refuted", ruled, ""))); len(probs) != 0 {
		t.Errorf("refuted cause: got %v", probs)
	}

	twoRuns := "    proof: {kind: red-first, runs: [{tree: abcdef1, cmd: x, exit: 1, out_sha256: " + d + ", ev: src-01}, {tree: abcdef2, cmd: x, exit: 0, out_sha256: " + d + ", ev: src-02}]}\n"
	ctrlBad := "    proof: {kind: controlled-rerun, factor: \"\", runs: [{tree: abcdef1, cmd: x, exit: 0, out_sha256: " + d + ", ev: src-01}]}\n"
	ctrlBothFail := "    proof: {kind: controlled-rerun, factor: \"F=1\", runs: [{tree: abcdef1, cmd: x, exit: 0, out_sha256: " + d + ", ev: src-01}, {tree: abcdef1, cmd: x, exit: 1, out_sha256: " + d + ", ev: src-02}]}\n"
	badKind := "    proof: {kind: guesswork, runs: [{tree: abcdef1, cmd: x, exit: 0, out_sha256: nothex, ev: src-01}]}\n"
	badHash := "    proof: {kind: red-first, runs: [{tree: abcdef1, cmd: x, exit: 1, out_sha256: " + strings.Repeat("z", 64) + ", ev: src-01}, {tree: abcdef2, cmd: x, exit: 0, out_sha256: " + d + ", ev: src-02}, {tree: abcdef3, cmd: x, exit: 1, out_sha256: " + d + ", ev: src-03}]}\n"

	for name, doc := range map[string]string{
		"two runs":         sampleCauseDoc("confirmed", ruled, twoRuns),
		"ctrl missing":     sampleCauseDoc("confirmed", ruled, ctrlBad),
		"ctrl wrong exits": sampleCauseDoc("confirmed", ruled, ctrlBothFail),
		"bad kind":         sampleCauseDoc("confirmed", ruled, badKind),
		"bad hash":         sampleCauseDoc("confirmed", ruled, badHash),
		"bad status":       sampleCauseDoc("guessed", ruled, ""),
		"empty ruled item": sampleCauseDoc("hypothesis", "    ruled_out: [{alt: \"\", ev: src-01}]\n", ""),
		"missing id":       strings.Replace(sampleCauseDoc("hypothesis", ruled, ""), "id: C1", "id: \"\"", 1),
	} {
		if probs := incidentkb.CheckRetroBytes(id, []byte(doc)); len(probs) == 0 {
			t.Errorf("%s: expected validation failure, got none", name)
		}
	}

	emptyCauses := strings.Replace(retroFixtureDoc, "\n---\n", "\ncauses:\n---\n", 1)
	if probs := incidentkb.CheckRetroBytes(id, []byte(emptyCauses)); len(probs) != 0 {
		t.Errorf("empty causes block: got %v", probs)
	}
	emptyFields := sampleCauseDoc("hypothesis", "    ruled_out:\n", "    proof:\n")
	if probs := incidentkb.CheckRetroBytes(id, []byte(emptyFields)); !anyContains(probs, "ruled_out") {
		t.Errorf("empty ruled_out and proof blocks: got %v", probs)
	}
	if _, err := incidentkb.ParseRetro([]byte("---\nschema: incident-retro/1\n\"a\\\"b\": \"c:d\"\n---\n")); err != nil {
		t.Errorf("escaped quote key: %v", err)
	}
}

func TestRetroCause_DecodeErrorsAndUpdate(t *testing.T) {
	t.Parallel()
	const id = "2026-11-29-wave-194-retrospective"
	for name, doc := range map[string]string{
		"causes not seq":     "---\nschema: incident-retro/1\ncauses: bad\n---\n",
		"cause not map":      "---\nschema: incident-retro/1\ncauses: [bad]\n---\n",
		"cause id not str":   "---\nschema: incident-retro/1\ncauses:\n  - id: [C1]\n---\n",
		"ruled_out not seq":  "---\nschema: incident-retro/1\ncauses:\n  - id: C1\n    ruled_out: bad\n---\n",
		"ruled_out bad item": "---\nschema: incident-retro/1\ncauses:\n  - id: C1\n    ruled_out: [bad]\n---\n",
		"proof not map":      "---\nschema: incident-retro/1\ncauses:\n  - id: C1\n    proof: bad\n---\n",
		"proof kind not str": "---\nschema: incident-retro/1\ncauses:\n  - id: C1\n    proof: {kind: [a]}\n---\n",
		"runs not seq":       "---\nschema: incident-retro/1\ncauses:\n  - id: C1\n    proof: {kind: red-first, runs: bad}\n---\n",
		"run not map":        "---\nschema: incident-retro/1\ncauses:\n  - id: C1\n    proof: {kind: red-first, runs: [bad]}\n---\n",
		"run exit not int":   "---\nschema: incident-retro/1\ncauses:\n  - id: C1\n    proof: {kind: red-first, runs: [{exit: nope}]}\n---\n",
	} {
		if _, err := incidentkb.ParseRetro([]byte(doc)); err == nil {
			t.Errorf("%s: ParseRetro succeeded, want error", name)
		}
	}

	d := testDigestHex("out\n")
	doc := "---\nschema: incident-retro/1\nid: " + id + "\ntitle: t\nwave: 194\nwindow: {from: \"2026-11-29T08:00:00Z\", to: \"2026-11-29T20:00:00Z\"}\ntrigger: {kind: brake, step: A4, ev: src-01}\nstatus: scoped\nrecords: []\nscope: {events: 0, mapped: 0, excluded: 0, unmapped: 0}\ncauses:\n  # comment\n  - id: C0\n    status: hypothesis\n    ruled_out: [{alt: a, ev: src-01}]\n  - id: C1\n    # inside C1\n    ruled_out:\n    proof:\n      kind: red-first\n      runs: []\n    claim: \"c1\"\n    ruled_out: [{alt: b, ev: src-02}]\nother: ok\n---\nbody\n"
	proof := incidentkb.RetroProof{
		Kind:   incidentkb.ProofControlledRerun,
		Factor: "GOCACHE=/tmp/x",
		Runs: []incidentkb.RetroProofRun{
			{Tree: "0000001", Cmd: "sh a.sh", Exit: 1, OutSHA256: d, Ev: "src-01"},
			{Tree: "0000001", Cmd: "sh a.sh", Exit: 0, OutSHA256: d, Ev: "src-02"},
		},
	}
	updated, err := incidentkb.UpdateRetroCauseProof([]byte(doc), "C1", incidentkb.CauseConfirmed, proof)
	if err != nil {
		t.Fatalf("UpdateRetroCauseProof: %v", err)
	}
	if probs := incidentkb.CheckRetroBytes(id, updated); len(probs) != 0 {
		t.Errorf("CheckRetroBytes after UpdateRetroCauseProof: %v\n%s", probs, updated)
	}
	if !strings.Contains(string(updated), "factor: \"GOCACHE=/tmp/x\"") || !strings.Contains(string(updated), "other: ok") {
		t.Errorf("updated doc missing factor or trailing key:\n%s", updated)
	}
	firstUpdated, err := incidentkb.UpdateRetroCauseProof(updated, "C0", incidentkb.CauseConfirmed, proof)
	if err != nil || !strings.Contains(string(firstUpdated), "id: C0\n    status: confirmed") {
		t.Errorf("UpdateRetroCauseProof on first cause: %v\n%s", err, firstUpdated)
	}
	if _, err := incidentkb.UpdateRetroCauseProof([]byte(doc), "C1", "bogus", proof); err == nil {
		t.Error("expected invalid status error")
	}
	if _, err := incidentkb.UpdateRetroCauseProof([]byte("# no fm"), "C1", incidentkb.CauseConfirmed, proof); err == nil {
		t.Error("expected parse error")
	}
	if _, err := incidentkb.UpdateRetroCauseProof([]byte(doc), "C9", incidentkb.CauseConfirmed, proof); err == nil {
		t.Error("expected missing cause error")
	}
}
