package ship

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/stagescore"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/tierreuse"
)

func (s *scanShadow) prune(ctx context.Context, moduleDir string, args []string) (run, skipped []string) {
	run = args
	if s == nil || !s.enforce || s.treeID == "" || s.goVersion == "" {
		return run, nil
	}
	defer s.guard("prune")
	flags, tags := tierreuse.SplitTestArgs(args)
	flagArgs, patterns := tierreuse.SplitPackages(args)
	if len(tags) > 0 || len(patterns) == 0 {
		return run, nil
	}
	listed, err := sysexec.Output(ctx, s.run, moduleDir, "go", append([]string{"list"}, patterns...)...)
	if err != nil {
		s.degrade("go list for the skip: " + err.Error())
		return run, nil
	}
	pkgs := strings.Fields(listed)
	s.preloadPure(pkgs)
	var kept, hits, fulls []string
	for _, pkg := range pkgs {
		if full, ok := s.covered(tierreuse.Result{Package: pkg, Passed: true, Flags: flags}); ok {
			hits, fulls = append(hits, pkg), append(fulls, full)
			continue
		}
		kept = append(kept, pkg)
	}
	if len(hits) == 0 {
		return run, nil
	}
	s.commitSkips(hits, fulls)
	if len(kept) == 0 {
		return nil, hits
	}
	return append(flagArgs, kept...), hits
}

func (s *scanShadow) covered(r tierreuse.Result) (string, bool) {
	if !s.cacheable(r) {
		return "", false
	}
	key, err := s.keyOf(r)
	if err != nil {
		s.degrade("key for the skip: " + err.Error())
		return "", false
	}
	_, hit := s.store.Lookup(key.File, nil)
	return key.Full, hit
}

func (s *scanShadow) commitSkips(hits, fulls []string) {
	s.packages += len(hits)
	s.skipped += len(hits)
	s.hits = append(s.hits, hits...)
	for range hits {
		s.records = append(s.records, stagescore.Record{Decision: stagescore.WouldSkip, Outcome: stagescore.Passed})
	}
	for _, full := range fulls {
		s.settled[full] = true
	}
}

func (s *scanShadow) note(w io.Writer) {
	if s == nil {
		return
	}
	line := fmt.Sprintf("[%s] verdict store: recorded %d green package(s) under gate %s; %d uncacheable, %d unkeyed, %d store error(s)",
		s.gate, s.recorded, s.gate, s.uncacheable, s.unkeyed, s.storeErrors)
	if s.degraded != "" {
		line += "; degraded: " + s.degraded
	}
	fmt.Fprintln(w, line)
	s.emitTally()
}
