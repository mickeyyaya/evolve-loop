package signalcenter

import (
	"sort"
	"sync"
)

type CodeDoc struct {
	Code Code
	Doc  string
}

type Conflict struct {
	Code        Code
	Module      Module
	OtherModule Module
	Doc         string
	OtherDoc    string
}

type registry struct {
	mu        sync.RWMutex
	owner     map[Code]Module
	docs      map[Code]string
	conflicts []Conflict
}

var codes = &registry{owner: map[Code]Module{}, docs: map[Code]string{}}

func init() {
	for c, doc := range map[Code]string{
		CodeUnknownModule:    "an event named a module outside the closed set; raw value in fields.raw_module",
		CodeUnknownKind:      "an event named a kind outside the closed set; raw value in fields.raw_kind",
		CodeUnknownSeverity:  "an event carried a severity outside INFO/WARN/INCIDENT; raw value in fields.raw_severity",
		CodeMissingCode:      "a WARN or INCIDENT event carried no code",
		CodeUnregisteredCode: "an event carried a code its module never registered; raw value in fields.raw_code",
		CodeMissingReason:    "an event carried no reason",
		CodeBadOrigin:        "an event's origin is not a Func or Type.Method name; raw value in fields.raw_origin",
		CodeListenerPanicked: "a listener panicked and was unsubscribed; the panic value is in the reason",
		CodeSinkDropped:      "the durable sink had no path for N events (fields.dropped) before this write",
		CodeFieldsTruncated:  "an event carried more than MaxFields fields, so SignalCenter dropped the extra keys; fields.code names the code and fields.dropped_keys lists the dropped keys",
	} {
		RegisterCode(ModuleSignalCenter, c, doc)
	}
	for c, doc := range map[Code]string{
		"CONVERGENCE_NO_PROGRESS":     "a fix round did not lower the open-finding mass at the blocking bar; fields.round, mass_prev, mass and bar give the comparison",
		"CONVERGENCE_REPAIR_DAMAGE":   "a fix round broke more than it repaired; fields.round, damage (findings the round introduced) and repairs (findings it closed)",
		"CONVERGENCE_CONCENTRATION":   "open findings gathered in one component; fields.component, share, prev_share and window give the concentration over the window of rounds",
		"CONVERGENCE_DEFERRED":        "findings were deferred to follow-ups; fields.count is the number deferred and fields.followups the follow-ups to open",
		"CONVERGENCE_FILED":           "findings were filed instead of fixed; fields.late, capability and info count the late, capability and info findings",
		"CONVERGENCE_SPLIT":           "the decision split a component out of the loop; fields.component is the component and fields.followup the follow-up that carries it",
		"CONVERGENCE_ACCEPTED_LIMITS": "a component landed with its limits accepted; fields.component is the component and fields.certificate its fail-safe certificate",
		"CONVERGENCE_STOP":            "the decision stopped the loop; fields.round, open (findings still open) and land_round (the round the policy planned to land)",
		"CONVERGENCE_DISPUTED":        "findings are disputed; fields.count and critical count them and fields.adjudicator names who decides",
		"CONVERGENCE_NO_HEADROOM":     "the model tier of a role has no higher tier to raise to. fields.role, family, from (current tier), and to (next tier, or none)",
	} {
		RegisterCode(ModuleConvergence, c, doc)
	}
	registerHostAndOpsCodes()
}

func registerHostAndOpsCodes() {
	RegisterCode(ModuleLoop, CodeLoopLost, "a reader saw a loop process end without its loop.exit event. A reader makes this record, and no log holds it. Fields: fields.pid, run_id, exit (crash or unknown), historical (true if the loop stopped before the reader looked)")
	RegisterCode(ModuleLatency, CodeLatencyBudgetExceeded, "two waves in a row breached a bound of the wave latency check. fields.waves lists them, fields.reasons names the breached rules, and fields.item the filed item")
	RegisterCode(ModuleLatency, CodeLatencySpan, "a timed unit closed. fields.span, parent, layer (L0 to L4), name, api, class (work or wait), wait (the kind of a wait), mode (sync or async), start, ms, clock (mono, wall or virtual) and source name the span")
	RegisterCode(ModuleLatency, CodeLatencyCallSpan, "an L0 call span closed. fields.span, parent, name, mode (sync or async), start, ms, clock (mono, wall or virtual), ttft_ms, ttft_source, tokens_in, tokens_out and cache_read name the call")
	RegisterCode(ModuleHost, CodeHostDiskLow, "free disk space on the host volume is below the pause line, so the cycle start waits before it dispatches. fields.free_pct, pause_pct and path give the reading, and fields.outcome is paused (the first wait) or gave_up (the maximum pause from preflight.disk_guard.max_pause_s passed and the cycle start stopped)")
	RegisterCode(ModuleHost, CodeHostGoCacheTrimmed, "the go build cache trim removed at least one entry. fields.bytes_removed gives the removed byte count, and fields.reason is ttl or cap")
	RegisterCode(ModuleGC, CodeGCReviewPass, "the wave-end gc review passed all rows. fields.wave names the wave, fields.rows counts the rows, and fields.duration_ms records the scan time")
	RegisterCode(ModuleGC, CodeGCReviewFail, "the wave-end gc review found one or more failed rows. fields.wave names the wave, fields.failed counts the failed rows, and fields.duration_ms records the scan time")
	RegisterCode(ModuleLog, CodeLogAccessShadow, "at log_access shadow, a phase read a log layer that its phase.json log_access does not declare, and the read went on. fields.layer (D0 to D3), declared (the layers of log_access) and verb (the evolve logs verb) give the read")
	RegisterCode(ModuleHost, CodeHostComposedVerify, "the composed verify of ship recovery ended. fields.site is identity or scoped, fields.ms is gate time, and fields.outcome is green, red, infra, env, main_red or fence_broken. fields.carried is true or false, fields.gates lists red gates, fields.causes lists gate causes, and fields.attribution_ms is main rerun time")
	RegisterCode(ModuleHost, CodeHostTestRusage, "a test process ended with resource usage. fields.source is the caller, fields.step is the step name, fields.wall_ms is wall time, and fields.exit is the exit code. fields.user_s, sys_s and peak_rss_mb give CPU and memory when fields.usage is measured instead of unavailable")
	RegisterCode(ModuleHost, CodeHostVerifyLockWait, "a verification run asked for the host verification lock. fields.source names the caller, fields.wait_ms the time that it waited, fields.position and queue_len give its place in the queue at entry, and fields.outcome is acquired, abandoned (the context of the caller ended in the queue, so the run did not start) or unserialized (the lock was unusable, so the run went on without the lock). fields.tokens is the CPU share k of the run, only when the caller declares it. fields.gate names the audit gate, only when an audit gate asks. fields.caller is the class of the claim (gate, before-close, seat or console) and fields.tree the tree digest of the checked worktree, only when the caller knows it. LockWait is the one builder of this event")
	RegisterCode(ModuleHost, CodeHostTierLockWait, "a build-floor retake asked for the integration-tier lock. fields.source names the caller, fields.wait_ms the wait time, and fields.outcome is acquired or unserialized (the retake ran unserialized)")
	RegisterCode(ModuleHost, CodeHostVerifyLockLongWait, "a verification run has waited past the long-wait mark at the host verification lock. The run keeps its place in the queue and does not run unserialized. fields.source names the caller, position and queue_len its place, and holder_pid, holder_source, holder_cycle, holder_caller and held_ms the holder. fields.caller is the class of the claim. fields.tokens is the CPU share k of the run, only when the caller declares it. A WARN, not an abnormal event")
	RegisterCode(ModuleHost, CodeHostVerifyLockHeld, "a verification run released the host verification lock. fields.source names the caller and fields.held_ms the time that it held the lock. fields.caller is the class of the claim and fields.tree the tree digest, when known. fields.cpu_ms is the CPU time of the child processes that ended in the hold, and fields.load_per_core the host load per core at the grant, when the host reports it. fields.tokens is the CPU share k of the run, only when the caller declares it")
	RegisterCode(ModuleShip, CodeShipWindowAcquired, "a lane asked for the ship window and the request ended. fields.holder is ship or recovery, fields.wait_ms is the time from the request to the result, and fields.outcome is acquired, cancelled or error. A shadow measure: no step reads it")
	RegisterCode(ModuleShip, CodeShipWindowReleased, "a lane released the ship window. fields.holder is ship or recovery, fields.hold_ms is the time from the grant to the release, and fields.outcome is released or lost (the heartbeat lost the lease). A shadow measure: no step reads it")
	RegisterCode(ModuleShip, CodeShipWindowWaiting, "a lane waits for the ship window behind a live holder. The waiter emits it each 5 minutes of wait, and only while the lease record names a live holder. fields.holder is ship or recovery, fields.wait_ms is the time from the request to the beat, fields.beat_ms is the beat interval, fields.position and fields.queue_len give the place in the queue, and fields.owner_pid and fields.owner_heartbeat_at name the holder. An INFO event: the stall rule reads it as live evidence of the lane, and wave check-in step A5 lists the lane as waiting")
	RegisterCode(ModuleFixProof, CodeFixProofMissing, "a manual fix commit has no usable Fix-Journey trailer. fields.subject is the commit subject and fields.problem is missing, malformed, unknown_journey, missing_test or registry_unreadable. A shadow signal: it blocks nothing")
	RegisterCode(ModuleCI, CodeCIRunRed, "a watched CI run completed with a conclusion other than success; fields.sha, workflow, conclusion, run_id and run_url name the run")
	RegisterCode(ModuleAudit, CodeAuditCascadeShadow, "at audit_cascade.stage shadow, the audit records if enforce escalates this cycle's audit. fields.would_escalate (true or false) and fields.changed_files (changed file count)")
	RegisterCode(ModuleParallelEval, CodeParallelEvaluateShadow, "at parallel_evaluate.stage shadow, the orchestrator computed the parallel evaluate batch of enforce and dispatched it serially. fields.batch lists the phases in batch order")
	RegisterCode(ModuleCLI, CodeCLIRatchetMergeDecision, "at boundary.ratchet_merge.stage shadow or enforce, the boundary step ratchet-tighten decided whether to record its pull request for the next integration batch. fields.stage, pr, head, decision (would_record, recorded, already_recorded, no_record or none), reason (a typed refusal such as scan_size_red, head_moved or stale_open_pr), head_gate, content_gate, scans, skipped_push (true when the push of an unchanged tip was skipped) and candidate give the decision and each gate")
}

func RegisterCode(m Module, c Code, doc string) { codes.register(m, c, doc) }

func (r *registry) register(m Module, c Code, doc string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var badReason string
	switch {
	case !c.Valid():
		badReason = "malformed code (want MODULE_SNAKE_CASE)"
	case !c.BelongsTo(m):
		badReason = "prefix does not belong to " + string(m)
	}
	if badReason != "" {
		r.conflicts = append(r.conflicts, Conflict{Code: c, Module: m, OtherModule: m, Doc: doc, OtherDoc: badReason})
		return
	}
	if owner, ok := r.owner[c]; ok {
		if owner == m && r.docs[c] == doc {
			return
		}
		r.conflicts = append(r.conflicts, Conflict{Code: c, Module: owner, OtherModule: m, Doc: r.docs[c], OtherDoc: doc})
		return
	}
	r.owner[c] = m
	r.docs[c] = doc
}

func IsRegistered(c Code) (Module, bool) {
	codes.mu.RLock()
	defer codes.mu.RUnlock()
	m, ok := codes.owner[c]
	return m, ok
}

func RegisteredCodes() map[Module][]CodeDoc {
	codes.mu.RLock()
	defer codes.mu.RUnlock()
	out := map[Module][]CodeDoc{}
	for c, m := range codes.owner {
		out[m] = append(out[m], CodeDoc{Code: c, Doc: codes.docs[c]})
	}
	for m := range out {
		sort.Slice(out[m], func(i, j int) bool { return out[m][i].Code < out[m][j].Code })
	}
	return out
}

func RegistryConflicts() []Conflict {
	codes.mu.RLock()
	defer codes.mu.RUnlock()
	return append([]Conflict(nil), codes.conflicts...)
}
