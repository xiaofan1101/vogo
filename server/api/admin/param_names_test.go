package admin_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"vogo/internal/library/fieldpolicy"
)

const adminAPIImportPrefix = "vogo/api/admin"

type apiStructDef struct {
	expr    *ast.StructType
	dir     string
	imports map[string]string
}

// GoFrame 绑定请求参数时先按 json 标签或字段名精确匹配，找不到再按 Go 字段名做大小写折叠、去符号的模糊匹配；
// 字段守卫只认 json 标签。json 标签与字段名的规范键名不同时（如 Category `json:"sourceKind"`），
// 传 category 就能绑定到这个字段而守卫看不见，所以请求结构体及其嵌套结构体的字段两者必须一致。
func TestRequestFieldNamesMatchTheirJSONNames(t *testing.T) {
	defs := parseAdminAPIStructs(t)
	checked := 0
	for key, def := range defs {
		if !strings.HasSuffix(key, "Req") {
			continue
		}
		checked++
		checkStructParamNames(t, defs, key, def, map[string]bool{})
	}
	if checked == 0 {
		t.Fatal("no request structs found under api/admin")
	}
}

func checkStructParamNames(t *testing.T, defs map[string]apiStructDef, owner string, def apiStructDef, visiting map[string]bool) {
	t.Helper()
	for _, field := range def.expr.Fields.List {
		if field.Tag != nil {
			tagValue, _ := strconv.Unquote(field.Tag.Value)
			jsonName, _, _ := strings.Cut(reflect.StructTag(tagValue).Get("json"), ",")
			for _, name := range field.Names {
				if jsonName != "" && jsonName != "-" && fieldpolicy.CanonicalParamKey(jsonName) != fieldpolicy.CanonicalParamKey(name.Name) {
					t.Errorf("%s.%s is sent as %q but GoFrame also binds spellings of %q to it", owner, name.Name, jsonName, name.Name)
				}
			}
		}
		nested, ok := resolveAPIStruct(defs, def, field.Type)
		if !ok || visiting[nested.key] {
			continue
		}
		if nested.key == "" {
			// 内联的匿名结构体没有名字，也不会递归引用自己。
			checkStructParamNames(t, defs, owner, nested.def, visiting)
			continue
		}
		visiting[nested.key] = true
		checkStructParamNames(t, defs, nested.key, nested.def, visiting)
	}
}

type resolvedStruct struct {
	key string
	def apiStructDef
}

// resolveAPIStruct 找出字段类型（去掉指针、切片、映射值）引用的 api/admin 结构体，或内联的匿名结构体。
func resolveAPIStruct(defs map[string]apiStructDef, owner apiStructDef, expr ast.Expr) (resolvedStruct, bool) {
	for {
		switch item := expr.(type) {
		case *ast.StarExpr:
			expr = item.X
			continue
		case *ast.ArrayType:
			expr = item.Elt
			continue
		case *ast.MapType:
			expr = item.Value
			continue
		case *ast.StructType:
			return resolvedStruct{def: apiStructDef{expr: item, dir: owner.dir, imports: owner.imports}}, true
		case *ast.Ident:
			key := owner.dir + "." + item.Name
			def, ok := defs[key]
			return resolvedStruct{key: key, def: def}, ok
		case *ast.SelectorExpr:
			pkg, ok := item.X.(*ast.Ident)
			if !ok {
				return resolvedStruct{}, false
			}
			importPath := owner.imports[pkg.Name]
			if !strings.HasPrefix(importPath, adminAPIImportPrefix) {
				return resolvedStruct{}, false
			}
			key := strings.TrimPrefix(strings.TrimPrefix(importPath, adminAPIImportPrefix), "/") + "." + item.Sel.Name
			def, ok := defs[key]
			return resolvedStruct{key: key, def: def}, ok
		default:
			return resolvedStruct{}, false
		}
	}
}

// parseAdminAPIStructs 按「相对 api/admin 的目录.类型名」收集所有结构体定义。
func parseAdminAPIStructs(t *testing.T) map[string]apiStructDef {
	t.Helper()
	defs := map[string]apiStructDef{}
	err := filepath.WalkDir(".", func(file string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(file, ".go") || strings.HasSuffix(file, "_test.go") {
			return err
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		dir := filepath.ToSlash(filepath.Dir(file))
		if dir == "." {
			dir = ""
		}
		imports := map[string]string{}
		for _, spec := range parsed.Imports {
			importPath, _ := strconv.Unquote(spec.Path.Value)
			name := path.Base(importPath)
			if spec.Name != nil {
				name = spec.Name.Name
			}
			imports[name] = importPath
		}
		for _, decl := range parsed.Decls {
			general, ok := decl.(*ast.GenDecl)
			if !ok || general.Tok != token.TYPE {
				continue
			}
			for _, spec := range general.Specs {
				typeSpec := spec.(*ast.TypeSpec)
				if structType, ok := typeSpec.Type.(*ast.StructType); ok {
					defs[dir+"."+typeSpec.Name.Name] = apiStructDef{expr: structType, dir: dir, imports: imports}
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return defs
}
