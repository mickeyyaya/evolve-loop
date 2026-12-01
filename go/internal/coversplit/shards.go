package coversplit

import (
	"fmt"
	"os"
	"regexp"
	"strings"
)

const (
	ShardsFile = ".test-shards"
	RestShard  = "rest"
)

var (
	shardNamePattern  = regexp.MustCompile(`^[a-z0-9-]+$`)
	shardRegexPattern = regexp.MustCompile(`^\^[A-Za-z0-9_^$|()]*$`)
)

func ValidShardName(name string) bool { return shardNamePattern.MatchString(name) }

type Shard struct {
	Package, Name, Regex string
}

type ShardsError struct {
	Line int
	Err  error
}

func (e *ShardsError) Error() string {
	return fmt.Sprintf("coversplit: %s line %d: %v", ShardsFile, e.Line, e.Err)
}

func (e *ShardsError) Unwrap() error { return e.Err }

func ParseShards(data []byte) ([]Shard, error) {
	var order []string
	byPackage := map[string][]Shard{}
	for n, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		shard, err := parseShardLine(line, byPackage)
		if err != nil {
			return nil, &ShardsError{Line: n + 1, Err: err}
		}
		if _, listed := byPackage[shard.Package]; !listed {
			order = append(order, shard.Package)
		}
		byPackage[shard.Package] = append(byPackage[shard.Package], shard)
	}
	var shards []Shard
	for _, pkg := range order {
		shards = append(shards, byPackage[pkg]...)
		shards = append(shards, Shard{Package: pkg, Name: RestShard})
	}
	return shards, nil
}

func parseShardLine(line string, listed map[string][]Shard) (Shard, error) {
	fields := strings.Fields(line)
	if len(fields) != 3 {
		return Shard{}, fmt.Errorf("%q is not `./<package> <shard> <regex>`", line)
	}
	shard := Shard{Package: fields[0], Name: fields[1], Regex: fields[2]}
	switch {
	case !isPackageDir(shard.Package):
		return Shard{}, fmt.Errorf("%q is not a package directory like ./<package>", shard.Package)
	case !shardNamePattern.MatchString(shard.Name) || shard.Name == RestShard:
		return Shard{}, fmt.Errorf("the shard name %q must match [a-z0-9-]+ and differ from %s", shard.Name, RestShard)
	case !shardRegexPattern.MatchString(shard.Regex):
		return Shard{}, fmt.Errorf("the regex %q must start with ^ and hold only letters, digits and _ ^ $ | ( )", shard.Regex)
	}
	if _, err := regexp.Compile(shard.Regex); err != nil {
		return Shard{}, fmt.Errorf("the regex %q does not compile: %w", shard.Regex, err)
	}
	for _, earlier := range listed[shard.Package] {
		if earlier.Name == shard.Name {
			return Shard{}, fmt.Errorf("the shard %s of %s is listed twice", shard.Name, shard.Package)
		}
	}
	return shard, nil
}

func LoadShards(path string) ([]Shard, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("coversplit: read %s: %w", path, err)
	}
	return ParseShards(data)
}

func PlanWithShards(pkgs []string, splits []Split, shards []Shard) []Run {
	var selectedShards []Shard
	var shardedPkgs []string
	for _, s := range shards {
		if pkg, ok := packageNamed(pkgs, s.Package); ok {
			selectedShards = append(selectedShards, s)
			if s.Name == RestShard {
				shardedPkgs = append(shardedPkgs, pkg)
			}
		}
	}
	var unsharded []string
	for _, p := range pkgs {
		if !contains(shardedPkgs, p) {
			unsharded = append(unsharded, p)
		}
	}
	runs := Plan(unsharded, splits)
	for i, s := range selectedShards {
		pkg, _ := packageNamed(pkgs, s.Package)
		runs = append(runs, Run{Packages: []string{pkg}, Shard: s.Name, Selectors: selectorsOf(selectedShards[:i+1])})
	}
	return runs
}

func selectorsOf(shards []Shard) []string {
	last := shards[len(shards)-1]
	var earlier []string
	for _, s := range shards[:len(shards)-1] {
		if s.Package == last.Package {
			earlier = append(earlier, s.Regex)
		}
	}
	var selectors []string
	if last.Name != RestShard {
		selectors = append(selectors, "-run="+last.Regex)
	}
	if len(earlier) > 0 {
		selectors = append(selectors, "-skip="+strings.Join(earlier, "|"))
	}
	return selectors
}

func packageNamed(pkgs []string, dir string) (string, bool) {
	for _, p := range pkgs {
		if names(p, dir) {
			return p, true
		}
	}
	return "", false
}

func contains(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}
