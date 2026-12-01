package ciwatch

import (
	"fmt"
	"strings"
	"testing"
)

const shardedFailureStream = `{"Action":"run","Package":"m/cmd/evolve","Shard":"a-j","Test":"TestAlpha"}
{"Action":"fail","Package":"m/cmd/evolve","Shard":"a-j","Test":"TestAlpha/sub"}
{"Action":"fail","Package":"m/cmd/evolve","Shard":"a-j","Test":"TestAlpha"}
{"Action":"fail","Package":"m/cmd/evolve","Shard":"a-j"}
{"Action":"pass","Package":"m/cmd/evolve","Shard":"rest","Test":"TestZulu"}
{"Action":"pass","Package":"m/cmd/evolve","Shard":"rest"}
`

func TestReadTestJSONFailures_AShardedStreamKeepsThePackageAndTheTest(t *testing.T) {
	t.Parallel()
	got, err := readTestJSONFailures(strings.NewReader(shardedFailureStream), "m")
	want := []FailingTest{{Package: "m/cmd/evolve", Test: "TestAlpha"}}
	if err != nil || fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("readTestJSONFailures = %+v, %v, want %+v: the Shard field must not change the package or the test", got, err, want)
	}
}

func TestClassify_AShardFailureInATouchedPackageIsReal(t *testing.T) {
	t.Parallel()
	failures, err := readTestJSONFailures(strings.NewReader(shardedFailureStream), "m")
	if err != nil || len(failures) != 1 {
		t.Fatalf("failures = %+v, %v", failures, err)
	}
	opts := ClassifyOptions{ModulePath: "m", ModuleDir: "go"}
	touched := touchedFact(failures[0], Change{Files: []string{"go/cmd/evolve/cmd_x.go"}}, opts)
	if label, rule := classify(Evidence{Touched: touched}); touched != FactYes || label != LabelReal || rule != "touched" {
		t.Errorf("a change under go/cmd/evolve: touched %s, label %s by %s, want yes and real", touched, label, rule)
	}
	untouched := touchedFact(failures[0], Change{Files: []string{"go/internal/core/x.go"}}, opts)
	if label, _ := classify(Evidence{Touched: untouched, RerunGreen: FactYes}); untouched != FactNo || label != LabelFlakeEvidence {
		t.Errorf("a change elsewhere: touched %s, label %s, want no and flake-evidence", untouched, label)
	}
}
