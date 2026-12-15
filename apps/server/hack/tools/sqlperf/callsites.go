package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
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
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// 数据库调用点：代码里真正把 SQL 发给数据库的那一次调用（GoFrame 模型的查询、写入方法，事务和连接上的执行方法，
// database/sql 的执行方法）。拿 Go 覆盖率对照，列出连库测试从没执行过的调用点：它们发出的 SQL 没被采到，大数据量下没测过。
const (
	gdbPackage = "github.com/gogf/gf/v2/database/gdb"
	sqlPackage = "database/sql"
)

// modelExecMethods 是 *gdb.Model 上会执行 SQL 的方法；Where、Fields 这类只拼条件的不算。
var modelExecMethods = methodSet("All", "AllAndCount", "Array", "Avg", "Chunk", "Count", "CountColumn", "Decrement", "Delete",
	"Exist", "Increment", "Insert", "InsertAndGetId", "InsertIgnore", "Max", "Min", "One", "Replace", "Save", "Scan",
	"ScanAndCount", "ScanList", "Sum", "Update", "UpdateAndGetAffected", "Value")

// connExecMethods 是 gdb.DB、gdb.TX 上直接执行 SQL 的方法。
var connExecMethods = methodSet("Query", "Exec", "GetAll", "GetOne", "GetArray", "GetStruct", "GetStructs", "GetScan",
	"GetValue", "GetCount", "Insert", "InsertIgnore", "InsertAndGetId", "Replace", "Save", "Update", "Delete",
	"DoQuery", "DoExec")

var sqlExecMethods = methodSet("Exec", "ExecContext", "Query", "QueryContext", "QueryRow", "QueryRowContext")

// callsiteExcluded 是不统计的包：生成的 dao/model、测试辅助包、采集钩子。
var callsiteExcluded = []string{"vogo/internal/dao", "vogo/internal/model", "vogo/internal/test/", "vogo/internal/library/sqlobserve"}

func methodSet(names ...string) map[string]bool {
	set := make(map[string]bool, len(names))
	for _, name := range names {
		set[name] = true
	}
	return set
}

type callsite struct {
	File string `json:"file"` // 模块内路径，如 vogo/internal/service/x/y.go
	Line int    `json:"line"`
	Col  int    `json:"-"`
	// StartLine、StartCol 是整条调用链的开头（dao.X.Ctx(ctx)... 的 dao）：按它判断执行到没有。方法名所在的位置可能落在
	// 任何覆盖块之外（链中间的参数里有函数字面量时，覆盖块在字面量处被切开），会把执行过的调用点报成没执行。
	StartLine int    `json:"-"`
	StartCol  int    `json:"-"`
	Function  string `json:"function"`
	Method    string `json:"method"`
	Covered   bool   `json:"covered"`
}

type callsiteOutput struct {
	Total    int                   `json:"total"`
	Covered  int                   `json:"covered"`
	Missing  map[string][]callsite `json:"missing"` // 包 → 没执行过的调用点
	Profiles []string              `json:"profiles"`
}

// runCallsites 找出全部数据库调用点，按覆盖率文件标出执行过的，写 callsites.json。
func runCallsites(opt options, args []string) error {
	fs := flag.NewFlagSet("callsites", flag.ContinueOnError)
	profiles := fs.String("coverprofile", "", "连库测试的覆盖率文件，多个用逗号分隔（go test -coverpkg=vogo/internal/... -coverprofile）")
	allowPath := fs.String("allow", "hack/tools/sqlperf/callsites-allow.yaml", "确实测不了的调用点名单（每条写理由）")
	strict := fs.Bool("strict", false, "名单外有没执行过的调用点、或名单里有已经执行过或已删除的条目时失败（CI 用）")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *profiles == "" {
		return errors.New("需要 -coverprofile")
	}
	sites, err := findCallsites()
	if err != nil {
		return err
	}
	blocks := map[string][]coverBlock{}
	for _, path := range strings.Split(*profiles, ",") {
		if err = readCoverProfile(strings.TrimSpace(path), blocks); err != nil {
			return err
		}
	}
	out := callsiteOutput{Total: len(sites), Missing: map[string][]callsite{}, Profiles: strings.Split(*profiles, ",")}
	for _, site := range sites {
		site.Covered = covered(blocks[site.File], site.StartLine, site.StartCol)
		if site.Covered {
			out.Covered++
			continue
		}
		pkg := strings.TrimPrefix(filepath.Dir(site.File), "vogo/internal/")
		out.Missing[pkg] = append(out.Missing[pkg], site)
	}
	fmt.Printf("数据库调用点 %d 个，连库测试执行过 %d 个\n", out.Total, out.Covered)
	if err = writeJSON(filepath.Join(opt.out, "callsites.json"), out); err != nil || !*strict {
		return err
	}
	allowed, err := loadAllowedCallsites(*allowPath)
	if err != nil {
		return err
	}
	return checkAllowedCallsites(out.Missing, allowed)
}

// allowedCallsite 是名单里一个确实测不了的调用点：Site 写「包内路径 函数 方法」，例如
// 「service/x/y.go sFoo.Bar Model.Update」（不写行号，改代码不用跟着改名单）；同一函数里同一方法的调用点一起放过。
type allowedCallsite struct {
	Site   string `yaml:"site"`
	Reason string `yaml:"reason"`
}

func loadAllowedCallsites(path string) ([]allowedCallsite, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var allowed []allowedCallsite
	if err = yaml.Unmarshal(body, &allowed); err != nil {
		return nil, fmt.Errorf("%s：%w", path, err)
	}
	return allowed, nil
}

// callsiteKey 是调用点在名单里的写法。
func callsiteKey(site callsite) string {
	return strings.TrimPrefix(site.File, "vogo/internal/") + " " + site.Function + " " + site.Method
}

// checkAllowedCallsites：名单外没执行过的调用点要补测试；名单里的条目要写理由，已经执行过或已删除的要从名单里删掉。
func checkAllowedCallsites(missing map[string][]callsite, allowed []allowedCallsite) error {
	allowedKeys := map[string]bool{}
	var problems []string
	for _, entry := range allowed {
		if strings.TrimSpace(entry.Reason) == "" {
			problems = append(problems, fmt.Sprintf("名单里的「%s」没写理由", entry.Site))
		}
		allowedKeys[entry.Site] = true
	}
	used := map[string]bool{}
	for _, sites := range missing {
		for _, site := range sites {
			key := callsiteKey(site)
			if allowedKeys[key] {
				used[key] = true
				continue
			}
			problems = append(problems, fmt.Sprintf("%s:%d %s 的 %s 没有被任何连库测试执行过：补一个执行到它的测试，确实测不了的写进名单并写明理由",
				site.File, site.Line, site.Function, site.Method))
		}
	}
	for _, entry := range allowed {
		if !used[entry.Site] {
			problems = append(problems, fmt.Sprintf("名单里的「%s」已经被测试执行到或已不存在，从名单里删掉", entry.Site))
		}
	}
	if len(problems) == 0 {
		return nil
	}
	sort.Strings(problems)
	return errors.New("数据库调用点检查没通过：\n" + strings.Join(problems, "\n"))
}

type listedPackage struct {
	Dir        string
	ImportPath string
	Export     string
	GoFiles    []string
}

// findCallsites 用 go list 拿到依赖的编译产物，逐个包做类型检查，认出执行 SQL 的调用。
func findCallsites() ([]callsite, error) {
	cmd := exec.Command("go", "list", "-export", "-deps", "-json", "./internal/...")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	raw, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list：%v %s", err, stderr.String())
	}
	exports := map[string]string{}
	var targets []listedPackage
	decoder := json.NewDecoder(bytes.NewReader(raw))
	for {
		var pkg listedPackage
		if err = decoder.Decode(&pkg); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, err
		}
		exports[pkg.ImportPath] = pkg.Export
		if strings.HasPrefix(pkg.ImportPath, "vogo/internal/") && !excludedCallsitePackage(pkg.ImportPath) {
			targets = append(targets, pkg)
		}
	}
	fset := token.NewFileSet()
	imp := importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) {
		if exports[path] == "" {
			return nil, fmt.Errorf("没有 %s 的编译产物", path)
		}
		return os.Open(exports[path])
	})
	var sites []callsite
	for _, pkg := range targets {
		found, err := packageCallsites(fset, imp, pkg)
		if err != nil {
			return nil, err
		}
		sites = append(sites, found...)
	}
	sort.Slice(sites, func(i, j int) bool {
		if sites[i].File != sites[j].File {
			return sites[i].File < sites[j].File
		}
		return sites[i].Line < sites[j].Line
	})
	return sites, nil
}

func excludedCallsitePackage(path string) bool {
	for _, prefix := range callsiteExcluded {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

func packageCallsites(fset *token.FileSet, imp types.Importer, pkg listedPackage) ([]callsite, error) {
	var files []*ast.File
	for _, name := range pkg.GoFiles {
		file, err := parser.ParseFile(fset, filepath.Join(pkg.Dir, name), nil, 0)
		if err != nil {
			return nil, err
		}
		files = append(files, file)
	}
	info := &types.Info{Selections: map[*ast.SelectorExpr]*types.Selection{}}
	if _, err := (&types.Config{Importer: imp}).Check(pkg.ImportPath, fset, files, info); err != nil {
		return nil, fmt.Errorf("类型检查 %s：%w", pkg.ImportPath, err)
	}
	var sites []callsite
	for i, file := range files {
		rel := pkg.ImportPath + "/" + pkg.GoFiles[i]
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			name := receiverName(fn) + fn.Name.Name
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				if method, ok := execMethod(info.Selections[sel]); ok {
					pos, start := fset.Position(sel.Sel.Pos()), fset.Position(call.Pos())
					sites = append(sites, callsite{File: rel, Line: pos.Line, Col: pos.Column, StartLine: start.Line, StartCol: start.Column,
						Function: name, Method: method})
				}
				return true
			})
		}
	}
	return sites, nil
}

// execMethod 判断一次方法调用会不会执行 SQL，返回「类型.方法」。
func execMethod(selection *types.Selection) (string, bool) {
	if selection == nil || selection.Kind() != types.MethodVal {
		return "", false
	}
	method := selection.Obj().Name()
	recv := selection.Recv()
	if ptr, ok := recv.(*types.Pointer); ok {
		recv = ptr.Elem()
	}
	named, ok := recv.(*types.Named)
	if !ok || named.Obj().Pkg() == nil {
		return "", false
	}
	typeName, pkgPath := named.Obj().Name(), named.Obj().Pkg().Path()
	switch {
	case pkgPath == gdbPackage && typeName == "Model" && modelExecMethods[method],
		pkgPath == gdbPackage && (typeName == "DB" || typeName == "TX") && connExecMethods[method],
		pkgPath == sqlPackage && (typeName == "DB" || typeName == "Tx" || typeName == "Conn") && sqlExecMethods[method]:
		return typeName + "." + method, true
	}
	return "", false
}

type coverBlock struct {
	startLine, startCol, endLine, endCol int
	count                                int64
}

// readCoverProfile 读 go test -coverprofile 的文本格式：文件:起行.起列,止行.止列 语句数 次数。
func readCoverProfile(path string, blocks map[string][]coverBlock) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 1<<20), 1<<20)
	for scanner.Scan() {
		line := scanner.Text()
		colon := strings.LastIndex(line, ":")
		if strings.HasPrefix(line, "mode:") || colon < 0 {
			continue
		}
		fields := strings.Fields(line[colon+1:])
		if len(fields) != 3 {
			continue
		}
		var b coverBlock
		if _, err = fmt.Sscanf(fields[0], "%d.%d,%d.%d", &b.startLine, &b.startCol, &b.endLine, &b.endCol); err != nil {
			continue
		}
		if b.count, err = strconv.ParseInt(fields[2], 10, 64); err != nil {
			continue
		}
		blocks[line[:colon]] = append(blocks[line[:colon]], b)
	}
	return scanner.Err()
}

// covered 判断位置所在的语句块有没有执行过（同一位置在多个测试进程的覆盖率里出现时，有一个执行过就算）。
func covered(blocks []coverBlock, line, col int) bool {
	for _, b := range blocks {
		after := line > b.startLine || line == b.startLine && col >= b.startCol
		before := line < b.endLine || line == b.endLine && col <= b.endCol
		if after && before && b.count > 0 {
			return true
		}
	}
	return false
}

// receiverName 是方法的接收者类型名加点（函数没有接收者时为空），和采集记录里的函数名写法一致。
func receiverName(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return ""
	}
	expr := fn.Recv.List[0].Type
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}
	switch t := expr.(type) {
	case *ast.Ident:
		return t.Name + "."
	case *ast.IndexExpr:
		if id, ok := t.X.(*ast.Ident); ok {
			return id.Name + "."
		}
	case *ast.IndexListExpr:
		if id, ok := t.X.(*ast.Ident); ok {
			return id.Name + "."
		}
	}
	return ""
}
