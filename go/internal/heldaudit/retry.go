package heldaudit

import (
	"context"
	"errors"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/heldproposal"
)

type Summary struct {
	Retried int
	Skipped int
	Failed  int
}

type Sweep struct {
	Dispatcher
	Workspace func(cycle int) string
	Busy      func() (bool, error)
}

func (s Sweep) Run(ctx context.Context) (Summary, error) {
	var sum Summary
	records, err := heldproposal.ReadRecords(s.EvolveDir)
	if err != nil {
		return sum, err
	}
	var errs []error
	for _, rec := range records {
		waiting, err := s.waiting(rec)
		if err != nil {
			errs = append(errs, err)
		}
		if !waiting {
			continue
		}
		if err := s.retry(ctx, rec, &sum); err != nil {
			errs = append(errs, err)
		}
	}
	return sum, errors.Join(errs...)
}

func (s Sweep) retry(ctx context.Context, rec heldproposal.Record, sum *Summary) error {
	busy, err := s.Busy()
	if busy || err != nil {
		sum.Skipped++
		return err
	}
	if err := s.Dispatch(ctx, s.Workspace(rec.Cycle), rec); err != nil {
		sum.Failed++
		return err
	}
	sum.Retried++
	return nil
}

func (s Sweep) waiting(rec heldproposal.Record) (bool, error) {
	if rec.Status != heldproposal.StatusHeld {
		return false, nil
	}
	report, _, found, err := heldproposal.ReadAuditReport(s.EvolveDir, rec.Cycle)
	if err != nil || !found || report.Verdict != heldproposal.AuditWait {
		return false, err
	}
	return retriable(report.Reason), nil
}

func retriable(reason string) bool {
	return strings.HasPrefix(reason, heldproposal.WaitShipWindowHeld+":") || strings.HasPrefix(reason, heldproposal.WaitPortNotWired+":")
}
