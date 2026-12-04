package ciparity

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"go/build"
	"go/build/constraint"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

type TagVetError struct {
	Sets []string
}

func (e *TagVetError) Error() string {
	return fmt.Sprintf("go vet failed for tag sets: %s", strings.Join(e.Sets, ", "))
}

type tagClause struct {
	customPos map[string]bool
	customNeg map[string]bool
	platPos   map[string]bool
	platNeg   map[string]bool
}

func BuildTagSets(moduleDir string) ([]string, error) {
	sets, _, err := scanModule(moduleDir)
	return sets, err
}

func scanModule(moduleDir string) ([]string, []string, error) {
	seen := map[string]bool{}
	var dirs []string
	walk := func(rel string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		dir := filepath.Join(moduleDir, filepath.FromSlash(rel))
		if d.IsDir() {
			if rel != "." && skipsBuildTagDir(dir, d.Name()) {
				return filepath.SkipDir
			}
			if !isCyclePredicateDir(rel) {
				dirs = append(dirs, rel)
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") {
			return nil
		}
		data, err := os.ReadFile(dir)
		if err != nil {
			return err
		}
		sets, err := fileTagSets(dir, data)
		if err != nil {
			return err
		}
		for _, set := range sets {
			seen[set] = true
		}
		return nil
	}
	if err := fs.WalkDir(os.DirFS(moduleDir), ".", walk); err != nil {
		return nil, nil, err
	}
	if len(seen) == 0 {
		return nil, dirs, nil
	}
	sets := make([]string, 0, len(seen))
	for set := range seen {
		sets = append(sets, set)
	}
	sort.Strings(sets)
	return sets, dirs, nil
}

func skipsBuildTagDir(dir, name string) bool {
	if name == "testdata" || name == "vendor" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
		return true
	}
	_, err := os.Stat(filepath.Join(dir, "go.mod"))
	return err == nil
}

func fileTagSets(path string, data []byte) ([]string, error) {
	var sets []string
	for _, rawLine := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(rawLine)
		if isPackageClauseLine(line) {
			break
		}
		if !constraint.IsGoBuild(line) {
			continue
		}
		expr, err := constraint.Parse(line)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		sets = append(sets, minimalCustomTagSets(expr)...)
	}
	return sets, nil
}

func isPackageClauseLine(line string) bool {
	return line == "package" || strings.HasPrefix(line, "package ") || strings.HasPrefix(line, "package\t")
}

func minimalCustomTagSets(expr constraint.Expr) []string {
	clauses := exprDNF(expr, true)
	if len(clauses) == 0 {
		return nil
	}
	var unique [][]string
	seen := map[string]bool{}
	for _, c := range clauses {
		if len(c.customPos) == 0 {
			return nil
		}
		tags := make([]string, 0, len(c.customPos))
		for tag := range c.customPos {
			tags = append(tags, tag)
		}
		sort.Strings(tags)
		key := strings.Join(tags, ",")
		if !seen[key] {
			seen[key] = true
			unique = append(unique, tags)
		}
	}
	sort.Slice(unique, func(i, j int) bool {
		if len(unique[i]) != len(unique[j]) {
			return len(unique[i]) < len(unique[j])
		}
		return strings.Join(unique[i], ",") < strings.Join(unique[j], ",")
	})
	var minimal []string
	var minimalSets [][]string
	for _, candidate := range unique {
		if hasSubset(minimalSets, candidate) {
			continue
		}
		minimalSets = append(minimalSets, candidate)
		minimal = append(minimal, strings.Join(candidate, ","))
	}
	sort.Strings(minimal)
	return minimal
}

func hasSubset(sets [][]string, candidate []string) bool {
	for _, s := range sets {
		if isSubset(s, candidate) {
			return true
		}
	}
	return false
}

func isSubset(sub, sup []string) bool {
	for _, item := range sub {
		if !slices.Contains(sup, item) {
			return false
		}
	}
	return true
}

func exprDNF(expr constraint.Expr, positive bool) []tagClause {
	switch e := expr.(type) {
	case *constraint.NotExpr:
		return exprDNF(e.X, !positive)
	case *constraint.AndExpr:
		if positive {
			return andClauses(exprDNF(e.X, true), exprDNF(e.Y, true))
		}
		return append(exprDNF(e.X, false), exprDNF(e.Y, false)...)
	case *constraint.OrExpr:
		if positive {
			return append(exprDNF(e.X, true), exprDNF(e.Y, true)...)
		}
		return andClauses(exprDNF(e.X, false), exprDNF(e.Y, false))
	default:
		return leafClause(expr.(*constraint.TagExpr).Tag, positive)
	}
}

func leafClause(tag string, positive bool) []tagClause {
	if tag == "ignore" {
		if positive {
			return nil
		}
		return []tagClause{{}}
	}
	c := tagClause{
		customPos: map[string]bool{},
		customNeg: map[string]bool{},
		platPos:   map[string]bool{},
		platNeg:   map[string]bool{},
	}
	if isStandardBuildTag(tag) {
		if positive {
			c.platPos[tag] = true
		} else {
			c.platNeg[tag] = true
		}
		return []tagClause{c}
	}
	if positive {
		c.customPos[tag] = true
	} else {
		c.customNeg[tag] = true
	}
	return []tagClause{c}
}

func andClauses(left, right []tagClause) []tagClause {
	var out []tagClause
	for _, a := range left {
		for _, b := range right {
			merged, ok := mergeClauses(a, b)
			if ok {
				out = append(out, merged)
			}
		}
	}
	return out
}

func mergeClauses(a, b tagClause) (tagClause, bool) {
	c := tagClause{
		customPos: cloneSet(a.customPos),
		customNeg: cloneSet(a.customNeg),
		platPos:   cloneSet(a.platPos),
		platNeg:   cloneSet(a.platNeg),
	}
	maps.Copy(c.customPos, b.customPos)
	maps.Copy(c.customNeg, b.customNeg)
	maps.Copy(c.platPos, b.platPos)
	maps.Copy(c.platNeg, b.platNeg)
	if setsOverlap(c.customPos, c.customNeg) || setsOverlap(c.platPos, c.platNeg) {
		return tagClause{}, false
	}
	return c, true
}

func cloneSet(m map[string]bool) map[string]bool {
	out := make(map[string]bool, len(m))
	maps.Copy(out, m)
	return out
}

func setsOverlap(a, b map[string]bool) bool {
	for k := range a {
		if b[k] {
			return true
		}
	}
	return false
}

var standardBuildTags = map[string]bool{
	"aix": true, "android": true, "darwin": true, "dragonfly": true,
	"freebsd": true, "hurd": true, "illumos": true, "ios": true,
	"js": true, "linux": true, "netbsd": true, "openbsd": true,
	"plan9": true, "solaris": true, "wasip1": true, "windows": true,
	"386": true, "amd64": true, "amd64p32": true, "arm": true,
	"arm64": true, "arm64be": true, "armbe": true, "loong64": true,
	"mips": true, "mips64": true, "mips64le": true, "mips64p32": true,
	"mips64p32le": true, "mipsle": true, "ppc": true, "ppc64": true,
	"ppc64le": true, "riscv": true, "riscv64": true, "s390": true,
	"s390x": true, "sparc": true, "sparc64": true, "wasm": true,
	"unix": true, "cgo": true,
}

func isStandardBuildTag(tag string) bool {
	if standardBuildTags[tag] {
		return true
	}
	if tag == "go1" {
		return true
	}
	if rest, ok := strings.CutPrefix(tag, "go1."); ok && rest != "" {
		return isAllDigits(rest)
	}
	return false
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func isCyclePredicateDir(rel string) bool {
	rest, ok := strings.CutPrefix(rel, "acs/cycle")
	if !ok || rest == "" {
		return false
	}
	seg, _, _ := strings.Cut(rest, "/")
	return isAllDigits(seg)
}

func vetScopePackages(moduleDir string, dirs []string, tagSet string) []string {
	ctx := build.Default
	ctx.BuildTags = strings.Split(tagSet, ",")
	var pkgs []string
	for _, rel := range dirs {
		dir := filepath.Join(moduleDir, filepath.FromSlash(rel))
		_, err := ctx.ImportDir(dir, 0)
		var noGo *build.NoGoError
		if errors.As(err, &noGo) {
			continue
		}
		pkgs = append(pkgs, "./"+rel)
	}
	return pkgs
}

func VetBuildTags(moduleDir string, stdout, stderr io.Writer) error {
	sets, dirs, err := scanModule(moduleDir)
	if err != nil {
		return err
	}
	if len(sets) == 0 {
		return fmt.Errorf("no custom build tags under %s", moduleDir)
	}
	var failing []string
	for _, set := range sets {
		pkgs := vetScopePackages(moduleDir, dirs, set)
		if len(pkgs) == 0 {
			continue
		}
		var out bytes.Buffer
		args := append([]string{"vet", "-tags", set}, pkgs...)
		cmd := sysexec.Command(context.Background(), "go", args...)
		cmd.Dir = moduleDir
		cmd.Stdout = &out
		cmd.Stderr = &out
		if err := cmd.Run(); err != nil {
			failing = append(failing, set)
			fmt.Fprintf(stderr, "go vet -tags %s failed:\n%s\n", set, strings.TrimSpace(out.String()))
			continue
		}
		fmt.Fprintf(stdout, "go vet -tags %s: ok (%d packages)\n", set, len(pkgs))
	}
	if len(failing) > 0 {
		return &TagVetError{Sets: failing}
	}
	return nil
}

func VetTagsMain(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("vettags", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dir := flags.String("dir", ".", "module directory to scan")
	list := flags.Bool("list", false, "print derived tag sets and exit")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *list {
		sets, err := BuildTagSets(*dir)
		if err != nil {
			fmt.Fprintln(stderr, "vettags:", err)
			return 1
		}
		if len(sets) == 0 {
			fmt.Fprintln(stderr, "vettags: no custom build tags under", *dir)
			return 1
		}
		for _, set := range sets {
			fmt.Fprintln(stdout, set)
		}
		return 0
	}
	if err := VetBuildTags(*dir, stdout, stderr); err != nil {
		fmt.Fprintln(stderr, "vettags:", err)
		return 1
	}
	return 0
}
