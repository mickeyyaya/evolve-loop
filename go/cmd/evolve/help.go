package main

import (
	"fmt"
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
	helpRegistry = commands
	usage = renderHelp(commands)
}

func renderHelp(cmds []subcommand) string {
	width := 0
	for _, c := range cmds {
		width = max(width, len(c.Name))
	}
	var b strings.Builder
	b.WriteString("evolve — autonomous improvement loop (Go port)\n\nUsage: evolve <command> [arguments]\n")
	for _, g := range helpGroups {
		var lines []string
		for _, c := range cmds {
			if c.Group == g.key {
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
