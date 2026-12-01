package tierkey

import (
	"context"
	"io"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/testkey"
)

const arm64GoEnv = `{"GOVERSION":"go1.99","GOOS":"darwin","GOARCH":"arm64","GOFLAGS":"","GOEXPERIMENT":"","CGO_ENABLED":"1","CC":"cc","CXX":"c++","CGO_CFLAGS":"-g","CGO_CXXFLAGS":"-g","CGO_LDFLAGS":"-g","GOARM64":"v8.0","GOWASM":"","GO386":"","GOARM":""}`

func runPrinting(out string, code int) func(context.Context, string, string, []string, []string, io.Reader, io.Writer, io.Writer) (int, error) {
	return func(_ context.Context, _, _ string, _, _ []string, _ io.Reader, stdout, _ io.Writer) (int, error) {
		_, _ = io.WriteString(stdout, out)
		return code, nil
	}
}

func TestGoEnv_FillsThePlatformVariablesTheToolchainOmits(t *testing.T) {
	t.Parallel()
	version, env, err := GoEnv(context.Background(), runPrinting(arm64GoEnv, 0), t.TempDir())
	if err != nil || version != "go1.99" {
		t.Fatalf("version = %q err = %v", version, err)
	}
	for _, name := range testkey.BuildEnvNames() {
		if _, ok := env[name]; !ok {
			t.Errorf("%s must be present, the key refuses a build environment with a gap", name)
		}
	}
	if env["GOARCH"] != "arm64" || env["GOAMD64"] != "" {
		t.Fatalf("listed variables keep their value and absent ones are empty; got GOARCH=%q GOAMD64=%q", env["GOARCH"], env["GOAMD64"])
	}
}

func TestGoEnv_ARefusedToolchainCallIsAnError(t *testing.T) {
	t.Parallel()
	if _, _, err := GoEnv(context.Background(), runPrinting("", 1), t.TempDir()); err == nil {
		t.Fatal("a go env that exits non-zero must fail")
	}
}

func TestGoEnv_UnreadableJSONIsAnError(t *testing.T) {
	t.Parallel()
	if _, _, err := GoEnv(context.Background(), runPrinting("not json", 0), t.TempDir()); err == nil {
		t.Fatal("a go env output that is not JSON must fail")
	}
}
