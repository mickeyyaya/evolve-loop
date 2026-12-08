# Build Explanation — Cycle 2846

## Build Binding
- Cycle: 2846
- Base SHA: f8277854b266e88423a3f036ed2d6846f5ee19e1

## Summary
The gc verb now stops cat readers of seat pipes whose seat lease is finished.

## Rationale
A cat reader of ppid 1 outlives its seat. The lease owner pid shows if the seat is finished. The reader is selected by program, parent, tagged lease and project root, never by a name pattern.

## Changed Areas
- `go/internal/gc/seatpipes.go` — plans and reaps the readers by pid, spares the readers of live seats.
- `go/internal/gc/seatpipes_named_test.go` — names the two new report types in a test.
- `go/internal/cli/gccmd/cmd_gc_seatpipes.go` — the gc step that previews in dry-run, stops in apply and prints the count.
- `go/internal/cli/gccmd/cmd_gc.go` — runs the step beside the dispatch process sweep. It also adds the injectable `listSockets` field for the dry-run socket sweep.

## Design Decisions
The step reuses the dispatch tag parser and the existing reaper. The reaper runs only when the plan holds a reader.

## Verification
The gc and gccmd packages and the cycle 2846 predicates pass.

## Compatibility
The gc verb prints one new line in each run. It is the count of stopped readers in apply mode, or of readers that will stop in dry-run. The other lines do not change.

## Limitations
A reader of a live seat is reported, never stopped. A reader without the dispatch tag and the project root tag in its environment is never stopped. The step cannot prove that such a reader belongs to this project.
