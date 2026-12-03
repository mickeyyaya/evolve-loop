package profiles

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestGet_ReadsTheNeededCapabilities(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	body := `{"name":"builder","role":"builder","cli":"claude","model_tier_default":"deep","needs":["edit","shell"]}`
	if err := os.WriteFile(filepath.Join(dir, "builder.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	p, err := NewFromDir(dir).Get("builder")

	if err != nil || !reflect.DeepEqual(p.Needs, []string{"edit", "shell"}) {
		t.Fatalf("Get = %+v, %v; want needs [edit shell]", p, err)
	}
}

func TestTrackedProfiles_DeclareNoNeedsSoTodaysRoutingIsUnchanged(t *testing.T) {
	t.Parallel()
	loader := NewFromDir(filepath.Join("..", "..", "..", ".evolve", "profiles"))
	names, err := loader.List()
	if err != nil || len(names) == 0 {
		t.Fatalf("List = %v, %v; want the tracked profiles", names, err)
	}
	for _, name := range names {
		p, err := loader.Get(name)
		if err != nil {
			t.Fatalf("Get(%s): %v", name, err)
		}
		if len(p.Needs) != 0 {
			t.Errorf("profile %s declares needs %v; the explain output of the router would change", name, p.Needs)
		}
	}
}
