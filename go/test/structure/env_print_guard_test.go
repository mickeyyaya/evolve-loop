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

var messageMethods = []string{"Errorf", "Fatalf", "Logf", "Error", "Fatal", "Log"}

var messageFmtFuncs = []string{"Sprintf", "Printf"}

func isPackageCall(call *ast.CallExpr, pkg string, names ...string) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == pkg && slices.Contains(names, sel.Sel.Name)
}

func isMessageCall(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	return slices.Contains(messageMethods, sel.Sel.Name) || isPackageCall(call, "fmt", messageFmtFuncs...)
}

func isWholeEnvironment(n ast.Node) bool {
	switch v := n.(type) {
	case *ast.CallExpr:
		return isPackageCall(v, "os", "Environ") || isPackageCall(v, "syscall", "Environ")
	case *ast.SelectorExpr:
		return v.Sel.Name == "Env"
	}
	return false
}

func printsWholeEnvironment(call *ast.CallExpr) bool {
	found := false
	for _, arg := range call.Args {
		ast.Inspect(arg, func(n ast.Node) bool {
			switch v := n.(type) {
			case nil:
				return false
			case *ast.IndexExpr:
				if sel, ok := v.X.(*ast.SelectorExpr); ok && sel.Sel.Name == "Env" {
					return false
				}
			case *ast.CallExpr:
				if id, ok := v.Fun.(*ast.Ident); ok && id.Name == "len" {
					return false
				}
			}
			if isWholeEnvironment(n) {
				found = true
			}
			return !found
		})
	}
	return found
}

func environmentPrints(root, rel string) ([]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filepath.Join(root, rel), nil, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var sites []string
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if ok && isMessageCall(call) && printsWholeEnvironment(call) {
			sites = append(sites, rel+":"+strconv.Itoa(fset.Position(call.Pos()).Line))
		}
		return true
	})
	return sites, nil
}

func environmentPrintSites(root string) ([]string, error) {
	files, err := testFiles(root)
	if err != nil {
		return nil, err
	}
	var sites []string
	for _, rel := range files {
		found, err := environmentPrints(root, rel)
		if err != nil {
			return nil, err
		}
		sites = append(sites, found...)
	}
	return sites, nil
}

func TestNoTestPrintsAWholeProcessEnvironment(t *testing.T) {
	t.Parallel()
	sites, err := environmentPrintSites(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("environmentPrintSites = %v", err)
	}
	if len(sites) > 0 {
		t.Errorf("%d test message(s) format a whole environment, which leaks the API keys of the shell into the transcript; print only the one variable the test checks:\n%s", len(sites), strings.Join(sites, "\n"))
	}
}

func TestEnvironmentPrintSites_RefusesAWholeEnvironmentAndAllowsOneNamedVariable(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"a/cmdenv_test.go":     "package a\nfunc f() {\n\tt.Fatalf(\"child env = %v\", cmd.Env)\n}\n",
		"a/environ_test.go":    "package a\nfunc f() {\n\tt.Errorf(\"env %v\", os.Environ())\n}\n",
		"a/good_test.go":       "package a\nfunc f() {\n\tt.Errorf(\"HOME = %q\", os.Getenv(\"HOME\"))\n\tt.Errorf(\"n = %d, one = %q\", len(cmd.Env), step.Env[\"K\"])\n\tos.Environ()\n\tcmd.Env = append(cmd.Env, \"A=b\")\n}\n",
		"a/plain.go":           "package a\nfunc f() {\n\tt.Errorf(\"%v\", os.Environ())\n}\n",
		"a/testdata/x_test.go": "package a\nfunc f() {\n\tt.Errorf(\"%v\", os.Environ())\n}\n",
	})

	sites, err := environmentPrintSites(root)

	want := []string{filepath.Join("a", "cmdenv_test.go") + ":3", filepath.Join("a", "environ_test.go") + ":3"}
	slices.Sort(sites)
	if err != nil || !slices.Equal(sites, want) {
		t.Errorf("environmentPrintSites = %q, %v, want %q", sites, err, want)
	}
}

func TestEnvironmentPrintSites_RefusesEachFormattingCallAndEachEnvironmentSource(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"a/a_test.go": "package a\nfunc f() {\n" +
			"\tt.Error(cmd.Env)\n" +
			"\tt.Fatal(cmd.Env)\n" +
			"\tt.Log(cmd.Env)\n" +
			"\tt.Logf(\"%v\", cmd.Env)\n" +
			"\t_ = fmt.Sprintf(\"%v\", syscall.Environ())\n" +
			"\tfmt.Printf(\"%v\", strings.Join(os.Environ(), \",\"))\n" +
			"}\n",
	})

	sites, err := environmentPrintSites(root)

	if err != nil || len(sites) != 6 {
		t.Errorf("environmentPrintSites = %q, %v, want 6 sites", sites, err)
	}
}
