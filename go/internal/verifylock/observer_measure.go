package verifylock

import (
	"context"
	"strconv"
	"syscall"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/hostpressure"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

type claimTagKey struct{}

type claimTag struct {
	caller  signalcenter.LockCaller
	tree    string
	signals *signalcenter.Center
}

func WithCaller(ctx context.Context, caller signalcenter.LockCaller, tree string) context.Context {
	tag, _ := ctx.Value(claimTagKey{}).(claimTag)
	tag.caller, tag.tree = caller, tree
	return context.WithValue(ctx, claimTagKey{}, tag)
}

func WithSignals(ctx context.Context, signals *signalcenter.Center) context.Context {
	tag, _ := ctx.Value(claimTagKey{}).(claimTag)
	tag.signals = signals
	return context.WithValue(ctx, claimTagKey{}, tag)
}

func (o Observer) tagged(ctx context.Context) Observer {
	tag, _ := ctx.Value(claimTagKey{}).(claimTag)
	if o.Signals == nil {
		o.Signals = tag.signals
	}
	if o.Caller == "" {
		o.Caller = tag.caller
	}
	if o.Caller == "" {
		o.Caller = signalcenter.LockCallerGate
	}
	if o.Tree == "" {
		o.Tree = tag.tree
	}
	return o
}

var childCPUTime = func() time.Duration {
	var ru syscall.Rusage
	if syscall.Getrusage(syscall.RUSAGE_CHILDREN, &ru) != nil {
		return 0
	}
	return time.Duration(ru.Utime.Nano() + ru.Stime.Nano())
}

var loadPerCore = func() (float64, bool) {
	reading, err := hostpressure.SystemLoadReader()()
	return reading.LoadPerCore(), err == nil
}

type holdMeasure struct {
	measured bool
	cpuStart time.Duration
	load     float64
	haveLoad bool
}

func (o Observer) measureQueued() holdMeasure {
	if o.Signals == nil {
		return holdMeasure{}
	}
	load, ok := loadPerCore()
	return holdMeasure{measured: true, load: load, haveLoad: ok}
}

func (m holdMeasure) atGrant() holdMeasure {
	if m.measured {
		m.cpuStart = childCPUTime()
	}
	return m
}

func (m holdMeasure) fields(fields map[string]string) map[string]string {
	if !m.measured {
		return fields
	}
	fields["cpu_ms"] = strconv.FormatInt((childCPUTime() - m.cpuStart).Milliseconds(), 10)
	if m.haveLoad {
		fields["load_per_core"] = strconv.FormatFloat(m.load, 'f', 2, 64)
	}
	return fields
}
