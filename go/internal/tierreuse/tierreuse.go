package tierreuse

import (
	"bytes"
	"encoding/json"
	"strings"
)

const maxTapLine = 1 << 20

var CIEnvAllowlist = []string{
	"PATH", "HOME", "TMPDIR", "USER", "SHELL",
	"GOROOT", "GOPATH", "GOCACHE", "GOMODCACHE", "GOFLAGS", "GOTOOLCHAIN", "CC",
}

type Result struct {
	Package string
	Passed  bool
	Tags    []string
	Flags   []string
}

type event struct {
	Action  string `json:"Action"`
	Package string `json:"Package"`
	Test    string `json:"Test"`
}

type Tap struct {
	tags    []string
	flags   []string
	partial []byte
	dropped int
	results []Result
}

func NewTap(args []string) *Tap {
	flags, tags := SplitTestArgs(args)
	return &Tap{flags: flags, tags: tags}
}

func (t *Tap) Results() []Result { return t.results }

func (t *Tap) Dropped() int { return t.dropped }

func (t *Tap) Write(p []byte) (int, error) {
	t.partial = append(t.partial, p...)
	for {
		i := bytes.IndexByte(t.partial, '\n')
		if i < 0 {
			if len(t.partial) > maxTapLine {
				t.partial = nil
				t.dropped++
			}
			return len(p), nil
		}
		t.note(t.partial[:i])
		t.partial = t.partial[i+1:]
	}
}

func (t *Tap) note(line []byte) {
	var ev event
	if json.Unmarshal(line, &ev) != nil || ev.Test != "" || ev.Package == "" {
		return
	}
	if ev.Action == "pass" || ev.Action == "fail" {
		t.results = append(t.results, Result{Package: ev.Package, Passed: ev.Action == "pass", Tags: t.tags, Flags: t.flags})
	}
}

var valuedTestFlags = map[string]bool{"-timeout": true, "-run": true}

func SplitTestArgs(args []string) (flags, tags []string) {
	for i := 1; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-tags" && i+1 < len(args):
			tags = strings.Split(args[i+1], ",")
			i++
		case valuedTestFlags[a] && i+1 < len(args):
			flags = append(flags, a, args[i+1])
			i++
		case strings.HasPrefix(a, "-"):
			flags = append(flags, a)
		}
	}
	return flags, tags
}

var packageListFlags = map[string]bool{"-timeout": true, "-run": true, "-tags": true, "-p": true, "-parallel": true}

func SplitPackages(args []string) (flagArgs, patterns []string) {
	flagArgs = []string{args[0]}
	for i := 1; i < len(args); i++ {
		a := args[i]
		switch {
		case packageListFlags[a] && i+1 < len(args):
			flagArgs = append(flagArgs, a, args[i+1])
			i++
		case strings.HasPrefix(a, "-"):
			flagArgs = append(flagArgs, a)
		default:
			patterns = append(patterns, a)
		}
	}
	return flagArgs, patterns
}
