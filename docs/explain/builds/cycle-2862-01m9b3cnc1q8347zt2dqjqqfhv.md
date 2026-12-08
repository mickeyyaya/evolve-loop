# Build Explanation — Cycle 2862

## Build Binding
- Cycle: 2862
- Base SHA: 27503e23030fd44cd8d4a0f47c0e71d6739bd159

## Summary
Step A2 of the wave check-in now judges the time since the last ship. No ship for `drought_minutes` is a STALL, and twice that is a BRAKE.

## Rationale
Wave 200 shipped 30 cycles in 32 hours, then nothing for 4 hours 39 minutes. The cumulative rate stayed over the floor, so A2 stayed OK. A recent-ship reading catches the drought, and the cumulative rate stays as a second reading.

## Changed Areas
- `go/internal/policy/policy_wave_checkin.go` — adds the keys `drought_minutes` (90) and `window_minutes` (120) with typed defaults.
- `go/internal/policy/policy_wave_checkin_test.go` — pins the two new defaults and overrides.
- `go/internal/wavehealth/types.go` — adds `SupplyFacts`, `WaveFacts.ShipTimes` and `WaveFacts.Supply`.
- `go/internal/wavehealth/step_wave.go` — adds the drought rule and the reading of the last ship, the window count and the idle cause.
- `go/internal/wave/ships.go` — the ship readers return the time of each ship, so one pass gives ids and times.
- `go/internal/wave/read_wave.go` — `WaveRead.ShipTimes` carries those times.
- `go/cmd/evolve/cmd_wave_checkin.go` — fills the ship times and the supply facts from the plane.
- `docs/architecture/policy-config.md` — documents the two keys.
- `docs/architecture/packages/internal-wavehealth.md` — documents the A2 drought rule.

## Design Decisions
The drought rule runs before the old age and lane rules, so a wave with fewer than 4 live lanes can still stall. A drought needs a live lane or an admissible supply item, so an empty wave does not brake. An unread ship journal leaves the old rules in force.

## Verification
The acs predicates `TestC2862_001` to `TestC2862_009` and the three `TestWaveCheckin_A2Drought*` tests cover the tiers, the keys, the wave 200 replay and the wiring.

## Compatibility
The old A2 rules and readings stay. Policy files without the new keys use the defaults.

## Limitations
An unreadable `supply.json` gives an unknown supply, so the reading has no idle cause. The drought still stalls on a live lane.
