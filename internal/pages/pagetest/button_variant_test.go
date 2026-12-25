package pagetest

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

var buttonVariantMethods = map[string]bool{
	"Primary": true, "Secondary": true, "Outline": true, "Ghost": true,
	"Danger": true, "Link": true, "Warning": true, "Success": true,
	"Info": true, "Variant": true, "Text": true,
}

// TestEveryButtonChoosesItsVariant guards against another Viva default leaking
// into the hierarchy: since 0.7.1 a bare ui.Button is the neutral default, not
// the primary action it used to be. Every production button names its variant,
// and a primary action explicitly says Primary().
func TestEveryButtonChoosesItsVariant(t *testing.T) {
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the package source")
	}
	// .../internal/pages/pagetest/button_variant_test.go
	internal := filepath.Dir(filepath.Dir(filepath.Dir(source)))
	fset := token.NewFileSet()
	var offenders []string
	err := filepath.WalkDir(internal, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		var ancestors []ast.Node
		ast.Inspect(file, func(node ast.Node) bool {
			if node == nil {
				ancestors = ancestors[:len(ancestors)-1]
				return false
			}
			call, ok := node.(*ast.CallExpr)
			if ok && isButtonConstructor(call) && !buttonChainHasVariant(ancestors) {
				relative, err := filepath.Rel(internal, path)
				if err != nil {
					t.Fatal(err)
				}
				offenders = append(offenders, fmt.Sprintf("%s:%d", filepath.ToSlash(relative), fset.Position(call.Pos()).Line))
			}
			ancestors = append(ancestors, node)
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("walking internal: %v", err)
	}
	if len(offenders) > 0 {
		t.Errorf("ui.Button without an explicit variant; use .Primary() for a primary action, or a quieter variant where it is not one:\n%s",
			strings.Join(offenders, "\n"))
	}
}

func isButtonConstructor(call *ast.CallExpr) bool {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != "Button" {
		return false
	}
	owner, ok := selector.X.(*ast.Ident)
	return ok && owner.Name == "ui"
}

func buttonChainHasVariant(ancestors []ast.Node) bool {
	for _, node := range ancestors {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			continue
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if ok && buttonVariantMethods[selector.Sel.Name] {
			return true
		}
	}
	return false
}
