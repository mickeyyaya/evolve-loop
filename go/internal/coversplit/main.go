package coversplit

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

func Main(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("coversplit", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dir := flags.String("dir", ".", "the Go module directory that holds "+File)
	merge := flags.String("merge", "", "write the merge of the named coverage profiles to this file, and plan no run")
	shardsFile := flags.String("shards", "", "the file that declares the test shards of a package, and plan one run for each shard")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *merge != "" {
		return mergeFiles(*merge, flags.Args(), stderr)
	}
	splits, err := Load(*dir)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	var shards []Shard
	if *shardsFile != "" {
		if shards, err = LoadShards(*shardsFile); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	for _, run := range PlanWithShards(flags.Args(), splits, shards) {
		fmt.Fprintln(stdout, planLine(run))
	}
	return 0
}

func planLine(run Run) string {
	line := strings.Join(run.Args(), " ")
	if run.Shard == "" {
		return line
	}
	return "shard=" + run.Shard + " " + line
}

func mergeFiles(out string, inputs []string, stderr io.Writer) int {
	var profiles [][]byte
	for _, in := range inputs {
		data, err := os.ReadFile(in)
		if err != nil {
			fmt.Fprintf(stderr, "coversplit: %v\n", err)
			return 1
		}
		profiles = append(profiles, data)
	}
	merged, err := Merge(profiles)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := os.WriteFile(out, merged, 0o644); err != nil {
		fmt.Fprintf(stderr, "coversplit: %v\n", err)
		return 1
	}
	return 0
}
