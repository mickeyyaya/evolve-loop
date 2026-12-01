package coversplit

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

const evolveShardLine = "./cmd/evolve a-j ^(Test|Fuzz|Example)(A|B|C|D|E|F|G|H|I|J)"

func TestParseShards_ReadsADeclaredShardAndAddsTheRestShard(t *testing.T) {
	t.Parallel()
	got, err := ParseShards([]byte("# the shards\n\n" + evolveShardLine + "\n./x/y first ^TestA\n./x/y second ^TestB\n"))
	want := []Shard{
		{Package: "./cmd/evolve", Name: "a-j", Regex: "^(Test|Fuzz|Example)(A|B|C|D|E|F|G|H|I|J)"},
		{Package: "./cmd/evolve", Name: RestShard},
		{Package: "./x/y", Name: "first", Regex: "^TestA"},
		{Package: "./x/y", Name: "second", Regex: "^TestB"},
		{Package: "./x/y", Name: RestShard},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseShards = %+v, %v\nwant %+v", got, err, want)
	}
	if got, err := ParseShards([]byte("\n# nothing\n")); err != nil || len(got) != 0 {
		t.Fatalf("an empty file declares no shard: %+v, %v", got, err)
	}
}

func TestParseShards_RefusesABadLineAndNamesIt(t *testing.T) {
	t.Parallel()
	for name, data := range map[string]string{
		"a glob character":    "./a one ^Test*",
		"a question mark":     "./a one ^Test?",
		"a bracket":           "./a one ^Test[A]",
		"a space in the name": "./a one two ^TestA",
		"no start anchor":     "./a one TestA",
		"a slash":             "./a one ^Test/A",
		"a bad regex":         "./a one ^(TestA",
		"a name used twice":   "./a one ^TestA\n./a one ^TestB",
		"the rest name":       "./a rest ^TestA",
		"a capital name":      "./a One ^TestA",
		"two fields":          "./a one",
		"no package prefix":   "a one ^TestA",
		"a pattern package":   "./a/... one ^TestA",
	} {
		_, err := ParseShards([]byte(data))
		lastLine := strings.Count(data, "\n") + 1
		var refusal *ShardsError
		if !errors.As(err, &refusal) || refusal.Line != lastLine || refusal.Err == nil || errors.Unwrap(refusal) != refusal.Err {
			t.Errorf("%s: ParseShards(%q) err = %v, want a *ShardsError for line %d", name, data, err, lastLine)
		}
	}
	if _, err := ParseShards([]byte("./a one ^TestA\n./b one ^TestA")); err != nil {
		t.Fatalf("one name may serve two packages: %v", err)
	}
}

func TestValidShardName_AcceptsOnlyLowercaseDigitsAndHyphens(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]bool{"a-j": true, "rest": true, "k9": true, "": false, "A": false, "a b": false, "a/b": false, "a_b": false} {
		if got := ValidShardName(name); got != want {
			t.Errorf("ValidShardName(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestLoadShards_AMissingFileIsAnErrorThatNamesIt(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "absent-shards")
	var unreadable *fs.PathError
	if _, err := LoadShards(path); !errors.As(err, &unreadable) || unreadable.Path != path || !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("LoadShards(missing) err = %v, want a path error naming %s", err, path)
	}
	good := filepath.Join(t.TempDir(), "shards")
	if err := os.WriteFile(good, []byte(evolveShardLine+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := LoadShards(good); err != nil || len(got) != 2 {
		t.Fatalf("LoadShards = %+v, %v", got, err)
	}
	if err := os.WriteFile(good, []byte("bad\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var refusal *ShardsError
	if _, err := LoadShards(good); !errors.As(err, &refusal) || refusal.Line != 1 {
		t.Fatalf("a bad file must give a *ShardsError for line 1: %v", err)
	}
}

func shardMatches(t *testing.T, run Run, name string) bool {
	t.Helper()
	matched := true
	for _, arg := range run.Selectors {
		switch {
		case strings.HasPrefix(arg, "-run="):
			matched = matched && regexp.MustCompile(strings.TrimPrefix(arg, "-run=")).MatchString(name)
		case strings.HasPrefix(arg, "-skip="):
			matched = matched && !regexp.MustCompile(strings.TrimPrefix(arg, "-skip=")).MatchString(name)
		default:
			t.Fatalf("selector %q is neither -run nor -skip", arg)
		}
	}
	return matched
}

func TestPlanWithShards_TheSelectorsPartitionTheTestNames(t *testing.T) {
	t.Parallel()
	shards, err := ParseShards([]byte("./cmd/evolve first ^(Test|Fuzz|Example)(A|B)\n./cmd/evolve second ^(Test|Fuzz|Example)(C|D)\n"))
	if err != nil {
		t.Fatal(err)
	}
	runs := PlanWithShards([]string{"example.com/m/cmd/evolve"}, nil, shards)
	if len(runs) != 3 {
		t.Fatalf("runs = %+v, want first, second and rest", runs)
	}
	names := []string{"TestAlpha", "TestBeta", "TestCharlie", "TestDelta", "TestEcho", "FuzzApple", "FuzzZed", "ExampleBee", "ExampleZoo", "Test_x", "TestA", "Testa", "TestZ"}
	for _, name := range names {
		var hits []string
		for _, run := range runs {
			if shardMatches(t, run, name) {
				hits = append(hits, run.Shard)
			}
		}
		if len(hits) != 1 {
			t.Errorf("%s runs in %v, want exactly one shard", name, hits)
		}
	}
	want := map[string]string{"TestAlpha": "first", "FuzzApple": "first", "ExampleBee": "first", "TestCharlie": "second", "TestEcho": "rest", "Test_x": "rest", "Testa": "rest"}
	for name, shard := range want {
		for _, run := range runs {
			if shardMatches(t, run, name) != (run.Shard == shard) {
				t.Errorf("%s: shard %s match = %v, want it to run only in %s", name, run.Shard, !(run.Shard == shard), shard)
			}
		}
	}
}

func TestPlanWithShards_TheSelectorsOfOnePackageNeverLeakIntoAnother(t *testing.T) {
	t.Parallel()
	shards, err := ParseShards([]byte("./cmd/evolve first ^TestA\n./internal/other first ^TestB\n"))
	if err != nil {
		t.Fatal(err)
	}
	runs := PlanWithShards([]string{"example.com/m/cmd/evolve", "example.com/m/internal/other"}, nil, shards)
	var other []Run
	for _, run := range runs {
		if len(run.Packages) == 1 && strings.HasSuffix(run.Packages[0], "internal/other") {
			other = append(other, run)
		}
	}
	if len(other) != 2 {
		t.Fatalf("runs of internal/other = %+v, want first and rest", other)
	}
	for _, run := range other {
		for _, selector := range run.Selectors {
			if strings.Contains(selector, "TestA") {
				t.Errorf("shard %s of internal/other carries %q, a selector of cmd/evolve", run.Shard, selector)
			}
		}
	}
	if !shardMatches(t, other[1], "TestAlpha") || shardMatches(t, other[1], "TestBeta") {
		t.Errorf("rest of internal/other must run TestAlpha and skip TestBeta")
	}
}

func TestPlanWithShards_OnlyTheShardedPackageGivesNoMainRun(t *testing.T) {
	t.Parallel()
	shards, err := ParseShards([]byte(evolveShardLine + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	runs := PlanWithShards([]string{"example.com/m/cmd/evolve"}, nil, shards)
	if len(runs) != 2 || runs[0].Shard != "a-j" || runs[1].Shard != RestShard {
		t.Fatalf("runs = %+v, want only the two shard runs", runs)
	}
	for _, run := range runs {
		if !reflect.DeepEqual(run.Packages, []string{"example.com/m/cmd/evolve"}) || run.CoverPkg != "" {
			t.Errorf("shard run %+v must run its own package with no coverpkg", run)
		}
	}
	mixed := PlanWithShards([]string{"example.com/m/a", "example.com/m/cmd/evolve", "example.com/m/s", "example.com/m/s/st"}, []Split{{"./s/st", "./s"}}, shards)
	if len(mixed) != 4 || !reflect.DeepEqual(mixed[0].Packages, []string{"example.com/m/a", "example.com/m/s"}) || mixed[0].Shard != "" || mixed[1].CoverPkg == "" || mixed[2].Shard != "a-j" || mixed[3].Shard != RestShard {
		t.Fatalf("mixed plan = %+v, want main, split, then the shards in file order", mixed)
	}
	if got := PlanWithShards([]string{"example.com/m/a"}, nil, shards); len(got) != 1 || got[0].Shard != "" {
		t.Fatalf("a package list without the sharded package plans the main run only: %+v", got)
	}
	if got := PlanWithShards([]string{"example.com/m/xcmd/evolvex"}, nil, shards); len(got) != 1 || got[0].Shard != "" {
		t.Fatalf("a path that only ends in the same letters is not the sharded package: %+v", got)
	}
}

func TestShardRunArgs_PutTheSelectorsBeforeThePackages(t *testing.T) {
	t.Parallel()
	run := Run{Packages: []string{"./cmd/evolve"}, Shard: "rest", Selectors: []string{"-skip=^A"}}
	if got := run.Args(); !reflect.DeepEqual(got, []string{"-skip=^A", "./cmd/evolve"}) {
		t.Fatalf("Args = %v", got)
	}
}

func TestTestShards_EveryDeclaredShardSelectsATestOfItsPackage(t *testing.T) {
	t.Parallel()
	shards, err := LoadShards(filepath.Join("..", "..", ShardsFile))
	if err != nil {
		t.Fatal(err)
	}
	if len(shards) == 0 {
		t.Fatal("the repository must declare at least one shard")
	}
	declaration := regexp.MustCompile(`(?m)^func ((?:Test|Fuzz|Example)\w*)\(`)
	for _, shard := range shards {
		if shard.Name == RestShard {
			continue
		}
		files, err := filepath.Glob(filepath.Join("..", "..", filepath.FromSlash(strings.TrimPrefix(shard.Package, "./")), "*_test.go"))
		if err != nil || len(files) == 0 {
			t.Fatalf("%s %s: no test file found: %v", shard.Package, shard.Name, err)
		}
		pattern := regexp.MustCompile(shard.Regex)
		found := false
		for _, file := range files {
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range declaration.FindAllSubmatch(data, -1) {
				found = found || pattern.Match(m[1])
			}
		}
		if !found {
			t.Errorf("shard %s of %s selects no test function: its regex %q matches nothing", shard.Name, shard.Package, shard.Regex)
		}
	}
}
