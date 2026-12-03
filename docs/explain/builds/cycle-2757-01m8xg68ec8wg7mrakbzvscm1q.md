# Build Explanation — Cycle 2757

## Build Binding
- Cycle: 2757
- Base SHA: b72cc6f3bee657c2304ff2628ce6b069df74caee

## Summary
The live-share rule of the wave latency check now removes idle slot-hours that the pool stamped `supply_empty` or `family_held` from the capacity it judges.

## Rationale
Previously, the live-share check divided used slot-hours by all slot-hours even when idle events carried `supply_empty` or `family_held`. A serial family chain keeps one lane busy and the pool stamps why the other lanes wait. That excused idle time is not a latency defect, though wave 190 still breaches on `admission_refused` idle from 12:12 to 14:30. The change uses the existing `IdleUse` cause data and avoids a new signal.

## Changed Areas
- `go/internal/lanetime/check.go` — the live-share rule recomputes the share on the capacity without excused idle. It leaves the wave out with a reason when that share meets the floor. A gate share breach still wins.
- `go/internal/lanetime/idle.go` — adds the excused cause set and `excusedIdleSlotHours`.
- `go/internal/lanetime/check_idle_cause_test.go` — regression tests for excused, defect and gate cases.
- `go/acs/cycle2757/predicates_test.go` — predicates that run `evolve wave latency --check` end to end.
- `.evolve/evals/wave-latency-short-wave-left-out.md` — eval with score caps for the three rules.
- `docs/architecture/packages/internal-lanetime.md` — the live-lanes rule row states the excused causes.

## Design Decisions
`Verdict.LiveShare` stays the raw share, so the report shows the real number. Causes `admission_refused`, `host_pressure`, `bench` and `unknown` stay defects.

## Verification
`go test -count=1 ./internal/lanetime` passes, and `go test -tags acs -count=1 ./acs/cycle2757` passes 6/6 predicates.

## Compatibility
The `Check` signature, the `Verdict` fields and the bounds in `policy.json` are unchanged.

## Limitations
A wave idle for an unstamped cause or a defect cause still breaches. Wave 190 still breaches on `admission_refused` idle (12:12–14:30) because this change does not alter orchestrator idle-cause labeling. The newest live wave needs a measured run after deployment.
