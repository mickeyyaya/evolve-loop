package core

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/dispositionrouter"
	"github.com/mickeyyaya/evolve-loop/go/internal/explanationdocs"
	"github.com/mickeyyaya/evolve-loop/go/internal/inboxbatch"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

const classSegment = "|class-"

var classCountedLayers = map[string]bool{dispositionrouter.LayerPipelineCode: true, dispositionrouter.LayerHarness: true, dispositionrouter.LayerInfra: true}

var floorFailureCount = regexp.MustCompile(regexp.QuoteMeta(floorReasonHead) + `(\d+)` + regexp.QuoteMeta(floorReasonCount))

func failingChecks(reasons []string) []string {
	set := map[string]bool{}
	for _, r := range reasons {
		m := floorFailureCount.FindStringSubmatch(r)
		if m == nil {
			continue
		}
		total, _ := strconv.Atoi(m[1])
		explained := strings.Count(r, floorFailureSeparator+explanationdocs.FailurePrefix)
		set[explanationFloorCheckName] = set[explanationFloorCheckName] || explained > 0
		set[composedFloorCheckName] = set[composedFloorCheckName] || total > explained
	}
	var out []string
	for name, failed := range set {
		if failed {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

type failureClassKey struct {
	phase, preClass, layer string
	checks                 []string
}

func (k failureClassKey) fingerprint() string {
	sum := sha256.Sum256([]byte(k.phase + "\x00" + k.preClass + "\x00" + strings.Join(k.checks, ",") + "\x00" + k.layer))
	return k.phase + "|" + k.preClass + classSegment + hex.EncodeToString(sum[:])[:12]
}

func recordFailureClass(workspace string, now func() time.Time) (FailureDigest, error) {
	record, ok := failureDigestRecordPath(workspace)
	if !ok {
		return FailureDigest{}, nil
	}
	var disp disposition
	if err := readJSONFile(filepath.Join(workspace, "disposition.json"), &disp); err != nil {
		return FailureDigest{}, fmt.Errorf("read the disposition: %w", err)
	}
	var d FailureDigest
	if err := readJSONFile(record, &d); err != nil {
		return d, fmt.Errorf("read the harness digest record: %w", err)
	}
	if !classCountedLayers[disp.RootCause.Layer] {
		return d, nil
	}
	phase, _, _ := strings.Cut(d.Fingerprint, "|")
	d.ClassFingerprint, d.ClassLayer = failureClassKey{phase: phase, preClass: d.PreClass, layer: disp.RootCause.Layer, checks: d.Checks}.fingerprint(), disp.RootCause.Layer
	priors, err := priorClassOccurrences(record, d.ClassFingerprint)
	if err != nil {
		return d, err
	}
	d.ClassRecurrence, d.ClassRecordedAt = len(priors)+1, now().UTC().Format(time.RFC3339Nano)
	dec := dispositionrouter.Decide(d.PreClass, d.ClassRecurrence, disp.Routing)
	d.ClassRoute, d.ClassRouteReason = dec.Route, dec.Reason
	if err := persistFailureDigest(workspace, d); err != nil {
		return d, err
	}
	occurrences := append(priors, d)
	slices.SortFunc(occurrences, func(a, b FailureDigest) int { return cmp.Compare(a.Cycle, b.Cycle) })
	return d, stageClassEscalation(filepath.Dir(filepath.Dir(record)), d, occurrences)
}

const maxCauseLines = 3

func firstErrorLines(reasons []string) []string {
	var out []string
	for _, r := range reasons {
		if isBoilerplateRouterReason(r) {
			continue
		}
		var body []string
		for _, line := range strings.Split(r, "\n") {
			t := strings.TrimSpace(line)
			if t == "" || floorFailureCount.MatchString(t) {
				continue
			}
			body = append(body, t)
			if len(out)+len(body) == maxCauseLines {
				break
			}
		}
		if len(body) == 0 {
			if t := strings.TrimSpace(r); t != "" {
				body = append(body, t)
			}
		}
		out = append(out, body...)
		if len(out) >= maxCauseLines {
			return out[:maxCauseLines]
		}
	}
	return out
}

func hasReadableCause(d FailureDigest) bool {
	return !d.Unexplained || len(d.Checks) > 0 || len(d.ErrorLines) > 0
}

func causeItemID(fingerprint string) string {
	parts := strings.Split(fingerprint, "|")
	return "failure-class-cause-" + parts[len(parts)-1]
}

func groupByFingerprint(occurrences []FailureDigest) [][]FailureDigest {
	idx := map[string]int{}
	var groups [][]FailureDigest
	for _, occ := range occurrences {
		if i, ok := idx[occ.Fingerprint]; ok {
			groups[i] = append(groups[i], occ)
			continue
		}
		idx[occ.Fingerprint] = len(groups)
		groups = append(groups, []FailureDigest{occ})
	}
	return groups
}

func classCauseItems(class string, occurrences []FailureDigest) []dispositionrouter.AutofileItem {
	groups := groupByFingerprint(occurrences)
	items := make([]dispositionrouter.AutofileItem, 0, len(groups))
	acceptance := []string{fmt.Sprintf("Root cause fixed so failure class %s stops recurring", class)}
	for _, group := range groups {
		fp := group[0].Fingerprint
		items = append(items, dispositionrouter.AutofileItem{
			ID:         causeItemID(fp),
			Title:      fmt.Sprintf("Fix recurring failure %s in class %s (%d occurrences)", fp, class, len(group)),
			Summary:    classEscalationSummary(group),
			Acceptance: acceptance,
			Recurrence: len(group),
		})
	}
	return items
}

func classItemID(class string) string {
	_, hash, _ := strings.Cut(class, classSegment)
	return "failure-class-" + hash
}

func stageClassEscalation(evolveDir string, d FailureDigest, occurrences []FailureDigest) error {
	if d.ClassRoute != dispositionrouter.RouteConsole {
		return nil
	}
	if d.ClassRecurrence == 1 && !hasReadableCause(d) {
		return nil
	}
	pol, perr := policy.Load(filepath.Join(evolveDir, "policy.json"))
	if perr != nil {
		perr = fmt.Errorf("load the policy for the autofile weight: %w", perr)
	}
	_, serr := dispositionrouter.StageIntent(filepath.Join(evolveDir, "escalations"), dispositionrouter.Intent{
		Action:        dispositionrouter.ActionAutofile,
		Route:         dispositionrouter.RouteConsole,
		ItemID:        classItemID(d.ClassFingerprint),
		Title:         fmt.Sprintf("Stop recurring failure class %s (%d occurrences)", d.ClassFingerprint, d.ClassRecurrence),
		Summary:       classEscalationSummary(occurrences),
		Acceptance:    []string{fmt.Sprintf("Root cause fixed so failure class %s stops recurring", d.ClassFingerprint)},
		Pattern:       d.ClassFingerprint,
		Cycle:         d.Cycle,
		Recurrence:    d.ClassRecurrence,
		Weight:        pol.RetroAutofileDefaultWeight(),
		Reason:        d.ClassRouteReason,
		PriorityClass: inboxbatch.ClassCorrectness,
		Items:         classCauseItems(d.ClassFingerprint, occurrences),
	})
	return errors.Join(perr, serr)
}

func classEscalationSummary(occurrences []FailureDigest) string {
	lines := make([]string, 0, len(occurrences))
	for _, occ := range occurrences {
		phase, _, _ := strings.Cut(occ.Fingerprint, "|")
		lines = append(lines, fmt.Sprintf("cycle %d: phase=%s pre_class=%s layer=%s checks=[%s] fingerprint=%s",
			occ.Cycle, phase, occ.PreClass, occ.ClassLayer, strings.Join(occ.Checks, ", "), occ.Fingerprint))
		for _, el := range occ.ErrorLines {
			lines = append(lines, "  error: "+el)
		}
	}
	return strings.Join(lines, "\n")
}

func withRecordedClass(workspace string, d FailureDigest) FailureDigest {
	record, ok := failureDigestRecordPath(workspace)
	var prior FailureDigest
	if !ok || readJSONFile(record, &prior) != nil || prior.Fingerprint != d.Fingerprint {
		return d
	}
	d.ClassFingerprint, d.ClassLayer, d.ClassRecurrence, d.ClassRecordedAt = prior.ClassFingerprint, prior.ClassLayer, prior.ClassRecurrence, prior.ClassRecordedAt
	d.ClassRoute, d.ClassRouteReason = prior.ClassRoute, prior.ClassRouteReason
	return d
}

func priorClassOccurrences(record, class string) ([]FailureDigest, error) {
	digestsDir := filepath.Dir(record)
	resolved, err := loadResolvedFingerprintTimes(filepath.Dir(digestsDir))
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(digestsDir)
	if err != nil {
		return nil, fmt.Errorf("list the digest records: %w", err)
	}
	var priors []FailureDigest
	for _, e := range entries {
		path := filepath.Join(digestsDir, e.Name())
		if path == record || e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		var prior FailureDigest
		if err := readJSONFile(path, &prior); err != nil {
			return nil, fmt.Errorf("read the digest record %s: %w", e.Name(), err)
		}
		if prior.ClassFingerprint == class && classRecordedAfter(prior, resolved[class]) {
			priors = append(priors, prior)
		}
	}
	return priors, nil
}

func classRecordedAfter(d FailureDigest, resolvedAt time.Time) bool {
	at, err := time.Parse(time.RFC3339Nano, d.ClassRecordedAt)
	return err == nil && at.After(resolvedAt)
}

func readJSONFile(path string, into any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, into)
}
