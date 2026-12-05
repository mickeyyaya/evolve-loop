package incidentkb

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadRetroScope_ARowThatIsNotAScopeRowBreaksTheLedger(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := appendLedger(filepath.Join(dir, scopeLedgerFile), []any{5}); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadRetroScope(dir); err == nil {
		t.Error("ReadRetroScope accepted a chained row that is not a scope row")
	}
	if _, err := os.Stat(filepath.Join(dir, scopeLedgerFile)); err != nil {
		t.Fatal(err)
	}
}
