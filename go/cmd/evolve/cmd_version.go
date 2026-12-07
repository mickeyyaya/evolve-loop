package main

func init() {
	registerVerb(subcommand{Name: "version", Aliases: []string{"--version", "-v"}, Summary: "Print build version", Group: "setup", Run: runVersion})
}
