//go:build acs

package cycle2718

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const charDeviceBit = "ModeCharDevice"

var exemptFromTheGuard = map[string]bool{
	"internal/bridge/sandbox_terminal.go": true,
	"internal/events/wake/wake.go":        true,
}

var terminalCallers = []string{
	"internal/cli/agentcmd/input.go",
	"internal/phases/ship/verify.go",
	"internal/cli/phasecmd/phase_cycle.go",
}

func isGuardedSource(rel string) bool {
	return strings.HasSuffix(rel, ".go") &&
		!strings.HasSuffix(rel, "_test.go") &&
		!strings.HasPrefix(rel, "internal/term/") &&
		!strings.HasPrefix(rel, "acs/") &&
		!exemptFromTheGuard[rel]
}

func charDevicePredicatesOutsideTerm(t *testing.T, mod string) []string {
	t.Helper()
	files, err := acsassert.WalkModule(mod, isGuardedSource)
	if err != nil {
		t.Fatal(err)
	}
	var offenders []string
	for _, rel := range files {
		raw, err := os.ReadFile(filepath.Join(mod, rel))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), charDeviceBit) {
			offenders = append(offenders, rel)
		}
	}
	return offenders
}

func TestC2718_001_NoModeCharDevicePredicateOutsideTerm(t *testing.T) {
	planted := t.TempDir()
	for rel, body := range map[string]string{
		"internal/x/x.go":           "package x\nvar _ = os.ModeCharDevice\n",
		"internal/x/x_test.go":      "package x\nvar _ = os.ModeCharDevice\n",
		"internal/term/other.go":    "package term\nvar _ = os.ModeCharDevice\n",
		"internal/y/clean.go":       "package y\n",
		"internal/bridge/z.go":      "package bridge\nvar _ = os.ModeCharDevice\n",
		"internal/phases/ship/v.go": "package ship\nvar _ = os.ModeCharDevice\n",
	} {
		path := filepath.Join(planted, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got := strings.Join(charDevicePredicatesOutsideTerm(t, planted), ",")
	if want := "internal/bridge/z.go,internal/phases/ship/v.go,internal/x/x.go"; got != want {
		t.Fatalf("the scanner flags %q, want %q", got, want)
	}

	if offenders := charDevicePredicatesOutsideTerm(t, acsassert.GoModuleDir(t)); len(offenders) > 0 {
		t.Errorf("a ModeCharDevice terminal predicate remains outside internal/term: %v", offenders)
	}
}

func TestC2718_002_TheThreeCallersAskInternalTerm(t *testing.T) {
	mod := acsassert.GoModuleDir(t)
	for _, rel := range terminalCallers {
		raw, err := os.ReadFile(filepath.Join(mod, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		src := string(raw)
		if !strings.Contains(src, `"github.com/mickeyyaya/evolve-loop/go/internal/term"`) || !strings.Contains(src, "term.IsTerminal(") {
			t.Errorf("%s does not decide terminal-ness through internal/term", rel)
		}
	}
}

func TestC2718_003_AGuardTestForbidsTheModeBitOutsideTerm(t *testing.T) {
	mod := acsassert.GoModuleDir(t)
	tests, err := acsassert.WalkModule(mod, func(rel string) bool {
		return strings.HasPrefix(rel, "internal/") && strings.HasSuffix(rel, "_test.go")
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range tests {
		raw, err := os.ReadFile(filepath.Join(mod, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		src := string(raw)
		if strings.Contains(src, charDeviceBit) && (strings.Contains(src, "WalkDir") || strings.Contains(src, "WalkModule")) {
			return
		}
	}
	t.Error("no test under go/internal walks the module and refuses a ModeCharDevice predicate")
}

func funcBody(t *testing.T, file, name string) *ast.BlockStmt {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, decl := range parsed.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == name && fn.Body != nil {
			return fn.Body
		}
	}
	t.Fatalf("%s declares no func %s", file, name)
	return nil
}

func bodyMentions(body *ast.BlockStmt, selector, literal string) (devNull, literalSeen bool) {
	ast.Inspect(body, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.SelectorExpr:
			if id, ok := v.X.(*ast.Ident); ok && id.Name+"."+v.Sel.Name == selector {
				devNull = true
			}
		case *ast.BasicLit:
			if v.Kind == token.STRING && strings.Contains(v.Value, literal) {
				literalSeen = true
			}
		}
		return true
	})
	return devNull, literalSeen
}

func TestC2718_004_InputErrorsTestStopsStandingInForATerminalWithDevNull(t *testing.T) {
	mod := acsassert.GoModuleDir(t)
	file := filepath.Join(mod, "internal", "cli", "agentcmd", "agent_admit_test.go")
	usesDevNull, keepsTerminalCase := bodyMentions(funcBody(t, file, "TestAgentRun_InputErrors"), "os.DevNull", "terminal stdin")
	if usesDevNull {
		t.Error("TestAgentRun_InputErrors still passes /dev/null as the terminal stdin")
	}
	if !keepsTerminalCase {
		t.Error("TestAgentRun_InputErrors dropped its terminal-stdin case")
	}
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     mod,
		Package: "./internal/cli/agentcmd",
		Pattern: "^TestAgentRun_InputErrors$",
		Names:   []string{"TestAgentRun_InputErrors"},
	})
}

func TestC2718_005_ManualConfirmTestStopsStandingInForATerminalWithDevNull(t *testing.T) {
	mod := acsassert.GoModuleDir(t)
	file := filepath.Join(mod, "internal", "phases", "ship", "ship_coverfix_test.go")
	usesDevNull, keepsClosedCase := bodyMentions(funcBody(t, file, "TestVerifyManualConfirmCoverfix_ConfirmationFollowsWhatTheOperatorTypes"), "os.DevNull", "closes before answering")
	if usesDevNull {
		t.Error("the manual-confirm test still passes /dev/null as the terminal stdin")
	}
	if !keepsClosedCase {
		t.Error("the manual-confirm test dropped its closed-terminal case")
	}
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     mod,
		Package: "./internal/phases/ship",
		Pattern: "^TestVerifyManualConfirmCoverfix_ConfirmationFollowsWhatTheOperatorTypes$",
		Names:   []string{"TestVerifyManualConfirmCoverfix_ConfirmationFollowsWhatTheOperatorTypes"},
	})
}
