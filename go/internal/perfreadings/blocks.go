package perfreadings

import "time"

type scope int

const (
	laneScope scope = iota
	waveScope
)

const (
	unitSeconds = "s"
	unitCount   = "count"
	unitRatio   = "ratio"
	shipPhase   = "ship"

	attemptSLI = "attempt_count"
)

type block struct {
	id    string
	sli   string
	unit  string
	scope scope
	read  func(waveInput, laneInput) []reading
}

var blocks = []block{
	{"BB1", "boot_s", unitSeconds, laneScope, readBoot},
	{"BB2", "phase_wall_s", unitSeconds, laneScope, readPhases},
	{"BB3", "provision_s", unitSeconds, laneScope, nil},
	{"BB4", "git_ops_s", unitSeconds, laneScope, nil},
	{"BB5", "test_cpu_s", unitSeconds, waveScope, nil},
	{"BB6", "ship_wall_s", unitSeconds, laneScope, readShip},
	{"BB7", "lock_wait_s", unitSeconds, laneScope, readLockWait},
	{"BB8", "ledger_s", unitSeconds, laneScope, nil},
	{"BB9", "signal_emit_s", unitSeconds, laneScope, nil},
	{"BB10", "inbox_move_s", unitSeconds, laneScope, nil},
	{"BB11", "merge_wait_s", unitSeconds, waveScope, nil},
	{"BB12", "live_share", unitRatio, waveScope, readLiveShare},
	{"BB13", "llm_calls", unitCount, laneScope, readCalls},
	{"BB14", "gc_s", unitSeconds, waveScope, nil},
	{"BB15", "code_index_s", unitSeconds, laneScope, nil},
	{"BB16", "ci_job_s", unitSeconds, waveScope, nil},
}

func seconds(d time.Duration) float64 { return d.Seconds() }

func readBoot(_ waveInput, l laneInput) []reading {
	var out []reading
	for _, e := range l.Timing {
		if e.BootMS > 0 {
			out = append(out, reading{phase: e.Phase, value: float64(e.BootMS) / 1000, n: 1})
		}
	}
	return out
}

func readPhases(_ waveInput, l laneInput) []reading {
	var out []reading
	for _, s := range l.Cycle.Spans {
		if s.Phase != shipPhase {
			out = append(out, reading{phase: s.Phase, value: seconds(s.End.Sub(s.Start)), n: 1})
		}
	}
	for _, e := range l.Timing {
		if e.AttemptCount > 0 {
			out = append(out, reading{phase: e.Phase, attempt: e.AttemptCount, sli: attemptSLI, unit: unitCount, value: float64(e.AttemptCount), n: 1})
		}
	}
	return out
}

func readShip(_ waveInput, l laneInput) []reading {
	var out []reading
	for _, s := range l.Cycle.Spans {
		if s.Phase == shipPhase {
			out = append(out, reading{phase: shipPhase, value: seconds(s.End.Sub(s.Start)), n: 1})
		}
	}
	return out
}

func readLockWait(_ waveInput, l laneInput) []reading {
	if len(l.Cycle.LockWaits) == 0 {
		return nil
	}
	var total time.Duration
	for _, w := range l.Cycle.LockWaits {
		total += w.Wait
	}
	return []reading{{value: seconds(total), n: len(l.Cycle.LockWaits)}}
}

func readCalls(_ waveInput, l laneInput) []reading {
	if len(l.Cycle.Calls) == 0 {
		return nil
	}
	return []reading{{value: float64(len(l.Cycle.Calls)), n: len(l.Cycle.Calls)}}
}

func readLiveShare(in waveInput, _ laneInput) []reading {
	if in.Slots.Window == 0 {
		return nil
	}
	return []reading{{value: in.Slots.Utilization, n: in.Samples}}
}
