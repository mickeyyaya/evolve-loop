# 2026-11-29: session log of small mistakes

| Time (UTC) | Mistake | Evidence | Fix | Cause |
|---|---|---|---|---|
| observed 2026-11-29 | The console checkout file `go/evolve` is 0 bytes. The tracked release binary is 46104322 bytes. This is an observation, not caused in this session. | `ls -l console/go/evolve` shows 0 bytes with the date 26 Sep 08:44. `git -C console status --short go/evolve` shows ` M`. `git cat-file -s 8d6c40178:go/evolve` prints 46104322. | None yet. Restore it with `git restore go/evolve` at a boundary, when no loop runs from that tree. Not done here. | Unknown. The file date is 2026-09-26, so a build or a tool that truncates the file ran then. I did not verify which one. |
