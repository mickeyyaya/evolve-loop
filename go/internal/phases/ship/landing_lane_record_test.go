package ship

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
)

func laneRecordDir(plane string) string {
	return filepath.Join(paths.EvolveDirOf(plane), integration.LocalCIDir)
}

func TestLaneLandingAtLocalWritesALaneRecord(t *testing.T) {
	t.Parallel()
	opts, _, s, res := scriptedHubLanding(t, "")

	if err := s.land(""); err != nil {
		t.Fatalf("land: %v\n%s", err, strings.Join(res.Logs, "\n"))
	}

	raw, err := os.ReadFile(integration.VerdictPath(laneRecordDir(opts.ProjectRoot), pinHead))
	if err != nil {
		t.Fatalf("no lane record of the landed commit: %v", err)
	}
	var rec integration.VerdictRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		t.Fatal(err)
	}
	if rec.Profile != integration.LaneProfile || rec.Verdict != integration.Green || rec.Commit != pinHead || len(rec.Tiers) != 1 || rec.Tiers[0].Name != integration.LaneFloorTier || !rec.Tiers[0].Green {
		t.Errorf("record = %+v, want a green lane record of %s with the tier of the ship floor", rec, pinHead)
	}
}

func TestLaneLandingAtLocalKeepsARecordThatExists(t *testing.T) {
	t.Parallel()
	opts, _, s, res := scriptedHubLanding(t, "")
	dir := laneRecordDir(opts.ProjectRoot)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := integration.VerdictPath(dir, pinHead)
	if err := os.WriteFile(path, []byte("{\"kept\":true}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := s.land(""); err != nil {
		t.Fatalf("land: %v\n%s", err, strings.Join(res.Logs, "\n"))
	}

	if got, _ := os.ReadFile(path); string(got) != "{\"kept\":true}\n" {
		t.Errorf("the landing replaced the record: %q", got)
	}
}

func TestLaneLandingAtLocalWarnsWhenTheLaneRecordCannotBeWritten(t *testing.T) {
	t.Parallel()
	opts, _, s, res := scriptedHubLanding(t, "")
	if err := os.MkdirAll(paths.EvolveDirOf(opts.ProjectRoot), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(laneRecordDir(opts.ProjectRoot), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	if err := s.land(""); err != nil {
		t.Fatalf("land: %v: a landed lane must not fail for its record", err)
	}

	if !containsLog(*res, "lane record") || res.CommitSHA != pinHead {
		t.Errorf("CommitSHA=%q logs=%q, want the landed commit and a WARN about the lane record", res.CommitSHA, res.Logs)
	}
}

func TestLaneLandingAtLocalWritesNoLaneRecordWhenTheFastForwardFails(t *testing.T) {
	t.Parallel()
	opts, r, s, _ := scriptedHubLanding(t, "")
	r.on("-C "+opts.ProjectRoot+" merge --ff-only "+pinHead, scriptedCall{exit: 128})

	if err := s.land(""); err == nil {
		t.Fatal("land succeeded")
	}

	if _, err := os.Stat(integration.VerdictPath(laneRecordDir(opts.ProjectRoot), pinHead)); err == nil {
		t.Error("a lane record exists for a commit that did not land")
	}
}

func TestLaneLandingAtLocalDryRunWritesNoLaneRecord(t *testing.T) {
	t.Parallel()
	opts, _, s, res := scriptedHubLanding(t, "")
	opts.DryRun = true

	if err := s.land(""); err != nil {
		t.Fatalf("land: %v\n%s", err, strings.Join(res.Logs, "\n"))
	}

	if _, err := os.Stat(integration.VerdictPath(laneRecordDir(opts.ProjectRoot), pinHead)); err == nil {
		t.Error("a dry run wrote a lane record of a commit that never landed")
	}
}

func TestLaneLandingAtGithubWritesNoLaneRecord(t *testing.T) {
	t.Parallel()
	opts, _, s, res := scriptedLanding(t, false)

	if err := s.land(""); err != nil {
		t.Fatalf("land: %v\n%s", err, strings.Join(res.Logs, "\n"))
	}

	if _, err := os.Stat(laneRecordDir(opts.ProjectRoot)); err == nil {
		t.Error("a lane record directory exists after a github landing")
	}
}
