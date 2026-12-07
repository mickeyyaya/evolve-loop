package main

import "github.com/mickeyyaya/evolve-loop/go/internal/cli/guardcmd"

func init() {
	registerVerb(subcommand{Name: "guard", Summary: "Run a trust-kernel guard", Group: "check", Subverbs: guardcmd.Names, Run: guardcmd.Run(guardDenialCenter)})
	registerVerb(subcommand{Name: "commit-gate", Summary: "Pre-commit quality gate (lint + targeted tests + attestation)", Group: "ship", Run: guardcmd.RunCommitGate})
	registerVerb(subcommand{Name: "preflight-environment", Summary: "Probe host capabilities", Group: "check", Run: guardcmd.RunPreflight})
	registerVerb(subcommand{Name: "postedit-validate", Summary: "PostToolUse validator", Group: "check", Run: guardcmd.RunPostEditValidate})
	registerVerb(subcommand{Name: "commit-prefix-gate", Summary: "Conventional-commits prefix check", Group: "ship", Run: guardcmd.RunCommitPrefixGate})
	registerVerb(subcommand{Name: "eval", Summary: "Eval-quality + verify subcommands", Group: "check", Run: guardcmd.RunEval})
}
