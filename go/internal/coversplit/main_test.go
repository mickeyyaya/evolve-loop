package coversplit

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMain_TheShardsParameterPrintsALabelledLineForEachShard(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	shardFile := filepath.Join(dir, "shards")
	if err := os.WriteFile(shardFile, []byte(evolveShardLine+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	code := Main([]string{"-dir", dir, "-shards", shardFile, "m/a", "m/cmd/evolve"}, &out, &errOut)
	want := "m/a\n" +
		"shard=a-j -run=^(Test|Fuzz|Example)(A|B|C|D|E|F|G|H|I|J) m/cmd/evolve\n" +
		"shard=rest -skip=^(Test|Fuzz|Example)(A|B|C|D|E|F|G|H|I|J) m/cmd/evolve\n"
	if code != 0 || out.String() != want {
		t.Fatalf("Main = %d, %q (stderr %q), want %q", code, out.String(), errOut.String(), want)
	}
	out.Reset()
	if code := Main([]string{"-dir", dir, "m/a", "m/cmd/evolve"}, &out, &errOut); code != 0 || out.String() != "m/a m/cmd/evolve\n" {
		t.Fatalf("without -shards the plan is the plan of today: %d, %q", code, out.String())
	}
}

func TestMain_ABadShardFileStopsThePlanAndNamesTheFileAndTheLine(t *testing.T) {
	t.Parallel()
	shardFile := filepath.Join(t.TempDir(), "shards")
	if err := os.WriteFile(shardFile, []byte("# header\n./cmd/evolve a-j ^Test*\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := Main([]string{"-shards", shardFile, "m/cmd/evolve"}, &out, &errOut); code != 1 || out.Len() != 0 || !strings.Contains(errOut.String(), ShardsFile+" line 2") {
		t.Fatalf("Main = %d, stdout %q, stderr %q, want exit 1, no plan and %s line 2 named", code, out.String(), errOut.String(), ShardsFile)
	}
}

func TestMain_AShardFileThatDoesNotExistStopsThePlan(t *testing.T) {
	t.Parallel()
	missing := filepath.Join(t.TempDir(), "no-such-shards")
	var out, errOut bytes.Buffer
	if code := Main([]string{"-shards", missing, "m/a"}, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), missing) || out.Len() != 0 {
		t.Fatalf("Main = %d, stdout %q, stderr %q, want exit 1, no plan and the file named", code, out.String(), errOut.String())
	}
}
