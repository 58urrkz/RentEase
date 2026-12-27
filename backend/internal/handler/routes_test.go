package handler

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
	"testing"
)

// Discover the mounted handlers and their dispatch keys independently of the
// document. Fail closed when a new path prefix has no known dispatcher.
func checkPlatformRoutes(t *testing.T, paths spec) {
	files := token.NewFileSet()
	parse := func(file string) *ast.File {
		f, err := parser.ParseFile(files, file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	literal := func(e ast.Expr) string {
		value, ok := e.(*ast.BasicLit)
		if !ok || value.Kind != token.STRING {
			return ""
		}
		s, err := strconv.Unquote(value.Value)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	expected := map[string]string{}
	prefixes := map[string]bool{}
	ast.Inspect(parse("../router/router.go"), func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 2 {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || (selector.Sel.Name != "Handle" && selector.Sel.Name != "HandleFunc") {
			return true
		}
		pattern := literal(call.Args[0])
		if pattern == "GET /healthz" || pattern == "GET /readyz" {
			expected[strings.TrimPrefix(pattern, "GET ")] = "get"
		} else if strings.HasPrefix(pattern, "/api/v2/") {
			if strings.HasSuffix(pattern, "/") {
				prefixes[pattern] = true
			} else {
				expected[pattern] = "post"
			}
		}
		return true
	})
	for _, file := range []string{"platform.go", "operations.go", "resident.go", "listings.go"} {
		prefix := ""
		register := func(e ast.Expr) {
			if path := literal(e); path != "" {
				if prefix == "" {
					t.Fatalf("%s dispatch without prefix", file)
				}
				expected[prefix+path] = "post"
			}
		}
		isPath := func(e ast.Expr) bool { v, ok := e.(*ast.Ident); return ok && v.Name == "path" }
		ast.Inspect(parse(file), func(n ast.Node) bool {
			switch v := n.(type) {
			case *ast.CallExpr:
				if sel, ok := v.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "TrimPrefix" && len(v.Args) == 2 && strings.HasPrefix(literal(v.Args[1]), "/api/v2/") {
					prefix = literal(v.Args[1])
					if !prefixes[prefix] {
						t.Fatalf("unmounted API prefix %s", prefix)
					}
					delete(prefixes, prefix)
				}
			case *ast.SwitchStmt:
				if isPath(v.Tag) {
					for _, c := range v.Body.List {
						for _, e := range c.(*ast.CaseClause).List {
							register(e)
						}
					}
				}
			case *ast.BinaryExpr:
				if v.Op == token.EQL && isPath(v.X) {
					register(v.Y)
				}
			}
			return true
		})
	}
	if len(prefixes) > 0 {
		t.Fatalf("unknown API dispatchers: %v", prefixes)
	}
	for path, enabled := range collections {
		if enabled {
			expected["/api/v2/"+path] = "get"
		}
	}
	for path, method := range expected {
		methods, ok := paths[path].(spec)
		if !ok || len(methods) != 1 || methods[method] == nil {
			t.Errorf("document %s %s", method, path)
		}
	}
	for path := range paths {
		if _, ok := expected[path]; !ok {
			t.Errorf("documented path missing in Go: %s", path)
		}
	}
	t.Logf("checked %d paths against Go dispatchers", len(expected))
}
