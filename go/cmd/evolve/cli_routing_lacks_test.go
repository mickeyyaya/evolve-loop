package main

import (
	"io"
	"testing"
	"time"
)

func TestRoutingHost_JudgesTheCapabilitiesOfADriverFromItsManifest(t *testing.T) {
	t.Parallel()
	host := routingHost(io.Discard, time.Now)

	if host.Lacks == nil || !host.Lacks("ollama-tmux", "edit") || host.Lacks("claude-tmux", "edit") {
		t.Fatal("the production host must say that ollama-tmux lacks edit and claude-tmux has it")
	}
}
