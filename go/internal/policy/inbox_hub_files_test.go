package policy_test

import (
	"reflect"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func TestInboxHubFilesStage_DefaultsToShadowAndReadsEachWord(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		raw  string
		want policy.InboxHubFilesStage
	}{
		{"no policy", `{}`, policy.InboxHubFilesShadow},
		{"empty inbox", `{"inbox":{}}`, policy.InboxHubFilesShadow},
		{"empty curator", `{"inbox":{"curator":{}}}`, policy.InboxHubFilesShadow},
		{"empty hub_files", `{"inbox":{"curator":{"hub_files":{}}}}`, policy.InboxHubFilesShadow},
		{"off", `{"inbox":{"curator":{"hub_files":{"stage":"off"}}}}`, policy.InboxHubFilesOff},
		{"shadow", `{"inbox":{"curator":{"hub_files":{"stage":"shadow"}}}}`, policy.InboxHubFilesShadow},
		{"enforce", `{"inbox":{"curator":{"hub_files":{"stage":"enforce"}}}}`, policy.InboxHubFilesEnforce},
	}
	for _, tc := range tests {
		p, err := policy.Parse([]byte(tc.raw))
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got := p.InboxHubFilesStage(); got != tc.want {
			t.Errorf("%s: stage %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestInboxHubFilesStage_MovesIndependentlyOfTheCuratorStage(t *testing.T) {
	t.Parallel()
	p, err := policy.Parse([]byte(`{"inbox":{"curator":{"stage":"enforce","hub_files":{"stage":"shadow"}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := p.InboxHubFilesStage(); got != policy.InboxHubFilesShadow {
		t.Errorf("hub files stage %q, want shadow while the curator enforces", got)
	}
	if !p.InboxCuratorConfig().Enforced() {
		t.Error("the curator stage must stay enforce")
	}
}

func TestInboxHubFilesStage_RefusesAnyOtherWordAndAnUnknownKey(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{
		`{"inbox":{"curator":{"hub_files":{"stage":"on"}}}}`,
		`{"inbox":{"curator":{"hub_files":{"stage":"Enforce"}}}}`,
		`{"inbox":{"curator":{"hub_files":{"stag":"shadow"}}}}`,
		`{"inbox":{"curator":{"hub_file":{"stage":"shadow"}}}}`,
	} {
		if _, err := policy.Parse([]byte(raw)); err == nil {
			t.Errorf("%s: want a refusal", raw)
		}
	}
}

func TestInboxHubFilesStage_IsANamedStageKeyOfTheNamedType(t *testing.T) {
	t.Parallel()
	found := false
	for _, f := range policy.StageFields() {
		if f.Path == policy.InboxHubFilesStageKey {
			found = true
			if f.TypeName != reflect.TypeOf(policy.InboxHubFilesStage("")).String() {
				t.Errorf("type name %q, want the named InboxHubFilesStage", f.TypeName)
			}
		}
	}
	if !found {
		t.Fatalf("StageFields lacks %s", policy.InboxHubFilesStageKey)
	}
}

func TestInboxHubFilesPolicy_DirectStructConfig(t *testing.T) {
	t.Parallel()
	p := policy.Policy{Inbox: &policy.InboxPolicy{Curator: &policy.InboxCuratorPolicy{HubFiles: &policy.InboxHubFilesPolicy{Stage: policy.InboxHubFilesEnforce}}}}
	if got := p.InboxHubFilesStage(); got != policy.InboxHubFilesEnforce {
		t.Errorf("stage %q, want enforce", got)
	}
}
