package signalcenter

import (
	"strings"
	"testing"
)

func TestRegistry_TheShipWindowCodesAreOwnedByTheShipModuleWithTheirFields(t *testing.T) {
	t.Parallel()
	for code, fields := range map[Code][]string{
		CodeShipWindowAcquired: {"fields.holder", "fields.wait_ms", "fields.outcome"},
		CodeShipWindowReleased: {"fields.holder", "fields.hold_ms", "fields.outcome"},
		CodeShipWindowWaiting:  {"fields.holder", "fields.wait_ms", "fields.position", "fields.queue_len", "fields.owner_pid", "fields.beat_ms"},
	} {
		owner, registered := IsRegistered(code)
		if !registered || owner != ModuleShip || !code.BelongsTo(ModuleShip) {
			t.Errorf("%s owner = %q (registered %v), want the ship module", code, owner, registered)
		}
		var doc string
		for _, d := range RegisteredCodes()[ModuleShip] {
			if d.Code == code {
				doc = d.Doc
			}
		}
		for _, field := range fields {
			if !strings.Contains(doc, field) {
				t.Errorf("%s doc %q does not name %s", code, doc, field)
			}
		}
	}
}
