# internal/mainsource

## Purpose

`internal/mainsource` is the one home of the answer to the question "where does the integration main live". The answer is `github` or `local`. Each reader of the main source calls `Resolve`. No reader reads the key `integration.main_source` itself. The package imports `policy`, `paths` and `gitexec` only, so `core`, `integration` and `phases/ship` can all import it. An import test keeps `integration` out of it ([local-first-s3](../local-first-s3.md), S3-D1).

## Design

- **`Resolve(ctx, projectRoot)` returns a `Main`.** `Main` holds `Source`, `Ref`, `Name` and `Plane`. At `github`, `Ref` is `refs/remotes/origin/main` and `Name` is `origin/main`. At `local`, `Ref` is `refs/heads/main` and `Name` is `main`. `ResolveWith` takes the git port, for tests.
- **One rule finds the plane.** The plane is the worktree that holds `refs/heads/main`. `ParseWorktrees` reads `git worktree list --porcelain` and keeps the path, the branch, the `prunable` flag and the `bare` flag of each entry. Rows R1 to R10 of section 5.2 of the spec give the result for each case.
  - With no `.git` entry in the project root or in a parent, the policy of the project root decides. No git store exists, so no git command can reach a remote.
  - A plane that is `prunable`, or whose directory is gone, gives `ErrPlaneMissing`. One exception: the hub declaration or the committed policy of `main` resolves to `github`. The result is then `github` with no plane. The policy of that plane is not read, because `policy.Load` reads a missing file as an empty policy, and an empty policy reads as `github`.
  - With no plane, a durable declaration `local`, or a worktree that declares `local` or whose declaration is unknown, gives `ErrNoPlane`. Else the source is `github`.
- **Three declarations, in this order.** The hub declaration is the key `evolve.mainSource` in the config file of the git common dir. It is read with `git config --local --get-all`, because `git config --get` also reads the worktree config and gives only the last of two values. The committed declaration is the key in the blob `refs/heads/main:.evolve/policy.json`. The plane declaration is the key in the working policy of the plane.
  - The first declaration with a value gives the source. Each other declaration with a value must give the same value, else the result is `ErrMainSourceConflict`.
  - A plane declaration `local` with no durable declaration gives `ErrMainSourceNotDurable`, because a prune or a re-add of the plane removes it.
  - A declaration that does not read or does not parse is an error. No case gives `github` for an error.
- **`SetHubDeclaration` is the one writer of the hub declaration.** It runs `git config --local --replace-all`, refuses each value but `github` and `local`, and reads the value back. The verb `evolve integration main-source set` calls it.
- **`Plane(ctx, git, dir)` applies the missing-plane rule for a caller that only needs the path.** `LocalMain.FastForward` calls it with its own git runner, so it refuses a missing plane.
- **`Main.Refresh` is not in this package yet.** Slice S3c adds it with its first caller. It fetches `origin main` at `github`, with the retry of `gitexec`, and at `local` it runs no git command.

## Tests

- Pinned by `TestResolveFollowsThePlaneRule`, `TestResolveRefusesAPlaneWhoseDirectoryIsGone`, `TestResolveKeepsTheHubDeclarationAcrossAPruneAndAReAdd` and `TestResolveFailsClosedWhenTheDeclarationsDisagreeOrDoNotRead`. These tests build a scratch bare hub in a temporary directory and run the removal, the prune and the re-add there.
- `TestResolveWithNamesTheHubReadWhenGitConfigExitsOtherThanZeroOrOne` pins the hub read. An exit code of `git config` other than 0 and 1 gives an error and no source. The resolver stops before the committed read and never gives `github`.
- Slice S3b moved five reader rows out of the S3 dispositions. The files `landing_intent.go`, `landing/push.go`, `landing/resume.go` and the new `landing/target.go` keep their hits, and each hit runs only at `github`. Their rows are now `github-path`, with the test that proves that the local path runs no remote command. The rows of `worktree_ship.go` and `postship.go` are gone, because they lost each hit. The count of S3 rows is 19.
- The census tests `TestEveryOriginReaderHasADisposition` and `TestEveryWriterAndDoorHasADisposition` scan each non-test Go file under `go/`. Each file with a hit needs one row with its hit count and one disposition. A new hit, a changed count and a row with no hit fail the test.
