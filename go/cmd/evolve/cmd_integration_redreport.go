package main

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
)

type redReportCI struct {
	ci   integration.LocalCI
	warn io.Writer
}

func (c redReportCI) Open(ctx context.Context, b integration.Batch) (integration.PR, error) {
	return c.ci.Open(ctx, b)
}

func (c redReportCI) Rerun(ctx context.Context, pr integration.PR) error {
	return c.ci.Rerun(ctx, pr)
}

func (c redReportCI) Watch(ctx context.Context, pr integration.PR) (integration.Verdict, error) {
	verdict, err := c.ci.Watch(ctx, pr)
	if err != nil || verdict != integration.Red {
		return verdict, err
	}
	c.reportRed(pr.Tip)
	return verdict, nil
}

func (c redReportCI) reportRed(tip string) {
	if c.warn == nil {
		return
	}
	rec, coverage, err := c.ci.Read(tip)
	if err != nil || coverage == integration.Absent {
		return
	}
	for _, tier := range rec.Tiers {
		if tier.Green {
			continue
		}
		body := redTierBody(tier.Output)
		if body == "" {
			continue
		}
		fmt.Fprintf(c.warn, "red tier %s (%s):\n%s", tier.Name, integration.ShortSHA(tip), body)
	}
}

func redTierBody(output string) string {
	if body := integration.FailureLines(output); body != "" {
		return body
	}
	if trimmed := strings.TrimSpace(output); trimmed != "" {
		return trimmed + "\n"
	}
	return ""
}
