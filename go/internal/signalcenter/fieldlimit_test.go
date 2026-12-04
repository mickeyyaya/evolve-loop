package signalcenter

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

const latencySpanDocAsRegisteredBeforeTheFieldLimitGuard = "a timed unit closed. fields.span, parent, trace, layer (L0 to L4), name, api, class (work or wait), wait (the kind of a wait), mode (sync or async), start, end (RFC 3339 with nanoseconds), ms, clock (mono, wall or virtual) and source name the span; an L0 call span also carries ttft_ms, ttft_source, tokens_in, tokens_out and cache_read"

func numberedKeys(n int) []string {
	keys := make([]string, n)
	for i := range keys {
		keys[i] = fmt.Sprintf("k%02d", i+1)
	}
	return keys
}

func docDeclaring(keys []string) string {
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = "fields." + k + " is a value"
	}
	return "a test code. " + strings.Join(parts, ", ")
}

func TestFieldLimit_DeclaredFieldKeysReadsTheKeysACodeDocNames(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		doc  string
		want []string
	}{
		{"three keys each named with its own fields. prefix", "a lane asked. fields.holder is ship, fields.wait_ms is the time, and fields.outcome is acquired", []string{"holder", "outcome", "wait_ms"}},
		{"a list after one fields. prefix with a parenthesised aside", "no higher tier. fields.role, family, from (current tier), and to (next tier, or none)", []string{"family", "from", "role", "to"}},
		{"no key named", "an event carried no reason", nil},
		{"a repeated key counts once", "fields.a is x. fields.a is y", []string{"a"}},
	}
	for _, tc := range cases {
		if got := DeclaredFieldKeys(tc.doc); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: DeclaredFieldKeys = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestFieldLimit_DeclaredFieldKeysCountsTheLatencySpanDocPastTheLimit(t *testing.T) {
	t.Parallel()
	got := DeclaredFieldKeys(latencySpanDocAsRegisteredBeforeTheFieldLimitGuard)
	if len(got) <= MaxFields {
		t.Fatalf("the latency span doc names at least 14 keys, DeclaredFieldKeys found %d: %v", len(got), got)
	}
	have := map[string]bool{}
	for _, k := range got {
		have[k] = true
	}
	for _, want := range []string{"span", "parent", "layer", "ms", "clock"} {
		if !have[want] {
			t.Errorf("the key %q the latency span doc names is missing from %v", want, got)
		}
	}
}

func TestFieldLimit_FieldOverflowsNamesEachCodeThatDeclaresMoreThanMaxFields(t *testing.T) {
	t.Parallel()
	docs := map[Module][]CodeDoc{
		ModuleShip: {
			{Code: "SHIP_AT_LIMIT", Doc: docDeclaring(numberedKeys(MaxFields))},
			{Code: "SHIP_OVER_LIMIT", Doc: docDeclaring(numberedKeys(MaxFields + 1))},
		},
		ModuleAudit: {
			{Code: "AUDIT_FAR_OVER", Doc: docDeclaring(numberedKeys(MaxFields + 5))},
			{Code: "AUDIT_NO_FIELDS", Doc: "an audit code with no fields"},
		},
	}
	got := FieldOverflows(docs)
	if len(got) != 2 {
		t.Fatalf("FieldOverflows = %+v, want exactly the two codes over the limit", got)
	}
	names := map[Code]FieldOverflow{}
	for _, o := range got {
		names[o.Code] = o
	}
	over, ok := names["SHIP_OVER_LIMIT"]
	if !ok || over.Module != ModuleShip || len(over.Keys) != MaxFields+1 {
		t.Errorf("SHIP_OVER_LIMIT must be named with its module and its %d keys: %+v", MaxFields+1, got)
	}
	if far, ok := names["AUDIT_FAR_OVER"]; !ok || far.Module != ModuleAudit || len(far.Keys) != MaxFields+5 {
		t.Errorf("AUDIT_FAR_OVER must be named with its module and its %d keys: %+v", MaxFields+5, got)
	}
	if _, flagged := names["SHIP_AT_LIMIT"]; flagged {
		t.Errorf("a code that declares exactly MaxFields (%d) keys fits and must not be flagged", MaxFields)
	}
}

func TestFieldLimit_FieldOverflowsOfNothingIsEmpty(t *testing.T) {
	t.Parallel()
	if got := FieldOverflows(nil); len(got) != 0 {
		t.Errorf("no codes, no overflow: %+v", got)
	}
}

func TestFieldLimit_NoCodeRegisteredInThisPackageDeclaresMoreThanMaxFields(t *testing.T) {
	t.Parallel()
	for _, o := range FieldOverflows(RegisteredCodes()) {
		t.Errorf("%s (module %s) declares %d fields, over MaxFields = %d: %v", o.Code, o.Module, len(o.Keys), MaxFields, o.Keys)
	}
}

func overLimitEvent(keys []string) Event {
	fields := map[string]string{}
	for _, k := range keys {
		fields[k] = "v"
	}
	return Event{Module: ModuleShip, Origin: "Landing.Land", Kind: KindShipError, Code: "SHIP_GIT_PUSH_REJECTED", Severity: SeverityWarn, Reason: "push rejected", Fields: fields}
}

func emitAndCollect(e Event) []Event {
	c := New()
	var got []Event
	c.Subscribe(func(ev Event) { got = append(got, ev) })
	c.Emit(e)
	c.Flush()
	return got
}

func driftsOf(events []Event) []Event {
	var out []Event
	for _, e := range events {
		if e.Code == CodeFieldsTruncated {
			out = append(out, e)
		}
	}
	return out
}

func TestEmit_MoreThanMaxFieldsAlsoEmitsOneDriftWarnNamingTheDroppedKeys(t *testing.T) {
	t.Parallel()
	got := emitAndCollect(overLimitEvent(numberedKeys(15)))
	drifts := driftsOf(got)
	if len(drifts) != 1 {
		t.Fatalf("emitting 15 fields must emit exactly one %s event, got %d in %+v", CodeFieldsTruncated, len(drifts), got)
	}
	d := drifts[0]
	if d.Severity != SeverityWarn || d.Kind != KindRegistryDrift || d.Module != ModuleSignalCenter {
		t.Errorf("the drift is a WARN registry_drift of the signalcenter module: %+v", d)
	}
	if d.Fields["dropped_keys"] != "k12,k13,k14,k15" {
		t.Errorf("fields.dropped_keys must name every key that did not survive, sorted: %q", d.Fields["dropped_keys"])
	}
	if d.Fields["code"] != "SHIP_GIT_PUSH_REJECTED" {
		t.Errorf("fields.code must name the code of the truncated event: %+v", d.Fields)
	}
	if len(got) != 2 {
		t.Fatalf("the truncated event is still delivered beside its drift: %d events", len(got))
	}
	var original Event
	for _, e := range got {
		if e.Code == "SHIP_GIT_PUSH_REJECTED" {
			original = e
		}
	}
	if original.Fields["truncated"] != "4" || len(original.Fields) > MaxFields {
		t.Errorf("the original event keeps at most MaxFields fields and counts the truncation: %+v", original.Fields)
	}
}

func TestEmit_DroppedKeysMatchWhatTheNormalizedEventLost(t *testing.T) {
	t.Parallel()
	in := overLimitEvent(numberedKeys(30))
	got := emitAndCollect(in)
	drifts := driftsOf(got)
	if len(drifts) != 1 {
		t.Fatalf("one drift for one truncated event, got %d", len(drifts))
	}
	lost := map[string]bool{}
	for k := range in.Fields {
		lost[k] = true
	}
	for _, e := range got {
		if e.Code == "SHIP_GIT_PUSH_REJECTED" {
			for k := range e.Fields {
				delete(lost, k)
			}
		}
	}
	named := map[string]bool{}
	for _, k := range strings.Split(drifts[0].Fields["dropped_keys"], ",") {
		named[k] = true
	}
	delete(lost, "truncated")
	if !reflect.DeepEqual(named, lost) {
		t.Errorf("the drift must name exactly the dropped keys: named %v, lost %v", named, lost)
	}
}

func TestEmit_FieldsWithinTheLimitEmitNoDrift(t *testing.T) {
	t.Parallel()
	for _, n := range []int{0, 1, MaxFields} {
		got := emitAndCollect(overLimitEvent(numberedKeys(n)))
		if len(got) != 1 || len(driftsOf(got)) != 0 {
			t.Errorf("%d fields fit: exactly the one event and no drift, got %+v", n, got)
		}
	}
}

func TestEmit_AKeyThatIsNotAValidFieldKeyDoesNotRaiseTheTruncationDrift(t *testing.T) {
	t.Parallel()
	e := overLimitEvent(numberedKeys(3))
	e.Fields["Bad Key"] = "x"
	got := emitAndCollect(e)
	if len(got) != 1 || len(driftsOf(got)) != 0 {
		t.Errorf("a bad key is bounded silently as before; the guard is about MaxFields only: %+v", got)
	}
}

func TestEmit_TheTruncationDriftIsRegisteredToTheSignalcenterModule(t *testing.T) {
	t.Parallel()
	owner, registered := IsRegistered(CodeFieldsTruncated)
	if !registered || owner != ModuleSignalCenter || !CodeFieldsTruncated.BelongsTo(ModuleSignalCenter) {
		t.Fatalf("owner = %q, registered = %v, want %s registered by %s", owner, registered, CodeFieldsTruncated, ModuleSignalCenter)
	}
	if CodeFieldsTruncated != "SIGNALCENTER_FIELDS_TRUNCATED" {
		t.Errorf("the code string changed: %s", CodeFieldsTruncated)
	}
}
