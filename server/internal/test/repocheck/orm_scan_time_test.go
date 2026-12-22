package repocheck

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
	"unicode"
)

const (
	gdbPackage   = "github.com/gogf/gf/v2/database/gdb"
	gvarPackage  = "github.com/gogf/gf/v2/container/gvar"
	gconvPackage = "github.com/gogf/gf/v2/util/gconv"
)

// scanTimeFieldName 是按名字判断的时间字段（CreatedAt、LoginTime、ValidUntil）；只有日期的 …Date 不算。
var scanTimeFieldName = regexp.MustCompile(`(At|Time|Until)$`)

// 数据库按会话时区（配置里是 Asia/Shanghai）返回 timestamptz。GoFrame 把它扫描进 string 字段时写成会话时区的
// "2006-01-02 15:04:05"，不带时区，前端按浏览器时区解析会偏几个小时。ORM 扫描目标里的时间字段要声明成 *gtime.Time，
// 给前端时用 viewtime.Format 转成 UTC 的 RFC 3339；只有同一条查询里写成
// to_char(<列> AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"') ... AS <列> 的列可以扫描进 string。
// 按类型判断：用 go list 取依赖的导出数据，对 internal 下的包做类型检查，找出参数是扫描目标的 gdb/gvar 扫描方法，
// 以及从查询结果转换结构体的 gconv 调用。
func TestORMScanTargetsKeepTimestampsAsTime(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	packages, exports := listPackagesWithExports(t, root)
	fset := token.NewFileSet()
	imports := importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) {
		file := exports[path]
		if file == "" {
			return nil, fmt.Errorf("no export data for %s", path)
		}
		return os.Open(file)
	})
	var problems []string
	checked := 0
	for _, pkg := range packages {
		files := make([]*ast.File, 0, len(pkg.GoFiles))
		sources := map[*ast.File][]byte{}
		for _, name := range pkg.GoFiles {
			path := filepath.Join(pkg.Dir, name)
			source, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			file, err := parser.ParseFile(fset, path, source, 0)
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, file)
			sources[file] = source
		}
		info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Uses: map[*ast.Ident]types.Object{}}
		if _, err := (&types.Config{Importer: imports}).Check(pkg.ImportPath, fset, files, info); err != nil {
			t.Fatalf("type-check %s: %v", pkg.ImportPath, err)
		}
		checked++
		for _, file := range files {
			problems = append(problems, scanTimeProblems(fset, file, sources[file], info)...)
		}
	}
	if checked == 0 {
		t.Fatal("no internal packages were checked; the rule would pass vacuously")
	}
	sort.Strings(problems)
	for _, problem := range problems {
		t.Error(problem)
	}
}

type listedPackage struct {
	ImportPath string
	Dir        string
	Export     string
	GoFiles    []string
}

// listPackagesWithExports 返回要检查的 internal 包（生成的 dao/do/entity 和测试辅助包除外）和全部依赖的导出数据文件。
func listPackagesWithExports(t *testing.T, root string) ([]listedPackage, map[string]string) {
	t.Helper()
	command := exec.Command("go", "list", "-export", "-deps", "-json=ImportPath,Dir,Export,GoFiles", "./internal/...")
	command.Dir = root
	output, err := command.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			t.Fatalf("go list -export: %v\n%s", err, exitErr.Stderr)
		}
		t.Fatalf("go list -export: %v", err)
	}
	exports := map[string]string{}
	var packages []listedPackage
	decoder := json.NewDecoder(strings.NewReader(string(output)))
	for {
		var pkg listedPackage
		if err := decoder.Decode(&pkg); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		exports[pkg.ImportPath] = pkg.Export
		if scanTimeCheckedPackage(pkg.ImportPath) {
			packages = append(packages, pkg)
		}
	}
	return packages, exports
}

func scanTimeCheckedPackage(path string) bool {
	if !strings.HasPrefix(path, "vogo/internal/") {
		return false
	}
	for _, skipped := range []string{"vogo/internal/dao", "vogo/internal/model/do", "vogo/internal/model/entity", "vogo/internal/test"} {
		if path == skipped || strings.HasPrefix(path, skipped+"/") {
			return false
		}
	}
	return true
}

// scanTimeProblems 找出文件里把时间列扫描进 string 字段的调用。
func scanTimeProblems(fset *token.FileSet, file *ast.File, source []byte, info *types.Info) []string {
	var problems []string
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		for _, target := range scanTargets(call, info) {
			text := string(source[fset.Position(call.Pos()).Offset:fset.Position(call.End()).Offset])
			for _, field := range stringTimeFields(info.TypeOf(target), "", map[types.Type]bool{}) {
				if !selectsUTCText(text, field.column) {
					problems = append(problems, fmt.Sprintf("%s: ORM scan reads column %s into string field %s; declare it *gtime.Time and format it with viewtime.Format, "+
						`or select to_char(%[2]s AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"') AS %[2]s`,
						fset.Position(call.Pos()), field.column, field.path))
				}
			}
		}
		return true
	})
	return problems
}

// scanTargets 返回调用里接收查询结果的参数：gdb/gvar 的 Scan、Struct、Structs 等方法的参数，
// 以及 gconv.Struct/Structs/Scan 从 gdb 查询结果转换时的目标。
func scanTargets(call *ast.CallExpr, info *types.Info) []ast.Expr {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	function, ok := info.Uses[selector.Sel].(*types.Func)
	if !ok || function.Pkg() == nil {
		return nil
	}
	signature := function.Type().(*types.Signature)
	switch path, name := function.Pkg().Path(), function.Name(); {
	case signature.Recv() != nil && (path == gdbPackage || path == gvarPackage):
		switch name {
		case "Scan", "ScanAndCount", "ScanList", "Struct", "Structs", "GetScan", "GetStruct", "GetStructs":
			return call.Args
		}
	case signature.Recv() == nil && path == gconvPackage && len(call.Args) >= 2:
		switch name {
		case "Struct", "Structs", "Scan", "StructTag", "StructsTag":
			if source := info.TypeOf(call.Args[0]); source != nil && strings.Contains(source.String(), gdbPackage+".") {
				return call.Args[1:2]
			}
		}
	}
	return nil
}

type scanTimeField struct{ path, column string }

// stringTimeFields 列出扫描目标（含指针、切片和嵌入的结构体）里按名字看是时间、类型是 string 的字段。
func stringTimeFields(target types.Type, prefix string, seen map[types.Type]bool) []scanTimeField {
	for {
		switch value := target.(type) {
		case *types.Pointer:
			target = value.Elem()
			continue
		case *types.Slice:
			target = value.Elem()
			continue
		case *types.Map:
			target = value.Elem()
			continue
		}
		break
	}
	if target == nil || seen[target] {
		return nil
	}
	seen[target] = true
	structure, ok := target.Underlying().(*types.Struct)
	if !ok {
		return nil
	}
	if named, ok := target.(*types.Named); ok && prefix == "" {
		prefix = named.Obj().Name() + "."
	}
	var fields []scanTimeField
	for index := 0; index < structure.NumFields(); index++ {
		field := structure.Field(index)
		if field.Embedded() {
			fields = append(fields, stringTimeFields(field.Type(), prefix, seen)...)
			continue
		}
		basic, ok := field.Type().(*types.Basic)
		if !ok || basic.Kind() != types.String || !scanTimeFieldName.MatchString(field.Name()) {
			continue
		}
		fields = append(fields, scanTimeField{path: prefix + field.Name(), column: scanColumnName(field.Name(), reflect.StructTag(structure.Tag(index)))})
	}
	return fields
}

// scanColumnName 按 GoFrame 的映射取字段对应的列名：orm 标签、json 标签，没有标签时按字段名转蛇形。
func scanColumnName(name string, tag reflect.StructTag) string {
	for _, key := range []string{"orm", "json"} {
		if value, _, _ := strings.Cut(tag.Get(key), ","); value != "" && value != "-" {
			return value
		}
	}
	var column strings.Builder
	for index, char := range name {
		if unicode.IsUpper(char) && index > 0 {
			column.WriteByte('_')
		}
		column.WriteRune(unicode.ToLower(char))
	}
	return column.String()
}

// selectsUTCText 判断查询里这一列是不是文字：用项目统一的 to_char 写成 UTC 的 RFC 3339（可包在 COALESCE、CASE 里），
// 或者取自 JSON 的文本字段（->>，服务端写入 JSON 时已是 UTC 的 RFC 3339，不是 timestamptz）。
func selectsUTCText(query, column string) bool {
	alias := `\s+AS\s+` + regexp.QuoteMeta(column) + `\b`
	utcText := regexp.MustCompile(`AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'\)[^,]*(?:,\s*''\))?[^,]*?` + alias)
	jsonText := regexp.MustCompile(`->>\s*'[^']*'\s*(?:,\s*''\))?` + alias)
	return utcText.MatchString(query) || jsonText.MatchString(query)
}
