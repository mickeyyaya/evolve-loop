package main

func init() {
	registerVerb(subcommand{Name: "landing", Summary: "Decide on a held proposal: landing list | approve | reject", Group: "ship", Run: runLanding})
	registerVerb(subcommand{Name: "selfheal", Summary: "The incident detector (selfheal incidents); it never acts, it only records", Group: "inspect", Run: runSelfheal})
	registerVerb(subcommand{Name: "agent", Summary: "Run one phase agent with no cycle: agent run | list | capabilities", Group: "agents", Subverbs: []string{"run", "list", "capabilities"}, Run: runAgentCommand})
	registerVerb(subcommand{Name: "stage", Summary: "Shadow stage verification: stage verify | report", Group: "inspect", Run: runStage})
}
