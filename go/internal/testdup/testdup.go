// Package testdup counts the extra copies of equal helper bodies in test files, the ratchet of docs/architecture/test-system.md section 6.4.
package testdup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

const (
	minStatements   = 2
	BaselineRelPath = ".test-dup-baseline"
)

type Group struct {
	Body  string
	Sites []string
	Wraps []string
}

type bodyEntry struct {
	sites []string
	wraps []string
}

type Report struct {
	Copies int
	Groups []Group
}

type Baseline struct {
	Keys []string
	Date time.Time
}

var (
	ErrNewDuplicate   = errors.New("testdup: new site of an equal helper body")
	ErrBaselineFormat = errors.New("testdup: malformed baseline")
)

func (r Report) Keys() []string {
	var keys []string
	for _, g := range r.Groups {
		sum := sha256.Sum256([]byte(g.Body))
		hash := hex.EncodeToString(sum[:8])
		for _, site := range g.Sites {
			keys = append(keys, hash+" "+site)
		}
	}
	slices.Sort(keys)
	return slices.Compact(keys)
}

func Scan(root string, since time.Time) (Report, error) {
	if _, err := os.Stat(root); err != nil {
		return Report{}, err
	}
	bodies := map[string]*bodyEntry{}
	ages := loadAcsAges(root, since)
	fsys := os.DirFS(root)
	walk := func(rel string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return dirDecision(ages, rel)
		}
		if !strings.HasSuffix(rel, "_test.go") {
			return nil
		}
		return collect(fsys, rel, bodies)
	}
	if err := fs.WalkDir(fsys, ".", walk); err != nil {
		return Report{}, err
	}
	return buildReport(bodies), nil
}

func dirDecision(ages acsAges, rel string) error {
	if rel == "." {
		return nil
	}
	name := path.Base(rel)
	if name == "vendor" || name == "testdata" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
		return fs.SkipDir
	}
	if path.Dir(rel) == "acs" && ages.isOld(rel) {
		return fs.SkipDir
	}
	return nil
}

type acsAges struct {
	root    string
	since   time.Time
	tracked map[string]bool
	touched map[string]bool
}

func loadAcsAges(root string, since time.Time) acsAges {
	ages := acsAges{root: root, since: since, tracked: map[string]bool{}, touched: map[string]bool{}}
	for _, name := range gitLines(root, "ls-files", "--", "acs") {
		ages.tracked[acsDir(name)] = true
	}
	var committed int64
	for _, line := range gitLines(root, "log", "--relative", "--name-only", "--format=@%ct", "--", "acs") {
		if stamp, ok := strings.CutPrefix(line, "@"); ok {
			committed, _ = strconv.ParseInt(stamp, 10, 64)
			continue
		}
		if committed >= since.Unix() {
			ages.touched[acsDir(line)] = true
		}
	}
	for _, name := range gitLines(root, "diff", "--relative", "--name-only", "HEAD", "--", "acs") {
		ages.touched[acsDir(name)] = true
	}
	return ages
}

func acsDir(name string) string {
	parts := strings.SplitN(name, "/", 3)
	if len(parts) < 3 {
		return ""
	}
	return parts[0] + "/" + parts[1]
}

func gitLines(root string, args ...string) []string {
	out, err := sysexec.Command(context.Background(), "git", append([]string{"-C", root}, args...)...).Output()
	if err != nil {
		return nil
	}
	return strings.Fields(string(out))
}

func (a acsAges) isOld(rel string) bool {
	if a.tracked[rel] {
		return !a.touched[rel]
	}
	var newest time.Time
	_ = filepath.WalkDir(filepath.Join(a.root, filepath.FromSlash(rel)), func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if info, infoErr := d.Info(); infoErr == nil && info.ModTime().After(newest) {
			newest = info.ModTime()
		}
		return nil
	})
	return newest.Before(a.since)
}

func collect(fsys fs.FS, rel string, bodies map[string]*bodyEntry) error {
	src, err := fs.ReadFile(fsys, rel)
	if err != nil {
		return err
	}
	fset := token.NewFileSet()
	parsed, err := parser.ParseFile(fset, rel, src, 0)
	if err != nil {
		return fmt.Errorf("testdup: %s does not parse: %w", rel, err)
	}
	for _, decl := range parsed.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil || len(fn.Body.List) < minStatements || isTestEntry(fn.Name.Name) {
			continue
		}
		key := normalize(fset, src, fn.Body)
		entry := bodies[key]
		if entry == nil {
			entry = &bodyEntry{wraps: kitCalls(fn.Body)}
			bodies[key] = entry
		}
		entry.sites = append(entry.sites, rel+":"+funcIdentity(fn))
	}
	return nil
}

func funcIdentity(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return fn.Name.Name
	}
	expr := fn.Recv.List[0].Type
	for {
		switch typed := expr.(type) {
		case *ast.StarExpr:
			expr = typed.X
		case *ast.IndexExpr:
			expr = typed.X
		case *ast.IndexListExpr:
			expr = typed.X
		case *ast.ParenExpr:
			expr = typed.X
		case *ast.Ident:
			return typed.Name + "." + fn.Name.Name
		default:
			return fn.Name.Name
		}
	}
}

func kitCalls(body *ast.BlockStmt) []string {
	var names []string
	ast.Inspect(body, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "acsassert" {
			names = append(names, sel.Sel.Name)
		}
		return true
	})
	sort.Strings(names)
	return slices.Compact(names)
}

func isTestEntry(name string) bool {
	for _, prefix := range []string{"Test", "Benchmark", "Fuzz", "Example"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

func NormalizedBodies(fset *token.FileSet, file *ast.File, src []byte) map[string]string {
	bodies := map[string]string{}
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Body != nil && len(fn.Body.List) >= minStatements {
			bodies[fn.Name.Name] = normalize(fset, src, fn.Body)
		}
	}
	return bodies
}

func normalize(fset *token.FileSet, src []byte, body *ast.BlockStmt) string {
	start := fset.Position(body.Lbrace).Offset
	end := fset.Position(body.Rbrace).Offset + 1
	text := src[start:end]
	tokenFile := token.NewFileSet().AddFile("", -1, len(text))
	var s scanner.Scanner
	s.Init(tokenFile, text, nil, 0)
	var b strings.Builder
	for {
		_, tok, lit := s.Scan()
		if tok == token.EOF {
			return b.String()
		}
		b.WriteString(tok.String())
		b.WriteByte(':')
		b.WriteString(lit)
		b.WriteByte(' ')
	}
}

func buildReport(bodies map[string]*bodyEntry) Report {
	var report Report
	for body, entry := range bodies {
		sites := entry.sites
		if len(sites) < 2 {
			continue
		}
		sort.Strings(sites)
		report.Copies += len(sites) - 1
		report.Groups = append(report.Groups, Group{Body: body, Sites: sites, Wraps: entry.wraps})
	}
	sort.Slice(report.Groups, func(i, j int) bool { return report.Groups[i].Sites[0] < report.Groups[j].Sites[0] })
	return report
}

func GroupsUnder(report Report, dir string) []Group {
	prefix := strings.TrimSuffix(dir, "/") + "/"
	var out []Group
	for _, g := range report.Groups {
		if slices.ContainsFunc(g.Sites, func(site string) bool { return strings.HasPrefix(site, prefix) }) {
			out = append(out, g)
		}
	}
	return out
}

func Check(report Report, baseline Baseline) error {
	known := make(map[string]bool, len(baseline.Keys))
	for _, key := range baseline.Keys {
		known[key] = true
	}
	var lines []string
	for _, g := range report.Groups {
		for _, key := range (Report{Groups: []Group{g}}).Keys() {
			if !known[key] {
				_, site, _ := strings.Cut(key, " ")
				lines = append(lines, "new site "+site+" of the equal bodies "+strings.Join(g.Sites, " = "))
			}
		}
	}
	if len(lines) == 0 {
		return nil
	}
	return fmt.Errorf("%w: use the standard library or one shared helper instead of a new copy; a lane never edits go/%s:\n%s", ErrNewDuplicate, BaselineRelPath, strings.Join(lines, "\n"))
}

func ParseBaseline(raw []byte) (Baseline, error) {
	var baseline Baseline
	var haveDate bool
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		name, value, ok := strings.Cut(line, "=")
		switch {
		case ok && name == "date":
			d, err := time.Parse("2006-01-02", value)
			if err != nil {
				return Baseline{}, fmt.Errorf("%w: date %q is not YYYY-MM-DD", ErrBaselineFormat, value)
			}
			baseline.Date, haveDate = d, true
		case ok && name == "key" && len(strings.Fields(value)) == 2:
			baseline.Keys = append(baseline.Keys, strings.Join(strings.Fields(value), " "))
		default:
			return Baseline{}, fmt.Errorf("%w: line %q is neither a date line nor a key line of a hash and a site", ErrBaselineFormat, line)
		}
	}
	if !haveDate {
		return Baseline{}, fmt.Errorf("%w: a date line is required", ErrBaselineFormat)
	}
	slices.Sort(baseline.Keys)
	baseline.Keys = slices.Compact(baseline.Keys)
	return baseline, nil
}

func FormatBaseline(baseline Baseline) []byte {
	var b strings.Builder
	b.WriteString("date=" + baseline.Date.Format("2006-01-02") + "\n")
	keys := slices.Clone(baseline.Keys)
	slices.Sort(keys)
	for _, key := range slices.Compact(keys) {
		b.WriteString("key=" + key + "\n")
	}
	return []byte(b.String())
}
