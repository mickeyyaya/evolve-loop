package looppreflight

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCachedCLIVersion_ReadsWhatTheWriterOfTheCacheSaved(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := saveVersionCache(filepath.Join(dir, VersionCacheFile), map[string]string{"claude": "2.3.16", "codex": ""}); err != nil {
		t.Fatal(err)
	}
	if got, ok := CachedCLIVersion(dir, "claude"); !ok || got != "2.3.16" {
		t.Fatalf("got %q %v, want 2.3.16 true", got, ok)
	}
	if _, ok := CachedCLIVersion(dir, "codex"); ok {
		t.Fatal("an empty version must be absent")
	}
	if _, ok := CachedCLIVersion(dir, "agy"); ok {
		t.Fatal("a binary with no entry must be absent")
	}
}

func TestCachedCLIVersion_AMissingOrMalformedCacheIsAbsent(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if _, ok := CachedCLIVersion(dir, "claude"); ok {
		t.Fatal("no cache file must be absent")
	}
	if err := os.WriteFile(filepath.Join(dir, VersionCacheFile), []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := CachedCLIVersion(dir, "claude"); ok {
		t.Fatal("a malformed cache must be absent")
	}
}
