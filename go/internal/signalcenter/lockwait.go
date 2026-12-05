package signalcenter

import (
	"strconv"
	"time"
)

type LockOutcome string

const (
	LockAcquired     LockOutcome = "acquired"
	LockAbandoned    LockOutcome = "abandoned"
	LockUnserialized LockOutcome = "unserialized"
)

func (o LockOutcome) Severity() Severity {
	if o == LockAcquired {
		return SeverityInfo
	}
	return SeverityWarn
}

type LockQueue struct {
	Position int
	QueueLen int
}

func (q LockQueue) Fields() map[string]string {
	return map[string]string{"position": strconv.Itoa(q.Position), "queue_len": strconv.Itoa(q.QueueLen)}
}

type LockWait struct {
	Cycle   int
	RunID   string
	Phase   string
	Origin  string
	Source  string
	Gate    string
	Waited  time.Duration
	Outcome LockOutcome
	Queue   *LockQueue
	Tokens  int
	Caller  LockCaller
	Tree    string
}

func (w LockWait) Event() Event {
	return Event{
		Cycle: w.Cycle, RunID: w.RunID, Phase: w.Phase, Module: ModuleHost, Origin: w.Origin, Kind: KindLoopWarning,
		Code: CodeHostVerifyLockWait, Severity: w.Outcome.Severity(),
		Reason: w.Source + " waited " + w.Waited.Round(time.Millisecond).String() + " at the host verification lock: " + string(w.Outcome),
		Fields: w.fields(),
	}
}

func (w LockWait) fields() map[string]string {
	fields := map[string]string{
		"source": w.Source, "wait_ms": strconv.FormatInt(w.Waited.Milliseconds(), 10), "outcome": string(w.Outcome),
	}
	if w.Queue != nil {
		for k, v := range w.Queue.Fields() {
			fields[k] = v
		}
	}
	if w.Gate != "" {
		fields["gate"] = w.Gate
	}
	if w.Tokens > 0 {
		fields["tokens"] = strconv.Itoa(w.Tokens)
	}
	if w.Caller != "" {
		fields["caller"] = string(w.Caller)
	}
	if w.Tree != "" {
		fields["tree"] = w.Tree
	}
	return fields
}
