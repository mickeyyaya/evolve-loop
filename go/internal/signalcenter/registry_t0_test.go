package signalcenter

import (
	"strings"
	"testing"
)

func TestRegistry_TheT0HostCodesAreOwnedByTheHostModuleWithTheirFields(t *testing.T) {
	t.Parallel()
	for code, fields := range map[Code][]string{
		CodeHostComposedVerify: {"fields.site", "fields.ms", "fields.outcome", "fields.carried", "fields.gates", "fields.causes", "fields.attribution_ms"},
		CodeHostTestRusage:     {"fields.source", "fields.step", "fields.wall_ms", "fields.user_s", "sys_s", "peak_rss_mb", "fields.exit", "fields.usage"},
	} {
		owner, registered := IsRegistered(code)
		if !registered || owner != ModuleHost || !code.BelongsTo(ModuleHost) {
			t.Errorf("%s owner = %q (registered %v), want the host module", code, owner, registered)
		}
		var doc string
		for _, d := range RegisteredCodes()[ModuleHost] {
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
