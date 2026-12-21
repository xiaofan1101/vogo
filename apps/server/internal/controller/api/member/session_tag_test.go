package member

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// 接口文档（hack/contract）按请求结构 g.Meta 的 auth:"memberSession" 标出哪些会员接口需要会话。
// 控制器调用 memberAuthInput，或 memberBoundary 的 authenticated 传 true，就是要会员登录；两边对不上时文档会标错。
func TestMemberSessionTagsMatchTheControllers(t *testing.T) {
	required := controllerRequirements(t)
	tagged := sessionTaggedRequests(t)
	if len(required) == 0 {
		t.Fatal("no member controller methods were found")
	}
	for name, needsSession := range required {
		if needsSession != tagged[name] {
			t.Errorf("%s: controller requires a member session = %v, but auth:\"memberSession\" tag = %v", name, needsSession, tagged[name])
		}
	}
}

// controllerRequirements 返回每个请求结构名对应的控制器是否要求会员会话。
func controllerRequirements(t *testing.T) map[string]bool {
	t.Helper()
	files, err := filepath.Glob("member_v1_*.go")
	if err != nil {
		t.Fatal(err)
	}
	result := map[string]bool{}
	for _, file := range files {
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range parsed.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || fn.Type.Params.NumFields() != 2 {
				continue
			}
			star, ok := fn.Type.Params.List[1].Type.(*ast.StarExpr)
			if !ok {
				continue
			}
			sel, ok := star.X.(*ast.SelectorExpr)
			if !ok || !strings.HasSuffix(sel.Sel.Name, "Req") {
				continue
			}
			result[sel.Sel.Name] = callsRequireMemberSession(fn.Body)
		}
	}
	return result
}

func callsRequireMemberSession(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		switch sel.Sel.Name {
		case "memberAuthInput":
			found = true
		case "memberBoundary":
			if len(call.Args) == 4 {
				if ident, ok := call.Args[3].(*ast.Ident); ok && ident.Name == "true" {
					found = true
				}
			}
		}
		return true
	})
	return found
}

// sessionTaggedRequests 返回会员接口请求结构里 g.Meta 带 auth:"memberSession" 的结构名。
func sessionTaggedRequests(t *testing.T) map[string]bool {
	t.Helper()
	files, err := filepath.Glob("../../../../api/api/member/v1/*.go")
	if err != nil {
		t.Fatal(err)
	}
	result := map[string]bool{}
	for _, file := range files {
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			spec, ok := node.(*ast.TypeSpec)
			if !ok {
				return true
			}
			st, ok := spec.Type.(*ast.StructType)
			if !ok {
				return false
			}
			for _, field := range st.Fields.List {
				sel, ok := field.Type.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "Meta" || field.Tag == nil {
					continue
				}
				raw, err := strconv.Unquote(field.Tag.Value)
				if err != nil {
					t.Fatal(err)
				}
				result[spec.Name.Name] = reflect.StructTag(raw).Get("auth") == "memberSession"
			}
			return false
		})
	}
	return result
}
