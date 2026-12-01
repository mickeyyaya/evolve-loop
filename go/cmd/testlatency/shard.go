package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"

	"github.com/mickeyyaya/evolve-loop/go/internal/coversplit"
)

const lineSpace = " \t\r"

func runShard(name string, stdin io.Reader, stdout, stderr io.Writer) int {
	if !coversplit.ValidShardName(name) {
		fmt.Fprintf(stderr, "testlatency: -shard %q: want letters a-z, digits and - only\n", name)
		return 2
	}
	label := []byte(`"` + name + `"`)
	sc := bufio.NewScanner(stdin)
	sc.Buffer(nil, 16*1024*1024)
	for sc.Scan() {
		if _, err := fmt.Fprintf(stdout, "%s\n", withShard(sc.Bytes(), label)); err != nil {
			fmt.Fprintf(stderr, "testlatency: write the shard stream: %v\n", err)
			return 1
		}
	}
	if err := sc.Err(); err != nil {
		fmt.Fprintf(stderr, "testlatency: scan test2json stream: %v\n", err)
		return 1
	}
	return 0
}

func withShard(line, label []byte) []byte {
	trimmed := bytes.TrimRight(line, lineSpace)
	if len(trimmed) == 0 || trimmed[0] != '{' || !json.Valid(trimmed) {
		return line
	}
	body := bytes.TrimRight(trimmed[:len(trimmed)-1], lineSpace)
	out := make([]byte, 0, len(body)+len(label)+12)
	out = append(out, body...)
	if body[len(body)-1] != '{' {
		out = append(out, ',')
	}
	out = append(out, `"Shard":`...)
	out = append(out, label...)
	return append(out, '}')
}
