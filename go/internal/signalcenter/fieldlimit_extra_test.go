package signalcenter

import (
	"reflect"
	"testing"
)

func TestFieldLimit_EdgeCasesAndCoverage(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		doc  string
		want []string
	}{
		{"prefixed identifier ignored", "myfields.hidden and fields.visible", []string{"visible"}},
		{"invalid key after fields dot ignored", "fields.1bad and fields.good", []string{"good"}},
		{"list item starting with fields dot", "fields.first, fields.second", []string{"first", "second"}},
		{"non-key after comma stops list", "fields.first, 99bottles", []string{"first"}},
		{"and prefix without space is treated as key", "fields.first, andy", []string{"andy", "first"}},
		{"overlong key and mixed case rejected", "fields.abcdefghijklmnopqrstuvwxyz0123456 fields.aB fields.ok", []string{"ok"}},
		{"nested and unclosed parens", "fields.a (outer (inner)), b fields.c (unclosed", []string{"a", "b", "c"}},
		{"stray close paren ends assigned value", "fields.a=b) c", []string{"a"}},
		{"assigned values before comma or semicolon", "fields.step=dispatch (v1), cli, cause = a / b; fields.tail = (x) done", []string{"cause", "cli", "step", "tail"}},
	}
	for _, tc := range cases {
		if got := DeclaredFieldKeys(tc.doc); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: DeclaredFieldKeys = %v, want %v", tc.name, got, tc.want)
		}
	}

	docs := map[Module][]CodeDoc{
		ModuleShip: {
			{Code: "SHIP_Z", Doc: docDeclaring(numberedKeys(MaxFields + 1))},
			{Code: "SHIP_A", Doc: docDeclaring(numberedKeys(MaxFields + 1))},
		},
		ModuleAudit: {
			{Code: "AUDIT_A", Doc: docDeclaring(numberedKeys(MaxFields + 1))},
		},
	}
	got := FieldOverflows(docs)
	if len(got) != 3 || got[0].Code != "AUDIT_A" || got[1].Code != "SHIP_A" || got[2].Code != "SHIP_Z" {
		t.Errorf("FieldOverflows sorted by module then code, got %+v", got)
	}
}

func TestEmit_EmptyCodeWithOverLimitFieldsUsesNormalizedCodeInDrift(t *testing.T) {
	t.Parallel()
	e := overLimitEvent(numberedKeys(MaxFields + 2))
	e.Code = ""
	got := emitAndCollect(e)
	drifts := driftsOf(got)
	if len(drifts) != 1 || drifts[0].Fields["code"] != string(CodeMissingCode) {
		t.Errorf("expected drift naming normalized CodeMissingCode, got %+v", drifts)
	}
}
