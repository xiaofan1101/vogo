package repocheck

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestServiceWritesFollowGoFrameORMContracts(t *testing.T) {
	serviceDir := currentTestDir(t)
	err := filepath.WalkDir(serviceDir, func(filePath string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".go" || strings.HasSuffix(entry.Name(), "_test.go") {
			return nil
		}
		fileSet := token.NewFileSet()
		parsed, err := parser.ParseFile(fileSet, filePath, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			switch current := node.(type) {
			case *ast.CompositeLit:
				checkDOAutoTimeFields(t, fileSet, filePath, current)
			case *ast.CallExpr:
				checkORMDataArgument(t, fileSet, filePath, current)
				checkRawDMLValue(t, fileSet, filePath, current)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func checkDOAutoTimeFields(t *testing.T, fileSet *token.FileSet, filePath string, literal *ast.CompositeLit) {
	selector, ok := literal.Type.(*ast.SelectorExpr)
	if !ok {
		return
	}
	packageName, ok := selector.X.(*ast.Ident)
	if !ok || packageName.Name != "do" {
		return
	}
	for _, element := range literal.Elts {
		field, ok := element.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		name, ok := field.Key.(*ast.Ident)
		if !ok {
			continue
		}
		switch name.Name {
		case "CreatedAt", "UpdatedAt", "DeletedAt":
			position := fileSet.Position(field.Pos())
			t.Errorf("%s:%d: %s.%s must rely on GoFrame automatic time maintenance", relativeServicePath(currentTestDir(t), filePath), position.Line, selector.Sel.Name, name.Name)
		}
	}
}

func checkORMDataArgument(t *testing.T, fileSet *token.FileSet, filePath string, call *ast.CallExpr) {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != "Data" || len(call.Args) == 0 {
		return
	}
	literal, ok := call.Args[0].(*ast.CompositeLit)
	if !ok {
		return
	}
	isMap := false
	switch dataType := literal.Type.(type) {
	case *ast.MapType:
		isMap = true
	case *ast.SelectorExpr:
		packageName, packageOK := dataType.X.(*ast.Ident)
		isMap = packageOK && packageName.Name == "g" && dataType.Sel.Name == "Map"
	}
	if isMap {
		position := fileSet.Position(literal.Pos())
		t.Errorf("%s:%d: ORM Data writes must use generated do structs instead of maps", relativeServicePath(currentTestDir(t), filePath), position.Line)
	}
}

func checkRawDMLValue(t *testing.T, fileSet *token.FileSet, filePath string, call *ast.CallExpr) {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != "Value" {
		return
	}
	rawCall, ok := selector.X.(*ast.CallExpr)
	if !ok || len(rawCall.Args) == 0 {
		return
	}
	rawSelector, ok := rawCall.Fun.(*ast.SelectorExpr)
	if !ok || rawSelector.Sel.Name != "Raw" {
		return
	}
	literal, ok := rawCall.Args[0].(*ast.BasicLit)
	if !ok || literal.Kind != token.STRING {
		return
	}
	query, err := strconv.Unquote(literal.Value)
	if err != nil {
		return
	}
	normalized := strings.ToLower(strings.TrimSpace(query))
	if !strings.Contains(normalized, "returning") {
		return
	}
	if strings.HasPrefix(normalized, "insert") || strings.HasPrefix(normalized, "update") || strings.HasPrefix(normalized, "delete") || strings.HasPrefix(normalized, "with") {
		position := fileSet.Position(call.Pos())
		t.Errorf("%s:%d: Raw DML RETURNING must use Scan/Query, not Value", relativeServicePath(currentTestDir(t), filePath), position.Line)
	}
}
