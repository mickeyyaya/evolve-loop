package signalcenter

import (
	"errors"
	"testing"
)

func TestAPI_ListenerOptionConflictAndFormatLineNamed(t *testing.T) {
	t.Parallel()
	var seen Event
	var l Listener = func(e Event) { seen = e }
	opts := []Option{WithPID(3), WithRecentLimit(2)}
	c := New(opts...)
	c.Subscribe(l)
	c.Emit(infoEvent("named"))
	if seen.PID != 3 || seen.Reason != "named" {
		t.Errorf("Listener and Option behave as their anonymous twins: %+v", seen)
	}
	var conflict Conflict
	conflict.Code, conflict.Module, conflict.OtherModule = "SHIP_X_Y", ModuleShip, ModuleAudit
	if conflict.Code != "SHIP_X_Y" {
		t.Error("Conflict is a plain record")
	}
	line := FormatLine(Event{Module: ModuleShip, Kind: KindShipLanded, Severity: SeverityInfo, Seq: 9, Origin: "Landing.Land", Reason: "landed"})
	if line != "[ship] ship.landed INFO seq=9 origin=Landing.Land — landed" {
		t.Errorf("FormatLine is the one line format: %q", line)
	}
	var doc CodeDoc
	doc.Code, doc.Doc = CodeSinkDropped, "x"
	if doc.Code != CodeSinkDropped {
		t.Error("CodeDoc is a plain record")
	}
	overflows := FieldOverflows(map[Module][]CodeDoc{
		ModuleSignalCenter: {{Code: CodeFieldsTruncated, Doc: "fields.a, b, c, d, e, f, g, h, i, j, k, l, m"}},
	})
	if len(overflows) != 1 || overflows[0].Code != CodeFieldsTruncated || len(DeclaredFieldKeys("fields.a")) != 1 {
		t.Errorf("FieldOverflows and DeclaredFieldKeys flag over-limit docs: %+v", overflows)
	}
	if CodeLatencyCallSpan == "" {
		t.Error("CodeLatencyCallSpan is registered")
	}
}

func TestAPI_SixPartsCompareAndPartErrorNamed(t *testing.T) {
	t.Parallel()
	parts := SixParts{
		Operation: "op",
		Item:      "item-1",
		Cause:     "cause-1",
		Evidence:  "ev-1",
		Impact:    "impact-1",
		NextStep:  "next-1",
	}
	text := parts.Text()
	if err := CompareSixParts(text, parts); err != nil {
		t.Fatalf("CompareSixParts valid: %v", err)
	}
	var perr *PartError
	if err := CompareSixParts("operation: op", parts); !errors.As(err, &perr) || perr.Part != "item" || len(perr.Error()) == 0 {
		t.Errorf("CompareSixParts missing part = %v, want *PartError naming item", err)
	}
}
