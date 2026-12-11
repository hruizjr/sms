package admin

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestOnlyTheQueueUsesTheReviewerPool keeps the cross-tenant reviewer pool to its one approved use (G8-59, DG-6.3):
// the sender ID review queue. Every other read and write goes through the sms_admin pool and, for an
// organization's data, through InTenantTx. A new use of s.review must be a deliberate, reviewed change here.
func TestOnlyTheQueueUsesTheReviewerPool(t *testing.T) {
	t.Parallel()
	allowed := map[string]bool{"ListSenderIDQueue": true, "WithReviewDB": true}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name) //nolint:gosec // a file of this package
		if err != nil {
			t.Fatal(err)
		}
		f, err := parser.ParseFile(fset, name, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				sel, ok := n.(*ast.SelectorExpr)
				if ok && sel.Sel.Name == "review" && !allowed[fn.Name.Name] {
					t.Errorf("%s: %s uses the reviewer pool; only the sender ID queue may (G8-59)", fset.Position(sel.Pos()), fn.Name.Name)
				}
				return true
			})
		}
	}
}
