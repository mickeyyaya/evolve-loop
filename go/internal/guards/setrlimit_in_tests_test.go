package guards

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const childProcessHelperPrefix = "TestHelper"

func setrlimitOffenders(root string) ([]string, error) {
	var offenders []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "testdata" || d.Name() == "vendor" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		hits, err := setrlimitCallers(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		for _, name := range hits {
			offenders = append(offenders, filepath.ToSlash(rel)+":"+name)
		}
		return nil
	})
	return offenders, err
}

func setrlimitCallers(path string) ([]string, error) {
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var callers []string
	for _, decl := range file.Decls {
		name := "(package level)"
		if fn, ok := decl.(*ast.FuncDecl); ok {
			name = fn.Name.Name
			if strings.HasPrefix(name, childProcessHelperPrefix) {
				continue
			}
		}
		if callsSetrlimit(decl) {
			callers = append(callers, name)
		}
	}
	return callers, nil
}

func callsSetrlimit(node ast.Node) bool {
	found := false
	ast.Inspect(node, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return !found
		}
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Setrlimit" {
			found = true
		}
		return !found
	})
	return found
}

func TestSetrlimitOffenders_ReportsACallInAnOrdinaryTestBody(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeGoFile(t, root, "a/x_test.go", "package a\n\nimport \"syscall\"\n\nfunc TestX() {\n\t_ = syscall.Setrlimit(syscall.RLIMIT_FSIZE, nil)\n}\n")
	got, err := setrlimitOffenders(root)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a/x_test.go:TestX"}; !slices.Equal(got, want) {
		t.Fatalf("setrlimitOffenders = %q, want %q", got, want)
	}
}

func TestSetrlimitOffenders_AllowsAChildProcessHelperAndItsClosures(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeGoFile(t, root, "a/h_test.go", "package a\n\nimport \"golang.org/x/sys/unix\"\n\nfunc TestHelperWrite() {\n\t_ = unix.Setrlimit(1, nil)\n\tfunc() { _ = unix.Setrlimit(1, nil) }()\n}\n")
	got, err := setrlimitOffenders(root)
	if err != nil || len(got) != 0 {
		t.Fatalf("setrlimitOffenders = (%q, %v), want no hits and no error", got, err)
	}
}

func TestSetrlimitOffenders_ReportsAClosureInsideANonHelperFunction(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeGoFile(t, root, "c_test.go", "package c\n\nimport \"syscall\"\n\nfunc setup() {\n\tfunc() { _ = syscall.Setrlimit(1, nil) }()\n}\n")
	got, err := setrlimitOffenders(root)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"c_test.go:setup"}; !slices.Equal(got, want) {
		t.Fatalf("setrlimitOffenders = %q, want %q", got, want)
	}
}

func TestSetrlimitOffenders_ReportsAPackageLevelCall(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeGoFile(t, root, "p_test.go", "package p\n\nimport \"syscall\"\n\nvar _ = syscall.Setrlimit(1, nil)\n")
	got, err := setrlimitOffenders(root)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"p_test.go:(package level)"}; !slices.Equal(got, want) {
		t.Fatalf("setrlimitOffenders = %q, want %q", got, want)
	}
}

func TestSetrlimitOffenders_ReadsBuildTaggedFilesAndSkipsOtherFiles(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeGoFile(t, root, "t_test.go", "//go:build ignore\n\npackage t\n\nimport \"syscall\"\n\nfunc TestT() { _ = syscall.Setrlimit(1, nil) }\n")
	writeGoFile(t, root, "prod.go", "package t\n\nimport \"syscall\"\n\nfunc Prod() { _ = syscall.Setrlimit(1, nil) }\n")
	writeGoFile(t, root, "testdata/d_test.go", "package d\n\nimport \"syscall\"\n\nfunc TestD() { _ = syscall.Setrlimit(1, nil) }\n")
	writeGoFile(t, root, "vendor/v_test.go", "package v\n\nimport \"syscall\"\n\nfunc TestV() { _ = syscall.Setrlimit(1, nil) }\n")
	got, err := setrlimitOffenders(root)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"t_test.go:TestT"}; !slices.Equal(got, want) {
		t.Fatalf("setrlimitOffenders = %q, want %q", got, want)
	}
}

func TestSetrlimitOffenders_ReportsEveryOffenderInOneFileInOrder(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeGoFile(t, root, "m_test.go", "package m\n\nimport \"syscall\"\n\nfunc TestA() { _ = syscall.Setrlimit(1, nil) }\n\nfunc TestB() { _ = syscall.Setrlimit(1, nil) }\n")
	got, err := setrlimitOffenders(root)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"m_test.go:TestA", "m_test.go:TestB"}; !slices.Equal(got, want) {
		t.Fatalf("setrlimitOffenders = %q, want %q", got, want)
	}
}

func TestSetrlimitOffenders_IgnoresACallWhoseNameOnlySharesAPrefix(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeGoFile(t, root, "r_test.go", "package r\n\nimport \"syscall\"\n\nfunc TestR() { _ = syscall.Setreuid(1, 1) }\n")
	got, err := setrlimitOffenders(root)
	if err != nil || len(got) != 0 {
		t.Fatalf("setrlimitOffenders = (%q, %v), want no hits and no error", got, err)
	}
}

func TestSetrlimitOffenders_AnUnparsableFileIsAnError(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeGoFile(t, root, "bad_test.go", "this is not go")
	if _, err := setrlimitOffenders(root); err == nil {
		t.Fatal("setrlimitOffenders read an unparsable file without an error")
	}
}

func TestSetrlimitOffenders_AMissingRootIsAnError(t *testing.T) {
	t.Parallel()
	if _, err := setrlimitOffenders(filepath.Join(t.TempDir(), "absent")); err == nil {
		t.Fatal("setrlimitOffenders walked a missing root without an error")
	}
}

func TestNoTestLowersAProcessWideRlimitOutsideAChildProcessHelper(t *testing.T) {
	t.Parallel()
	module, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	offenders, err := setrlimitOffenders(module)
	if err != nil {
		t.Fatal(err)
	}
	if len(offenders) > 0 {
		t.Fatalf("a test lowers a process-wide rlimit; every later write in the test binary fails, including the go test log flush. Move the call into a TestHelper* function run through testhost.Command:\n%s", strings.Join(offenders, "\n"))
	}
}
