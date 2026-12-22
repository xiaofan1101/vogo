package i18n

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// serverRoot 是后端模块根目录（server），扫描其中 api 和 internal 下的非测试代码。
const serverRoot = "../../.."

const modulePath = "vogo"

// keyPattern 是编码的形状：领域 + 点 + 名称。
var keyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*\.[A-Za-z0-9_.-]+$`)

// keyFamilies 是按前缀拼出来的编码族：代码里不逐个写出完整编码（例如按配置键拼 config.items.<键>.name），
// 由各自的测试保证每个成员都登记了。
var keyFamilies = []string{
	// 系统配置：配置项名称和说明、分组标题、选项名称，由 service/system/config 的测试检查每项都登记了。
	"config.items.", "config.groups.", "config.options.",
	// 操作日志标题里的模块名和操作名：按路由的第一段、最后一段拼编码，没有登记的显示路由原文。
	"operlog.modules.", "operlog.actions.",
	// 操作日志的操作对象类型：按业务交给操作日志的对象类型拼编码，由 service/system/auditlog 的测试检查每个都登记了。
	"operlog.targets.",
	// 日志外发的目标类型名、日志种类名和给租户管理员的通知：按类型、种类、事件拼编码，由 service/logforward 的测试检查每个都登记了。
	"logforward.kinds.", "logforward.types.", "logforward.events.", "inbox.log_forward_", "encryption.fields.", "inbox.encryption_",
	// 探测步骤和失败原因按编码翻译，由 service/encryption 对照探测结果的取值检查。
	"encryption.probe_",
	// 内置开放 API 的默认名称和所属服务名：按接口编码、服务拼编码，由 service/system/openapi 的测试检查每个都登记了。
	"openapi.apis.", "openapi.services.",
	// 初始化 SQL 写入的内置数据（菜单、角色、部门、岗位、定时任务、字典）的标题、名称和说明，
	// 由 internal/test/repocheck 的 seed_text_test.go 对照初始化数据检查。
	"menu.seed.", "dict.seed.", "role.seed.", "dept.seed.", "post.seed.", "cron.seed.",
	// 后台导出文件的表头和代码的名称：按导出类型、列名、取值类别拼编码，由 service/system/exporttask 的测试检查每列都登记了。
	"export_column.", "export_value.",
	// 回收站里代码的名称：按代码拼编码，由 internal/test/repocheck 的 recycle_code_names_test.go 对照初始化 SQL 的取值检查。
	"recycle.agent_type_", "recycle.route_strategy_", "recycle.dependency_condition_",
}

// messageCall 描述一个把提示当参数的函数：参数位置。
type messageCall struct {
	pkg, name string
	arg       int
}

// 直接接收提示或编码的函数；包内把自己的字符串参数原样传给它们的函数（报错辅助函数）也算，自动识别。
var directMessageCalls = []messageCall{
	{"vogo/internal/library/inputerror", "New", 1},
	{"vogo/internal/library/inputerror", "Invalid", 0},
	{"vogo/internal/library/inputerror", "Internal", 0},
	{"vogo/internal/library/inputerror", "Wrap", 1},
	{"vogo/internal/library/i18n", "T", 1},
	{"vogo/internal/library/i18n", "Text", 1},
	{"vogo/internal/library/i18n", "M", 0},
	{"github.com/gogf/gf/v2/errors/gerror", "NewCode", 1},
	{"github.com/gogf/gf/v2/errors/gerror", "NewCodef", 1},
	{"github.com/gogf/gf/v2/errors/gerror", "NewCodeSkip", 2},
	{"github.com/gogf/gf/v2/errors/gerror", "NewCodeSkipf", 2},
	{"github.com/gogf/gf/v2/errors/gerror", "WrapCode", 2},
	{"github.com/gogf/gf/v2/errors/gerror", "WrapCodef", 2},
	{"github.com/gogf/gf/v2/errors/gerror", "WrapCodeSkip", 3},
	{"github.com/gogf/gf/v2/errors/gerror", "WrapCodeSkipf", 3},
}

// keyCalls 是参数必须是编码（不能是中文原文）的函数。
var keyCalls = map[string]bool{
	"vogo/internal/library/inputerror.New": true, "vogo/internal/library/inputerror.Invalid": true,
	"vogo/internal/library/inputerror.Internal": true, "vogo/internal/library/inputerror.Wrap": true,
	"vogo/internal/library/i18n.T": true, "vogo/internal/library/i18n.Text": true, "vogo/internal/library/i18n.M": true,
}

type sourcePackage struct {
	path   string
	files  []*ast.File
	consts map[string]ast.Expr
}

type sourceScan struct {
	fset     *token.FileSet
	packages map[string]*sourcePackage
}

func scanSource(t *testing.T) *sourceScan {
	t.Helper()
	scan := &sourceScan{fset: token.NewFileSet(), packages: map[string]*sourcePackage{}}
	for _, top := range []string{"api", "internal", "utility"} {
		err := filepath.WalkDir(filepath.Join(serverRoot, top), func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if entry.Name() == "testdata" || entry.Name() == "logs" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			file, err := parser.ParseFile(scan.fset, path, nil, parser.ParseComments)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(serverRoot, filepath.Dir(path))
			importPath := modulePath + "/" + filepath.ToSlash(rel)
			pkg := scan.packages[importPath]
			if pkg == nil {
				pkg = &sourcePackage{path: importPath, consts: map[string]ast.Expr{}}
				scan.packages[importPath] = pkg
			}
			pkg.files = append(pkg.files, file)
			for _, decl := range file.Decls {
				gen, ok := decl.(*ast.GenDecl)
				if !ok || gen.Tok != token.CONST {
					continue
				}
				for _, spec := range gen.Specs {
					value := spec.(*ast.ValueSpec)
					for index, name := range value.Names {
						if index < len(value.Values) {
							pkg.consts[name.Name] = value.Values[index]
						}
					}
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return scan
}

// imports 返回文件里导入名到导入路径的对应。
func imports(file *ast.File) map[string]string {
	names := map[string]string{}
	for _, spec := range file.Imports {
		importPath, _ := strconv.Unquote(spec.Path.Value)
		name := importPath[strings.LastIndex(importPath, "/")+1:]
		if spec.Name != nil {
			name = spec.Name.Name
		}
		names[name] = importPath
	}
	return names
}

// constString 把表达式算成字符串常量：字面量、包内或其他包的常量、常量相加。
func (scan *sourceScan) constString(pkg *sourcePackage, file *ast.File, expr ast.Expr, depth int) (string, bool) {
	if depth > 8 {
		return "", false
	}
	switch e := expr.(type) {
	case *ast.BasicLit:
		if e.Kind != token.STRING {
			return "", false
		}
		value, err := strconv.Unquote(e.Value)
		return value, err == nil
	case *ast.ParenExpr:
		return scan.constString(pkg, file, e.X, depth+1)
	case *ast.Ident:
		if value, ok := pkg.consts[e.Name]; ok {
			return scan.constString(pkg, file, value, depth+1)
		}
	case *ast.SelectorExpr:
		if x, ok := e.X.(*ast.Ident); ok {
			if other := scan.packages[imports(file)[x.Name]]; other != nil {
				if value, ok := other.consts[e.Sel.Name]; ok {
					return scan.constString(other, nil, value, depth+1)
				}
			}
		}
	case *ast.BinaryExpr:
		if e.Op == token.ADD {
			left, okLeft := scan.constString(pkg, file, e.X, depth+1)
			right, okRight := scan.constString(pkg, file, e.Y, depth+1)
			return left + right, okLeft && okRight
		}
	}
	return "", false
}

// calleeOf 返回调用的函数全名（导入路径.函数名）；包内调用用本包路径。
func calleeOf(pkg *sourcePackage, file *ast.File, call *ast.CallExpr) string {
	switch fn := call.Fun.(type) {
	case *ast.Ident:
		return pkg.path + "." + fn.Name
	case *ast.SelectorExpr:
		if x, ok := fn.X.(*ast.Ident); ok {
			if importPath, ok := imports(file)[x.Name]; ok {
				return importPath + "." + fn.Sel.Name
			}
		}
	}
	return ""
}

// messageArgs 找出全部把提示当参数的函数：直接的，加上把自己的字符串参数原样转交过去的包内函数（反复找到不再增加）。
func (scan *sourceScan) messageArgs() map[string]int {
	calls := map[string]int{}
	for _, call := range directMessageCalls {
		calls[call.pkg+"."+call.name] = call.arg
	}
	for changed := true; changed; {
		changed = false
		for _, pkg := range scan.packages {
			for _, file := range pkg.files {
				for _, decl := range file.Decls {
					fn, ok := decl.(*ast.FuncDecl)
					if !ok || fn.Body == nil || fn.Recv != nil {
						continue
					}
					name := pkg.path + "." + fn.Name.Name
					if _, known := calls[name]; known {
						continue
					}
					params := map[string]int{}
					index := 0
					for _, field := range fn.Type.Params.List {
						for _, paramName := range field.Names {
							if ident, ok := field.Type.(*ast.Ident); ok && ident.Name == "string" {
								params[paramName.Name] = index
							}
							index++
						}
						if len(field.Names) == 0 {
							index++
						}
					}
					ast.Inspect(fn.Body, func(node ast.Node) bool {
						call, ok := node.(*ast.CallExpr)
						if !ok {
							return true
						}
						arg, isMessage := calls[calleeOf(pkg, file, call)]
						if !isMessage || arg >= len(call.Args) {
							return true
						}
						if ident, ok := call.Args[arg].(*ast.Ident); ok {
							if position, ok := params[ident.Name]; ok {
								if _, known := calls[name]; !known {
									calls[name] = position
									changed = true
								}
							}
						}
						return true
					})
				}
			}
		}
	}
	return calls
}

type finding struct {
	pkg, position, text string
}

type coverage struct {
	keys      []finding // 必须登记在翻译表里的编码
	legacy    []finding // 直接写的中文提示
	noMessage []finding // 没写提示的校验规则
	errorText []finding // 把报错原文（err.Error()）当提示或编码传入
	literals  map[string]bool
}

var hanText = regexp.MustCompile(`\p{Han}`)

// skippedRuleFlags 是校验标签里不需要提示的开关。
var skippedRuleFlags = map[string]bool{"bail": true, "ci": true, "foreach": true}

func (scan *sourceScan) collect() coverage {
	result := coverage{literals: map[string]bool{}}
	calls := scan.messageArgs()
	for _, pkg := range scan.packages {
		for _, file := range pkg.files {
			ast.Inspect(file, func(node ast.Node) bool {
				switch n := node.(type) {
				case *ast.BasicLit:
					if n.Kind == token.STRING {
						if value, err := strconv.Unquote(n.Value); err == nil {
							result.literals[value] = true
						}
					}
				case *ast.CallExpr:
					callee := calleeOf(pkg, file, n)
					arg, isMessage := calls[callee]
					if !isMessage || arg >= len(n.Args) {
						return true
					}
					position := scan.fset.Position(n.Args[arg].Pos()).String()
					if isErrorText(n.Args[arg]) {
						result.errorText = append(result.errorText, finding{pkg.path, position, callee})
						return true
					}
					if value, ok := scan.constString(pkg, file, n.Args[arg], 0); ok {
						switch {
						case hanText.MatchString(value):
							result.legacy = append(result.legacy, finding{pkg.path, position, value})
						case keyCalls[callee] || keyPattern.MatchString(value):
							result.keys = append(result.keys, finding{pkg.path, position, value})
						}
						return true
					}
					// 拼出来的提示：里面有中文字面量就算中文提示。
					ast.Inspect(n.Args[arg], func(inner ast.Node) bool {
						if lit, ok := inner.(*ast.BasicLit); ok && lit.Kind == token.STRING && hanText.MatchString(lit.Value) {
							result.legacy = append(result.legacy, finding{pkg.path, position, lit.Value})
							return false
						}
						return true
					})
				case *ast.Field:
					if n.Tag == nil {
						return true
					}
					tag, _ := strconv.Unquote(n.Tag.Value)
					rules, ok := reflect.StructTag(tag).Lookup("v")
					if !ok || strings.TrimSpace(rules) == "" {
						return true
					}
					position := scan.fset.Position(n.Tag.Pos()).String()
					rulePart, messagePart, hasMessages := strings.Cut(rules, "#")
					if at := strings.Index(rulePart, "@"); at >= 0 {
						rulePart = rulePart[at+1:]
					}
					var messages []string
					if hasMessages {
						messages = strings.Split(messagePart, "|")
					}
					needed := 0
					for rule := range strings.SplitSeq(rulePart, "|") {
						name, _, _ := strings.Cut(strings.TrimSpace(rule), ":")
						if name != "" && !skippedRuleFlags[name] {
							needed++
						}
					}
					for _, message := range messages {
						message = strings.TrimSpace(message)
						switch {
						case hanText.MatchString(message):
							result.legacy = append(result.legacy, finding{pkg.path, position, message})
						case message != "":
							result.keys = append(result.keys, finding{pkg.path, position, message})
							result.literals[message] = true
						}
					}
					if missing := needed - len(messages); missing > 0 {
						for range missing {
							result.noMessage = append(result.noMessage, finding{pkg.path, position, rules})
						}
					}
				}
				return true
			})
		}
	}
	return result
}

// 代码里用到的编码都登记在翻译表里；不允许直接写中文的提示、没写提示编码的校验规则和把报错原文当编码。
func TestCodeUsesOnlyRegisteredKeys(t *testing.T) {
	result := scanSource(t).collect()
	for _, f := range result.keys {
		if !Has(f.text) {
			t.Errorf("%s: 编码 %q 没有登记在翻译表里", f.position, f.text)
		}
	}
	// 报错原文不是编码：按编码查不到时原样返回，英文界面也会收到中文，reason 为空。底层包要返回按编码创建的报错，
	// 调用方原样返回或把 inputerror.Message 的结果作为参数。
	for _, f := range result.errorText {
		t.Errorf("%s: %s 的提示参数是报错原文（err.Error()），应改为按编码创建的报错", f.position, f.text)
	}
	// 报错和校验提示一律写编码：直接写中文会在英文界面显示中文；校验规则不写编码会显示 GoFrame 自带的英文默认提示。
	for _, f := range result.legacy {
		t.Errorf("%s: 提示 %q 直接写了中文，应改为登记在翻译表里的编码", f.position, f.text)
	}
	for _, f := range result.noMessage {
		t.Errorf("%s: 校验规则 %q 没写提示编码", f.position, f.text)
	}
}

// 翻译表里的编码都被代码用到：作为字符串出现在代码或校验标签里，或属于登记的编码族。
func TestCatalogHasNoUnusedKeys(t *testing.T) {
	result := scanSource(t).collect()
	for key := range currentCatalog()[Default] {
		if result.literals[key] || slices.ContainsFunc(keyFamilies, func(prefix string) bool { return strings.HasPrefix(key, prefix) }) {
			continue
		}
		t.Errorf("翻译表里的编码 %s 没有被代码用到", key)
	}
}

// isErrorText 判断表达式是否为 x.Error() 调用。校验结果的 FirstError().Error() 是校验标签里写的提示编码，不算原文。
func isErrorText(expr ast.Expr) bool {
	call, ok := expr.(*ast.CallExpr)
	if !ok || len(call.Args) != 0 {
		return false
	}
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != "Error" {
		return false
	}
	if inner, ok := selector.X.(*ast.CallExpr); ok {
		if innerSelector, ok := inner.Fun.(*ast.SelectorExpr); ok && innerSelector.Sel.Name == "FirstError" {
			return false
		}
	}
	return true
}
