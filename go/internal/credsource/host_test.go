package credsource_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/credsource"
)

func TestExecRunner_ReturnsStdoutOrTheStartError(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("sh is not on Windows")
	}
	out, err := credsource.ExecRunner(context.Background(), "sh", "-c", "printf hi")
	if err != nil || string(out) != "hi" {
		t.Fatalf("ExecRunner = %q, %v", out, err)
	}
	if _, err := credsource.ExecRunner(context.Background(), "evolve-no-such-binary"); err == nil {
		t.Fatal("a missing binary must fail")
	}
}

func TestHomeFile_ResolvesARelativePathAgainstHomeAndReportsTheMode(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "tok"), []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	read := credsource.HomeFile(home)
	data, mode, err := read("tok")
	if err != nil || string(data) != "secret" || mode != 0o600 {
		t.Fatalf("relative read = %q, %v, %v", data, mode, err)
	}
	if _, _, err := read(filepath.Join(home, "tok")); err != nil {
		t.Fatalf("absolute read: %v", err)
	}
	if _, _, err := read("missing"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing read error = %v", err)
	}
}
