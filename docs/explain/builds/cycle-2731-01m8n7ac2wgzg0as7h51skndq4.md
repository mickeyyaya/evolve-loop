# Build Explanation — Cycle 2731

## Build Binding
- Cycle: 2731
- Base SHA: 34836cf0bb1577ca7197768fb28c44818100a829

## Summary
The cmd/evolve test binary no longer installs the production tmux socket reaper. It installs a reaper that acts only inside a test folder. A guard test fails when a test file names a production reaper.

## Rationale
The three test setups named the swarm socket reaper directly. That reaper lists the sockets of the host folder. A test can kill a dead-owner socket of a real run. One shared test reaper removes the three copies and keeps the one test that needs real reaping.

## Changed Areas
- `go/cmd/evolve/gc_reapers_fake_test.go` — defines the test reaper. It reaps only when the socket folder path has a `t.TempDir()` segment.
- `go/cmd/evolve/cmd_loop_m4_test.go` — the two setups use the shared test reaper, and the unused swarm import is gone.
- `go/cmd/evolve/gc_reapers_host_folder_test.go` — proves the test reaper kills nothing in a host folder.
- `go/internal/testmainexit/host_reaper_callers_test.go` — the guard, in a repo-contract pack package, that fails on a test file outside the swarm package that names a production reaper.

## Design Decisions
The test reaper reuses `swarm.ReapOrphanSockets` with the real lister, so the real reaping path stays under test. Only the folder check is new. A no-op reaper was rejected, because the loop test needs real reaping in a test folder.

## Verification
The targeted tests pass. The ACS predicates of cycle 2731 pass.

## Compatibility
No production file changes. The reaper behavior in production is the same.

## Limitations
The test-folder check matches the `t.TempDir()` layout. A test folder from another source is spared, not reaped.
