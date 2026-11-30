package evalqualitycheck

import (
	"reflect"
	"strings"
	"testing"
)

func TestScanBashCommands_FenceRules(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		in   string
		want []string
	}{
		{"bash fence yields commands", "```bash\ngo test ./x\n```\n", []string{"go test ./x"}},
		{"bash fence with annotation", "```bash [code]\ngo vet ./x\n```\n", []string{"go vet ./x"}},
		{"bashful is not bash", "```bashful\ngo test ./x\n```\n", nil},
		{"zsh containing no bash token", "```notbash\nls\n```\n", nil},
		{"bash is not first token", "```text bash\nls\n```\n", nil},
		{"four backtick fence keeps reading past nested triple", "````bash\ngo test ./a\n```\ngo test ./b\n````\n", []string{"go test ./a", "```", "go test ./b"}},
		{"four backtick closes on longer fence", "````bash\ngo test ./a\n`````\ngo test ./out\n", []string{"go test ./a"}},
		{"closing fence line with info string does not close", "```bash\ngo test ./a\n```bash\ngo test ./b\n```\n", []string{"go test ./a", "```bash", "go test ./b"}},
		{"after close commands are not read", "```bash\ngo test ./a\n```\ngo test ./out\n", []string{"go test ./a"}},
		{"bullet inside a non-bash fence is ignored", "```text\n- `[code]` `go test ./x`\n```\n", nil},
		{"bullet at top level counts", "- `[code]` `go test ./x`\n", []string{"go test ./x"}},
	}
	for _, c := range cases {
		got, err := scanBashCommands(strings.NewReader(c.in))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %#v, want %#v", c.name, got, c.want)
		}
	}
}
