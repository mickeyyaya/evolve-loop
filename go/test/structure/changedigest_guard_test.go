package structure

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var digestScanDirs = []string{"internal", "cmd"}

var digestHome = filepath.Join("internal", "treestate") + string(filepath.Separator)

func plainDiffHeadArgv(args []ast.Expr) bool {
	var words []string
	for _, arg := range args {
		lit, ok := arg.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			continue
		}
		word, err := strconv.Unquote(lit.Value)
		if err != nil || strings.HasPrefix(word, "--") {
			return false
		}
		words = append(words, word)
	}
	return slices.Contains(words, "diff") && slices.Contains(words, "HEAD")
}

func plainDiffHeadLines(root, rel string) ([]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filepath.Join(root, rel), nil, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var lines []string
	ast.Inspect(file, func(n ast.Node) bool {
		var args []ast.Expr
		switch n := n.(type) {
		case *ast.CallExpr:
			args = n.Args
		case *ast.CompositeLit:
			args = n.Elts
		}
		if plainDiffHeadArgv(args) {
			lines = append(lines, rel+":"+strconv.Itoa(fset.Position(n.Pos()).Line))
		}
		return true
	})
	return lines, nil
}

func hashedPlainDiffSites(root string) ([]string, error) {
	files, err := SourceFiles(root, digestScanDirs...)
	if err != nil {
		return nil, err
	}
	var sites []string
	for _, rel := range files {
		if strings.HasPrefix(rel, digestHome) {
			continue
		}
		hashes, err := SelectorUses(root, rel, "crypto/sha256", "Sum256", "New")
		if err != nil || len(hashes) == 0 {
			if err != nil {
				return nil, err
			}
			continue
		}
		lines, err := plainDiffHeadLines(root, rel)
		if err != nil {
			return nil, err
		}
		sites = append(sites, lines...)
	}
	return sites, nil
}

func TestChangeDigestIsHashedOnlyInTheTreestateHome(t *testing.T) {
	t.Parallel()
	sites, err := hashedPlainDiffSites(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("hashedPlainDiffSites = %v", err)
	}
	if len(sites) > 0 {
		t.Errorf("%d production site(s) hash a plain `git diff HEAD` outside internal/treestate; call treestate.Pinned so the digest ignores diff.noprefix and core.abbrev:\n%s", len(sites), strings.Join(sites, "\n"))
	}
}

func TestHashedPlainDiffSites_FindsAHashedPlainDiffAndSkipsTheRest(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"internal/second/second.go":      "package second\n\nimport \"crypto/sha256\"\n\nfunc a(run func(...string) []byte) {\n\t_ = sha256.Sum256(run(\"git\", \"diff\", \"HEAD\"))\n}\n",
		"internal/second/literal.go":     "package second\n\nimport \"crypto/sha256\"\n\nvar argv = []string{\"diff\", \"HEAD\"}\n\nvar _ = sha256.New\n",
		"internal/second/names.go":       "package second\n\nimport \"crypto/sha256\"\n\nfunc b(run func(...string)) {\n\t_ = sha256.New()\n\trun(\"git\", \"diff\", \"HEAD\", \"--name-only\")\n}\n",
		"internal/second/unhashed.go":    "package second\n\nfunc c(run func(...string)) {\n\trun(\"git\", \"diff\", \"HEAD\")\n}\n",
		"internal/second/second_test.go": "package second\n\nimport \"crypto/sha256\"\n\nfunc d(run func(...string)) {\n\t_ = sha256.New()\n\trun(\"git\", \"diff\", \"HEAD\")\n}\n",
		"internal/treestate/home.go":     "package treestate\n\nimport \"crypto/sha256\"\n\nfunc e(run func(...string)) {\n\t_ = sha256.New()\n\trun(\"git\", \"diff\", \"HEAD\")\n}\n",
		"cmd/tool/tool.go":               "package main\n\nimport \"crypto/sha256\"\n\nfunc f(run func(...string)) {\n\t_ = sha256.New()\n\trun(\"git\", \"diff\", \"HEAD\")\n}\n",
	})

	sites, err := hashedPlainDiffSites(root)

	want := []string{
		filepath.Join("cmd", "tool", "tool.go") + ":7",
		filepath.Join("internal", "second", "literal.go") + ":5",
		filepath.Join("internal", "second", "second.go") + ":6",
	}
	slices.Sort(sites)
	if err != nil || !slices.Equal(sites, want) {
		t.Errorf("hashedPlainDiffSites = %q, %v, want %q", sites, err, want)
	}
}

func TestHashedPlainDiffSites_ABadFileIsAnError(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeTree(t, root, map[string]string{"internal/bad/bad.go": "package", "cmd/ok/ok.go": "package main\n"})

	_, err := hashedPlainDiffSites(root)

	if err == nil {
		t.Error("hashedPlainDiffSites accepted an unparsable file")
	}
}
