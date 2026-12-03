package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gitexec"
)

func TestLand_BadArgumentsAreUsageErrors(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		args []string
	}{
		{"no flags", nil},
		{"missing --branch", []string{"--patch", "p.patch"}},
		{"neither input", []string{"--branch", "b"}},
		{"both inputs", []string{"--branch", "b", "--patch", "p.patch", "--salvage", "leaf"}},
		{"operand", []string{"--branch", "b", "--patch", "p.patch", "extra"}},
		{"unknown flag", []string{"--branch", "b", "--patch", "p.patch", "--force"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var stdout, stderr bytes.Buffer
			if rc := runLand(c.args, nil, &stdout, &stderr); rc != exitUsage {
				t.Errorf("runLand(%v) = %d, want usage rc %d\n%s", c.args, rc, exitUsage, stderr.String())
			}
		})
	}
}

func TestLand_ExtractUntrackedRefusesEscapesAndOverwrites(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, entry, preexisting, wantErr string
	}{
		{"parent escape", "../escaped.txt", "", "escapes the worktree"},
		{"absolute path", "/tmp/abs.txt", "", "escapes the worktree"},
		{"existing file kept", "kept.txt", "original\n", "exists"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := filepath.Join(t.TempDir(), "wt")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if c.preexisting != "" {
				if err := os.WriteFile(filepath.Join(dir, c.entry), []byte(c.preexisting), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			archive := writeLandTestArchive(t, c.entry, "payload\n")
			err := extractUntracked(archive, dir)
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("extractUntracked(%q) err = %v, want one containing %q", c.entry, err, c.wantErr)
			}
			if _, statErr := os.Stat(filepath.Join(filepath.Dir(dir), "escaped.txt")); statErr == nil {
				t.Errorf("an entry was written outside the worktree")
			}
			if c.preexisting != "" {
				if got, _ := os.ReadFile(filepath.Join(dir, c.entry)); string(got) != c.preexisting {
					t.Errorf("existing %s overwritten: %q", c.entry, got)
				}
			}
		})
	}
}

func writeLandTestArchive(t *testing.T, name, content string) string {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(content)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "untracked.tgz")
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLandDiffMismatches_DetectsHunkBodyMismatchEvenWhenNumstatMatches(t *testing.T) {
	t.Parallel()
	wantStats := map[string]landFileStat{"doc.md": {added: "1", deleted: "1"}}
	gotStats := map[string]landFileStat{"doc.md": {added: "1", deleted: "1"}}
	wantBodies := parseDiffHunkBodies("diff --git a/doc.md b/doc.md\n--- a/doc.md\n+++ b/doc.md\n@@ -1,3 +1,3 @@\n head\n-old\n+new\n tail\n")
	gotBodies := parseDiffHunkBodies("diff --git a/doc.md b/doc.md\n--- a/doc.md\n+++ b/doc.md\n@@ -1,3 +1,3 @@\n head\n-different\n+new\n tail\n")

	mismatched := landDiffMismatches(wantStats, wantBodies, gotStats, gotBodies)

	if !slices.Equal(mismatched, []string{"doc.md"}) {
		t.Fatalf("mismatched = %v, want [doc.md]", mismatched)
	}
}

func TestParseDiffHunkBodies_IgnoresShiftedOffsetsContextLinesAndFormatPatchFooter(t *testing.T) {
	t.Parallel()
	patchDiff := "diff --git a/a.txt b/a.txt\n--- a/a.txt\n+++ b/a.txt\n@@ -1,3 +1,3 @@\n ctx\n-old\n+new\n tail\n-- \n2.54.0\n"
	rebuiltDiff := "diff --git a/a.txt b/a.txt\n--- a/a.txt\n+++ b/a.txt\n@@ -5,3 +5,3 @@\n upstream-ctx\n-old\n+new\n tail\n"

	want := parseDiffHunkBodies(patchDiff)
	got := parseDiffHunkBodies(rebuiltDiff)

	if !slices.Equal(want["a.txt"], []string{"-old", "+new"}) {
		t.Fatalf("want = %v, want [-old +new]", want["a.txt"])
	}
	if !slices.Equal(want["a.txt"], got["a.txt"]) {
		t.Fatalf("want %v != got %v", want["a.txt"], got["a.txt"])
	}
}

func TestParseNumstatZ_NormalizesRenamesAndDetectsMissingFiles(t *testing.T) {
	t.Parallel()
	want := parseNumstatZ("0\t0\tempty.txt\x001\t0\tnew.txt\x00malformed-record\x00")
	got := parseNumstatZ("1\t0\t\x00old.txt\x00new.txt\x00")

	if got["new.txt"] != want["new.txt"] {
		t.Fatalf("rename normalized stat = %v, want %v", got["new.txt"], want["new.txt"])
	}
	mismatched := landDiffMismatches(want, nil, got, nil)
	if !slices.Equal(mismatched, []string{"empty.txt"}) {
		t.Fatalf("mismatched = %v, want [empty.txt]", mismatched)
	}
}

func TestParseDiffHunkBodies_CoversDeletionsRenamesQuotesNoNewlineAndMalformedHeaders(t *testing.T) {
	t.Parallel()
	diff := strings.Join([]string{
		`diff --git a/gone.txt b/gone.txt`,
		`--- a/gone.txt`,
		`+++ /dev/null`,
		`@@ malformed`,
		`@@ -1 @@`,
		`@@ -1 +0,0 @@`,
		`-bye`,
		`diff --git "a/tab\tname.txt" "b/tab\tname.txt"`,
		`rename from old.txt`,
		`rename to tab` + "\t" + `name.txt`,
		`--- "a/tab\tname.txt"`,
		`+++ "b/tab\tname.txt"`,
		`@@ -1,2 +1,2 @@`,
		`-first`,
		`\ No newline at end of file`,
		`+first`,
		` ctx`,
		`\ No newline at end of file`,
		`diff --git a/eof.txt b/eof.txt`,
		`--- a/eof.txt`,
		`+++ b/eof.txt`,
		`@@ -1 +1 @@`,
		`-withnl`,
		`+nonl`,
		`\ No newline at end of file`,
	}, "\n")

	bodies := parseDiffHunkBodies(diff)

	if !slices.Equal(bodies["gone.txt"], []string{"-bye"}) {
		t.Fatalf("gone.txt = %v, want [-bye]", bodies["gone.txt"])
	}
	if !slices.Equal(bodies["tab\tname.txt"], []string{"-first", `\ No newline at end of file`, "+first"}) {
		t.Fatalf("quoted path = %v", bodies["tab\tname.txt"])
	}
	if !slices.Equal(bodies["eof.txt"], []string{"-withnl", "+nonl", `\ No newline at end of file`}) {
		t.Fatalf("eof.txt = %v", bodies["eof.txt"])
	}
}

func TestCheckLandRebuildFidelity_ReturnsIOOnReadOrGitCommandErrors(t *testing.T) {
	t.Parallel()
	var stderr bytes.Buffer
	if rc := checkLandRebuildFidelity(context.Background(), gitexec.Default(t.TempDir()), t.TempDir(), filepath.Join(t.TempDir(), "missing.patch"), &stderr); rc != exitIO {
		t.Fatalf("missing patch rc=%d, want %d", rc, exitIO)
	}

	patch := filepath.Join(t.TempDir(), "p.patch")
	if err := os.WriteFile(patch, []byte("diff --git a/a b/a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name   string
		failAt string
	}{
		{"apply numstat fails", "apply"},
		{"diff numstat fails", "--numstat"},
		{"diff text fails", "--no-color"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			wt := gitexec.Git{
				Dir: t.TempDir(),
				Exec: func(_ context.Context, _, _ string, args, _ []string, _ io.Reader, _, errW io.Writer) (int, error) {
					if slices.Contains(args, tc.failAt) && (tc.failAt != "--numstat" || slices.Contains(args, "diff-index")) {
						_, _ = io.WriteString(errW, "boom")
						return 1, errors.New("boom")
					}
					return 0, nil
				},
			}
			var errBuf bytes.Buffer
			if rc := checkLandRebuildFidelity(context.Background(), wt, wt.Dir, patch, &errBuf); rc != exitIO {
				t.Fatalf("%s rc=%d, want %d; stderr=%q", tc.name, rc, exitIO, errBuf.String())
			}
		})
	}
}
