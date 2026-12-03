package evalqualitycheck

import "go/ast"

func constsWithoutLocals(fn *ast.FuncDecl, consts map[string]string) map[string]string {
	locals := localNames(fn)
	out := make(map[string]string, len(consts))
	for name, value := range consts {
		if !locals[name] {
			out[name] = value
		}
	}
	return out
}

func localNames(fn *ast.FuncDecl) map[string]bool {
	names := map[string]bool{}
	walkScoped(fn, func(_ ast.Node, scopes scopeStack) {
		for _, frame := range scopes {
			for name := range frame.names {
				names[name] = true
			}
		}
	})
	return names
}
