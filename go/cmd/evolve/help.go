package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/cli/guardcmd"
)

type helpGroup struct {
	key, title string
}

var helpGroups = []helpGroup{
	{"run", "Run waves and cycles"},
	{"ship", "Ship and land work"},
	{"backlog", "Backlog, lessons and incidents"},
	{"agents", "Agents, CLIs and models"},
	{"inspect", "Inspect and report"},
	{"check", "Check and test"},
	{"release", "Release"},
	{"setup", "Set up and maintain"},
}

var (
	usage        string
	helpRegistry []subcommand
)

func init() {
	registerVerb(subcommand{Name: "help", Aliases: []string{"--help", "-h"}, Summary: "Show usage", Group: "setup", Run: runHelp})
}

func renderHelp(cmds []subcommand) string {
	width := 0
	for _, c := range cmds {
		if c.Successor == "" {
			width = max(width, len(c.Name))
		}
	}
	var b strings.Builder
	b.WriteString("evolve — autonomous improvement loop (Go port)\n\nUsage: evolve <command> [arguments]\n")
	for _, g := range helpGroups {
		var lines []string
		for _, c := range cmds {
			if c.Group == g.key && c.Successor == "" {
				lines = append(lines, fmt.Sprintf("  %-*s  %s\n", width, c.Name, c.Summary))
			}
		}
		if len(lines) > 0 {
			b.WriteString("\n" + g.title + ":\n" + strings.Join(lines, ""))
		}
	}
	b.WriteString("\nGuards: " + strings.Join(guardcmd.Names, " | ") + "\n")
	b.WriteString("Run evolve <command> --help for the flags of one command.\n")
	return b.String()
}

func isHelpFlag(arg string) bool {
	return arg == "--help" || arg == "-h"
}

func renderVerbHelp(c subcommand) string {
	if c.Help != "" {
		return c.Help
	}
	var b strings.Builder
	fmt.Fprintf(&b, "evolve %s — %s\n\nUsage: evolve %s", c.Name, c.Summary, c.Name)
	if len(c.Subverbs) > 0 {
		b.WriteString(" <subverb> [arguments]\n\nSubverbs:\n")
		for _, s := range c.Subverbs {
			fmt.Fprintf(&b, "  %s\n", s)
		}
	} else {
		b.WriteString(" [arguments]\n")
	}
	if len(c.Aliases) > 0 {
		fmt.Fprintf(&b, "\nAliases: %s\n", strings.Join(c.Aliases, ", "))
	}
	return b.String()
}

func wrapVerbHelp(c subcommand) subcommand {
	run := c.Run
	c.Run = func(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
		if len(args) > 0 && isHelpFlag(args[0]) {
			fmt.Fprint(stdout, renderVerbHelp(c))
			return 0
		}
		return run(args, stdin, stdout, stderr)
	}
	return c
}
