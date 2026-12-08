package gc

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/gcpolicy"
)

const (
	ReviewVerdictPASS   = "PASS"
	ReviewVerdictFAIL   = "FAIL"
	ReviewVerdictSHADOW = "SHADOW"

	ReviewActionNone         = "none"
	ReviewActionRetryApply   = "retry-apply"
	ReviewActionFileItem     = "file-item"
	ReviewActionConsoleRoute = "console-route"
)

type ReviewReading struct {
	Reading string `json:"reading"`
	Verdict string `json:"verdict"`
}

type ReviewRow struct {
	Check     string          `json:"check"`
	Row       string          `json:"row"`
	Reading   string          `json:"reading"`
	Threshold string          `json:"threshold"`
	Verdict   string          `json:"verdict"`
	Action    string          `json:"action"`
	Readings  []ReviewReading `json:"readings,omitempty"`
}

type ReviewRecord struct {
	Wave       int         `json:"wave"`
	Verdict    string      `json:"verdict"`
	RecordedAt string      `json:"recorded_at"`
	Rows       []ReviewRow `json:"rows"`
}

type ReviewDiskReading struct {
	Name       string
	Reading    string
	Threshold  string
	UnderWarn  bool
	Unreadable string
}

type ReviewOptions struct {
	Wave         int
	Context      CheckContext
	DiskReadings []ReviewDiskReading
	GoCacheError error
	Now          func() time.Time
}

type reviewCheckSpec struct {
	defaultRetry  bool
	defaultAction string
	shadowStage   func(Policy) bool
	threshold     func(Policy) string
}

var reviewChecks = map[string]reviewCheckSpec{
	"worktrees": {
		defaultAction: ReviewActionConsoleRoute,
		threshold: func(p Policy) string {
			return fmt.Sprintf("0 item(s) (keep_recent=%d, min_age=%dm)", p.Worktrees.KeepRecent, p.Worktrees.MinAgeMinutes)
		},
	},
	"temp": {
		defaultRetry:  true,
		defaultAction: ReviewActionRetryApply,
		threshold: func(p Policy) string {
			return fmt.Sprintf("0 item(s) (ttl=%dh)", p.PipelineTempHours())
		},
	},
	"branches": {
		defaultAction: ReviewActionConsoleRoute,
		shadowStage:   func(p Policy) bool { return RemoteStage(p.RemoteStage()) != RemoteStageEnforce },
		threshold: func(p Policy) string {
			return fmt.Sprintf("0 item(s) (closed_grace=%dd, stage=%s)", int(p.Branches.ClosedGrace().Hours()/24), p.RemoteStage())
		},
	},
	"rundirs": {
		defaultAction: ReviewActionConsoleRoute,
		threshold: func(p Policy) string {
			d := p.WithDefaults()
			return fmt.Sprintf("0 item(s) (keep_full=%d, delete_after=%dd)", d.Runs.KeepFull, d.Runs.DeleteAfterDays)
		},
	},
	"processes": {
		defaultRetry:  true,
		defaultAction: ReviewActionRetryApply,
		threshold: func(p Policy) string {
			return fmt.Sprintf("0 item(s) (ttl=%dh)", p.TempTTLHours)
		},
	},
	"gocache": {
		defaultRetry:  true,
		defaultAction: ReviewActionRetryApply,
		threshold: func(p Policy) string {
			return fmt.Sprintf("0 item(s) (ttl=%dh, cap=%s)", p.GoCacheTTLHours, reviewBytes(p.GoCacheMaxBytes()))
		},
	},
}

func missingReviewRows(checks []Check) []string {
	var missing []string
	for _, chk := range checks {
		if _, ok := reviewChecks[chk.Name()]; !ok {
			missing = append(missing, chk.Name())
		}
	}
	return missing
}

func RunReview(ctx context.Context, opts ReviewOptions) ReviewRecord {
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	var rows []ReviewRow
	for _, chk := range DefaultChecks() {
		if chk.Name() == "gocache" {
			rows = append(rows, reviewGoCache(ctx, chk, opts.Context, opts.GoCacheError)...)
			continue
		}
		rows = append(rows, reviewStandardCheck(ctx, chk, opts.Context, reviewChecks[chk.Name()]))
	}
	for _, d := range opts.DiskReadings {
		rows = append(rows, reviewDiskRow(d, opts.Context.Policy.Review))
	}
	verdict := ReviewVerdictPASS
	for _, r := range rows {
		if r.Verdict == ReviewVerdictFAIL {
			verdict = ReviewVerdictFAIL
			break
		}
	}
	return ReviewRecord{
		Wave:       opts.Wave,
		Verdict:    verdict,
		RecordedAt: nowFn().UTC().Format(time.RFC3339),
		Rows:       rows,
	}
}

func isPlannedCheckItem(it CheckItem) bool {
	switch it.Action {
	case "keep", string(tempActionKeepFresh), string(tempActionSpareHeld), string(tempActionSpareUnknown):
		return false
	default:
		return true
	}
}

func scanCheckPlanned(ctx context.Context, chk Check, cc CheckContext) (int, string, error) {
	items, err := chk.Scan(ctx, cc)
	if err != nil {
		return 0, fmt.Sprintf("error: %v", err), err
	}
	planned := 0
	for _, it := range items {
		if isPlannedCheckItem(it) {
			planned++
		}
	}
	return planned, fmt.Sprintf("%d item(s)", planned), nil
}

func reviewStandardCheck(ctx context.Context, chk Check, cc CheckContext, spec reviewCheckSpec) ReviewRow {
	threshold := spec.threshold(cc.Policy)
	planned, reading, err := scanCheckPlanned(ctx, chk, cc)
	if err == nil && planned == 0 {
		return ReviewRow{Check: chk.Name(), Row: "items", Reading: reading, Threshold: threshold, Verdict: ReviewVerdictPASS, Action: ReviewActionNone}
	}
	if err == nil && spec.shadowStage != nil && spec.shadowStage(cc.Policy) {
		return ReviewRow{Check: chk.Name(), Row: "items", Reading: reading, Threshold: threshold, Verdict: ReviewVerdictSHADOW, Action: ReviewActionNone}
	}
	action := resolveReviewAction(cc.Policy.Review, chk.Name(), spec.defaultRetry, spec.defaultAction)
	row := ReviewRow{Check: chk.Name(), Row: "items", Reading: reading, Threshold: threshold, Verdict: ReviewVerdictFAIL, Action: action}
	if action == ReviewActionRetryApply {
		afterReading, afterVerdict := retryStandardCheck(ctx, chk, cc)
		row.Readings = []ReviewReading{
			{Reading: reading, Verdict: ReviewVerdictFAIL},
			{Reading: afterReading, Verdict: afterVerdict},
		}
	}
	return row
}

func retryStandardCheck(ctx context.Context, chk Check, cc CheckContext) (string, string) {
	if err := chk.Apply(ctx, cc); err != nil {
		return fmt.Sprintf("apply error: %v", err), ReviewVerdictFAIL
	}
	planned, reading, err := scanCheckPlanned(ctx, chk, cc)
	if err != nil || planned > 0 {
		return reading, ReviewVerdictFAIL
	}
	return reading, ReviewVerdictPASS
}

func resolveReviewAction(rev gcpolicy.ReviewPolicy, check string, defaultRetry bool, defaultAction string) string {
	cfg, hasCfg := rev.Checks[check]
	retryAllowed := defaultRetry
	if hasCfg {
		retryAllowed = cfg.RetryAllowed(defaultRetry)
	}
	action := defaultAction
	if hasCfg && cfg.Action != "" {
		action = cfg.Action
	}
	if action == ReviewActionRetryApply && !retryAllowed {
		return ReviewActionConsoleRoute
	}
	if action == ReviewActionRetryApply || action == ReviewActionFileItem || action == ReviewActionConsoleRoute {
		return action
	}
	return ReviewActionConsoleRoute
}

func reviewGoCache(ctx context.Context, chk Check, cc CheckContext, dirErr error) []ReviewRow {
	pol := cc.Policy
	capBytes := pol.GoCacheMaxBytes()
	tolPct := pol.Review.CounterTolerancePct()
	sizeThresh := reviewBytes(capBytes)
	counterThresh := fmt.Sprintf("<=%.1f%%", tolPct)
	itemsThresh := reviewChecks["gocache"].threshold(pol)
	if dirErr != nil {
		msg := fmt.Sprintf("error: %v", dirErr)
		act := resolveReviewAction(pol.Review, "gocache", false, ReviewActionConsoleRoute)
		return []ReviewRow{
			{Check: "gocache", Row: "size", Reading: msg, Threshold: sizeThresh, Verdict: ReviewVerdictFAIL, Action: act},
			{Check: "gocache", Row: "counter", Reading: msg, Threshold: counterThresh, Verdict: ReviewVerdictFAIL, Action: act},
			{Check: "gocache", Row: "items", Reading: msg, Threshold: itemsThresh, Verdict: ReviewVerdictFAIL, Action: act},
		}
	}
	sizeRow, counterRow, itemsRow := measureGoCache(ctx, chk, cc, capBytes, tolPct, sizeThresh, counterThresh, itemsThresh)
	if (sizeRow.Verdict == ReviewVerdictFAIL && sizeRow.Action == ReviewActionRetryApply) ||
		(itemsRow.Verdict == ReviewVerdictFAIL && itemsRow.Action == ReviewActionRetryApply) {
		var afterSize, afterItems ReviewReading
		if err := chk.Apply(ctx, cc); err != nil {
			msg := fmt.Sprintf("apply error: %v", err)
			afterSize = ReviewReading{Reading: msg, Verdict: ReviewVerdictFAIL}
			afterItems = ReviewReading{Reading: msg, Verdict: ReviewVerdictFAIL}
		} else {
			ns, _, ni := measureGoCache(ctx, chk, cc, capBytes, tolPct, sizeThresh, counterThresh, itemsThresh)
			afterSize = ReviewReading{Reading: ns.Reading, Verdict: ns.Verdict}
			afterItems = ReviewReading{Reading: ni.Reading, Verdict: ni.Verdict}
		}
		if sizeRow.Verdict == ReviewVerdictFAIL && sizeRow.Action == ReviewActionRetryApply {
			sizeRow.Readings = []ReviewReading{{Reading: sizeRow.Reading, Verdict: ReviewVerdictFAIL}, afterSize}
		}
		if itemsRow.Verdict == ReviewVerdictFAIL && itemsRow.Action == ReviewActionRetryApply {
			itemsRow.Readings = []ReviewReading{{Reading: itemsRow.Reading, Verdict: ReviewVerdictFAIL}, afterItems}
		}
	}
	return []ReviewRow{sizeRow, counterRow, itemsRow}
}

var (
	reviewAllocatedBytes = allocatedBytes
	reviewTrimAllocBytes = goCacheTrimAllocatedBytes
)

func measureGoCache(ctx context.Context, chk Check, cc CheckContext, capBytes int64, tolPct float64, sizeThresh, counterThresh, itemsThresh string) (sizeRow, counterRow, itemsRow ReviewRow) {
	retryAct := resolveReviewAction(cc.Policy.Review, "gocache", true, ReviewActionRetryApply)
	counterAct := resolveReviewAction(cc.Policy.Review, "gocache", false, ReviewActionFileItem)
	var rootAlloc, countedAlloc int64
	var allocErr error
	var listErrs []string
	if cc.GoCache.Dir != "" {
		rootAlloc, allocErr = reviewAllocatedBytes(cc.GoCache.Dir)
		countedAlloc, listErrs = reviewTrimAllocBytes(cc.GoCache.Dir)
	}
	if allocErr != nil {
		sizeRow = ReviewRow{Check: "gocache", Row: "size", Reading: fmt.Sprintf("error: %v", allocErr), Threshold: sizeThresh, Verdict: ReviewVerdictFAIL, Action: retryAct}
	} else if rootAlloc > capBytes {
		sizeRow = ReviewRow{Check: "gocache", Row: "size", Reading: reviewBytes(rootAlloc), Threshold: sizeThresh, Verdict: ReviewVerdictFAIL, Action: retryAct}
	} else {
		sizeRow = ReviewRow{Check: "gocache", Row: "size", Reading: reviewBytes(rootAlloc), Threshold: sizeThresh, Verdict: ReviewVerdictPASS, Action: ReviewActionNone}
	}
	if allocErr != nil || len(listErrs) > 0 {
		msg := strings.Join(listErrs, "; ")
		if allocErr != nil {
			msg = allocErr.Error()
		}
		counterRow = ReviewRow{Check: "gocache", Row: "counter", Reading: "error: " + msg, Threshold: counterThresh, Verdict: ReviewVerdictFAIL, Action: counterAct}
	} else {
		pct := counterDiffPct(rootAlloc, countedAlloc)
		reading := fmt.Sprintf("%s vs %s (%.1f%%)", reviewBytes(countedAlloc), reviewBytes(rootAlloc), pct)
		verdict, action := ReviewVerdictPASS, ReviewActionNone
		if pct > tolPct {
			verdict, action = ReviewVerdictFAIL, counterAct
		}
		counterRow = ReviewRow{Check: "gocache", Row: "counter", Reading: reading, Threshold: counterThresh, Verdict: verdict, Action: action}
	}
	planned, itemsReading, scanErr := scanCheckPlanned(ctx, chk, cc)
	if scanErr != nil || planned > 0 {
		itemsRow = ReviewRow{Check: "gocache", Row: "items", Reading: itemsReading, Threshold: itemsThresh, Verdict: ReviewVerdictFAIL, Action: retryAct}
	} else {
		itemsRow = ReviewRow{Check: "gocache", Row: "items", Reading: itemsReading, Threshold: itemsThresh, Verdict: ReviewVerdictPASS, Action: ReviewActionNone}
	}
	return sizeRow, counterRow, itemsRow
}

func counterDiffPct(rootAlloc, countedAlloc int64) float64 {
	denom := max(rootAlloc, countedAlloc)
	if denom <= 0 {
		return 0
	}
	return math.Abs(float64(rootAlloc-countedAlloc)) * 100 / float64(denom)
}

func reviewDiskRow(d ReviewDiskReading, rev gcpolicy.ReviewPolicy) ReviewRow {
	if d.Unreadable != "" {
		return ReviewRow{
			Check:     "disk",
			Row:       d.Name,
			Reading:   d.Unreadable,
			Threshold: d.Threshold,
			Verdict:   ReviewVerdictFAIL,
			Action:    resolveReviewAction(rev, "disk", false, ReviewActionConsoleRoute),
		}
	}
	if d.UnderWarn {
		return ReviewRow{
			Check:     "disk",
			Row:       d.Name,
			Reading:   d.Reading,
			Threshold: d.Threshold,
			Verdict:   ReviewVerdictFAIL,
			Action:    resolveReviewAction(rev, "disk", false, ReviewActionConsoleRoute),
		}
	}
	return ReviewRow{
		Check:     "disk",
		Row:       d.Name,
		Reading:   d.Reading,
		Threshold: d.Threshold,
		Verdict:   ReviewVerdictPASS,
		Action:    ReviewActionNone,
	}
}

func reviewBytes(b int64) string {
	return fmt.Sprintf("%.2f GB", float64(b)/1e9)
}
