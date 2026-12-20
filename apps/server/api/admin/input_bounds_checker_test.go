package admin_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"path"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gogf/gf/v2/util/gvalid"
)

// 本文件是 TestRequestFieldsDeclareInputBounds 的判定实现，规则说明见 input_bounds_test.go。

const (
	// apiImportPrefix 是仓库模块名，导入路径去掉它就是相对 apps/server 的包路径（如 api/admin/system）。
	apiImportPrefix = "vogo/"
	// minExemptionReasonRunes 要求豁免理由至少写清在哪个函数里受限，过短的理由（如“无需限制”）不接受。
	minExemptionReasonRunes = 12
)

// inputBoundRoots 把测试工作目录（api/admin）下的源码目录映射到包路径前缀。
var inputBoundRoots = map[string]string{
	".":      "api/admin",
	"../api": "api/api",
}

// gvalidBuiltinRuleNames 是 GoFrame v2.10.4 gvalid 的内置规则名。拆分规则时与 GoFrame 一致：
// 不认识的片段并回前一个 regex/not-regex，因为正则里可能含有 '|'。
var gvalidBuiltinRuleNames = map[string]bool{
	"after": true, "after-equal": true, "alpha": true, "alpha-dash": true, "alpha-num": true, "array": true,
	"bail": true, "bank-card": true, "before": true, "before-equal": true, "between": true, "boolean": true,
	"ci": true, "date": true, "date-format": true, "datetime": true, "different": true, "domain": true,
	"email": true, "enums": true, "eq": true, "float": true, "foreach": true, "gt": true, "gte": true,
	"in": true, "integer": true, "ip": true, "ipv4": true, "ipv6": true, "json": true, "length": true,
	"lowercase": true, "lt": true, "lte": true, "mac": true, "max": true, "max-length": true, "min": true,
	"min-length": true, "not-eq": true, "not-in": true, "not-regex": true, "numeric": true, "passport": true,
	"password": true, "password2": true, "password3": true, "phone": true, "phone-loose": true,
	"postcode": true, "qq": true, "regex": true, "required": true, "required-if": true,
	"required-if-all": true, "required-unless": true, "required-with": true, "required-with-all": true,
	"required-without": true, "required-without-all": true, "resident-id": true, "same": true, "size": true,
	"telephone": true, "uppercase": true, "url": true,
}

// gvalidDecorativeRules 只是标记，不消耗 foreach：foreach 作用于其后第一条非标记规则。
var gvalidDecorativeRules = map[string]bool{"foreach": true, "bail": true, "ci": true}

// selfBoundedStringRules 本身就限定了取值格式，字符串满足它们就不可能很长。
// email、url、regex、json、phone 等格式规则不在此列，必须另写 max-length。
var selfBoundedStringRules = map[string]bool{
	"in": true, "enums": true, "date": true, "datetime": true, "date-format": true,
	"integer": true, "ip": true, "ipv4": true, "ipv6": true, "mac": true,
}

// patternRequiredRules 必须带取值才有意义：in 要列出枚举值，date-format 要给出格式。
var patternRequiredRules = map[string]bool{"in": true, "date-format": true}

type shapeKind int

const (
	shapeFree    shapeKind = iota // 数值、布尔、时间、上传文件、g.Meta：不需要声明上限
	shapeString                   // string、*string
	shapeSlice                    // []T、[N]T
	shapeMap                      // map[K]V、g.Map 等
	shapeJSON                     // *gjson.Json 可以使用 genfield 注册的序列化字节上限规则
	shapeAny                      // any、interface{}、json.RawMessage、[]byte、*gvar.Var
	shapeStruct                   // api 内结构体或内联匿名结构体
	shapeUnknown                  // 无法判定，需要登记到 externalTypeShapes
)

type fieldShape struct {
	kind      shapeKind
	elem      *fieldShape // 切片元素
	fixedLen  bool        // [N]T 的条数天然有界
	structKey string      // 具名结构体的「包路径.类型名」；内联匿名结构体为空
	structDef apiTypeDef
}

// externalTypeShapes 登记 api 之外的类型。新类型没有登记时测试会提示，而不是默认放过。
var externalTypeShapes = map[string]shapeKind{
	"github.com/gogf/gf/v2/frame/g.Meta":         shapeFree,
	"github.com/gogf/gf/v2/os/gtime.Time":        shapeFree,
	"time.Time":                                  shapeFree,
	"time.Duration":                              shapeFree,
	"github.com/gogf/gf/v2/net/ghttp.UploadFile": shapeFree,
	"github.com/gogf/gf/v2/frame/g.Map":          shapeMap,
	"github.com/gogf/gf/v2/frame/g.MapStrAny":    shapeMap,
	"github.com/gogf/gf/v2/frame/g.MapAnyAny":    shapeMap,
	"github.com/gogf/gf/v2/frame/g.MapStrStr":    shapeMap,
	"github.com/gogf/gf/v2/frame/g.Var":          shapeAny,
	"github.com/gogf/gf/v2/container/gvar.Var":   shapeAny,
	"github.com/gogf/gf/v2/encoding/gjson.Json":  shapeJSON,
	"encoding/json.RawMessage":                   shapeAny,
}

// externalSliceElems 是本身为切片的外部类型及其元素类别。
var externalSliceElems = map[string]shapeKind{
	"github.com/gogf/gf/v2/frame/g.Slice":         shapeAny,
	"github.com/gogf/gf/v2/frame/g.Array":         shapeAny,
	"github.com/gogf/gf/v2/frame/g.SliceStr":      shapeString,
	"github.com/gogf/gf/v2/frame/g.ArrayStr":      shapeString,
	"github.com/gogf/gf/v2/net/ghttp.UploadFiles": shapeFree,
}

var builtinFreeIdents = map[string]bool{
	"bool": true, "int": true, "int8": true, "int16": true, "int32": true, "int64": true,
	"uint": true, "uint8": true, "uint16": true, "uint32": true, "uint64": true, "uintptr": true,
	"float32": true, "float64": true, "byte": true, "rune": true,
}

type apiTypeDef struct {
	pkg     string            // 相对 apps/server 的包路径，如 api/admin/system
	expr    ast.Expr          // 类型定义右侧的表达式
	imports map[string]string // 文件内导入名 -> 导入路径
}

// apiTypeIndex 按「包路径.类型名」收集 api 下的全部类型定义。
type apiTypeIndex map[string]apiTypeDef

func loadAPITypeIndex() (apiTypeIndex, error) {
	index := apiTypeIndex{}
	for root, prefix := range inputBoundRoots {
		err := filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(file, ".go") || strings.HasSuffix(file, "_test.go") {
				return err
			}
			parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, filepath.Dir(file))
			if err != nil {
				return err
			}
			pkg := prefix
			if rel != "." {
				pkg = prefix + "/" + filepath.ToSlash(rel)
			}
			index.addFile(pkg, parsed)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return index, nil
}

func (index apiTypeIndex) addFile(pkg string, file *ast.File) {
	imports := map[string]string{}
	for _, spec := range file.Imports {
		importPath, _ := strconv.Unquote(spec.Path.Value)
		name := path.Base(importPath)
		if spec.Name != nil {
			name = spec.Name.Name
		}
		imports[name] = importPath
	}
	for _, decl := range file.Decls {
		general, ok := decl.(*ast.GenDecl)
		if !ok || general.Tok != token.TYPE {
			continue
		}
		for _, spec := range general.Specs {
			typeSpec := spec.(*ast.TypeSpec)
			index[pkg+"."+typeSpec.Name.Name] = apiTypeDef{pkg: pkg, expr: typeSpec.Type, imports: imports}
		}
	}
}

// classify 判定字段类型的类别；ctx 提供字段所在文件的包路径和导入表。
func (index apiTypeIndex) classify(ctx apiTypeDef, expr ast.Expr) fieldShape {
	switch item := expr.(type) {
	case *ast.StarExpr:
		return index.classify(ctx, item.X)
	case *ast.ParenExpr:
		return index.classify(ctx, item.X)
	case *ast.ArrayType:
		if ident, ok := item.Elt.(*ast.Ident); ok && ident.Name == "byte" && item.Len == nil {
			return fieldShape{kind: shapeAny}
		}
		elem := index.classify(ctx, item.Elt)
		return fieldShape{kind: shapeSlice, elem: &elem, fixedLen: item.Len != nil}
	case *ast.MapType:
		return fieldShape{kind: shapeMap}
	case *ast.InterfaceType:
		return fieldShape{kind: shapeAny}
	case *ast.StructType:
		return fieldShape{kind: shapeStruct, structDef: apiTypeDef{pkg: ctx.pkg, expr: item, imports: ctx.imports}}
	case *ast.Ident:
		return index.classifyIdent(ctx, item.Name)
	case *ast.SelectorExpr:
		pkg, ok := item.X.(*ast.Ident)
		if !ok {
			return fieldShape{kind: shapeUnknown}
		}
		importPath := ctx.imports[pkg.Name]
		if strings.HasPrefix(importPath, apiImportPrefix+"api/") {
			return index.classifyNamed(strings.TrimPrefix(importPath, apiImportPrefix) + "." + item.Sel.Name)
		}
		qualified := importPath + "." + item.Sel.Name
		if elemKind, ok := externalSliceElems[qualified]; ok {
			return fieldShape{kind: shapeSlice, elem: &fieldShape{kind: elemKind}}
		}
		if kind, ok := externalTypeShapes[qualified]; ok {
			return fieldShape{kind: kind}
		}
		return fieldShape{kind: shapeUnknown}
	default:
		return fieldShape{kind: shapeUnknown}
	}
}

func (index apiTypeIndex) classifyIdent(ctx apiTypeDef, name string) fieldShape {
	switch {
	case name == "string":
		return fieldShape{kind: shapeString}
	case name == "any":
		return fieldShape{kind: shapeAny}
	case builtinFreeIdents[name]:
		return fieldShape{kind: shapeFree}
	default:
		return index.classifyNamed(ctx.pkg + "." + name)
	}
}

// classifyNamed 解析 api 内的具名类型：结构体按结构体递归，其余（如 type Ids []int64）按底层类型判定。
func (index apiTypeIndex) classifyNamed(key string) fieldShape {
	def, ok := index[key]
	if !ok {
		return fieldShape{kind: shapeUnknown}
	}
	if _, isStruct := def.expr.(*ast.StructType); isStruct {
		return fieldShape{kind: shapeStruct, structKey: key, structDef: def}
	}
	return index.classify(def, def.expr)
}

type validationRule struct {
	name    string
	pattern string
}

// fieldRules 把 v 标签拆成作用于整个值的规则和 foreach 之后作用于每个元素的规则。
type fieldRules struct {
	whole []validationRule
	each  []validationRule
}

// parseFieldRules 按 GoFrame 的方式读取校验标签：valid 优先于 v，# 之后是提示语。
func parseFieldRules(tag *ast.BasicLit) fieldRules {
	if tag == nil {
		return fieldRules{}
	}
	value, err := strconv.Unquote(tag.Value)
	if err != nil {
		return fieldRules{}
	}
	structTag := reflect.StructTag(value)
	raw, ok := structTag.Lookup("valid")
	if !ok {
		raw = structTag.Get("v")
	}
	return parseRuleText(raw)
}

func parseRuleText(raw string) fieldRules {
	if strings.TrimSpace(raw) == "" {
		return fieldRules{}
	}
	_, ruleText, _ := gvalid.ParseTagValue(raw)
	result := fieldRules{}
	pendingForeach := false
	for _, item := range splitRuleItems(ruleText) {
		name, pattern, _ := strings.Cut(item, ":")
		name = strings.TrimSpace(name)
		if gvalidDecorativeRules[name] {
			pendingForeach = pendingForeach || name == "foreach"
			continue
		}
		rule := validationRule{name: name, pattern: strings.TrimSpace(pattern)}
		if pendingForeach {
			result.each = append(result.each, rule)
			pendingForeach = false
			continue
		}
		result.whole = append(result.whole, rule)
	}
	return result
}

// splitRuleItems 与 gvalid 一致：按 '|' 拆分，不认识的片段属于前一个 regex/not-regex 的正则。
func splitRuleItems(ruleText string) []string {
	items := []string{}
	for _, item := range strings.Split(strings.TrimSpace(ruleText), "|") {
		name, _, _ := strings.Cut(item, ":")
		last := len(items) - 1
		if !gvalidBuiltinRuleNames[strings.TrimSpace(name)] && last >= 0 &&
			(strings.HasPrefix(items[last], "regex") || strings.HasPrefix(items[last], "not-regex")) {
			items[last] += "|" + item
			continue
		}
		items = append(items, item)
	}
	return items
}

// hasCountBound 判断规则里有没有 max-length、length 或 size 上限：对字符串按字符数，对切片和映射按条数。
func hasCountBound(rules []validationRule) bool {
	for _, rule := range rules {
		switch rule.name {
		case "max-length", "size":
			if _, err := strconv.Atoi(rule.pattern); err == nil {
				return true
			}
		case "length":
			if _, max, ok := strings.Cut(rule.pattern, ","); ok {
				if _, err := strconv.Atoi(strings.TrimSpace(max)); err == nil {
					return true
				}
			}
		}
	}
	return false
}

func hasStringBound(rules []validationRule) bool {
	if hasCountBound(rules) {
		return true
	}
	for _, rule := range rules {
		if selfBoundedStringRules[rule.name] && (rule.pattern != "" || !patternRequiredRules[rule.name]) {
			return true
		}
	}
	return false
}

// fieldBoundProblems 返回字段缺少的上限；空表示已经用标签声明完整。
func fieldBoundProblems(shape fieldShape, rules fieldRules) []string {
	switch shape.kind {
	case shapeFree, shapeStruct:
		return nil
	case shapeString:
		if !hasStringBound(rules.whole) {
			return []string{"字符串没有声明 max-length 或 length 上限"}
		}
		return nil
	case shapeSlice:
		return sliceBoundProblems(shape, rules)
	case shapeMap:
		return []string{"映射的键值长度无法用标签声明，需列入豁免并注明在服务层哪个函数里限制条数和键值长度"}
	case shapeJSON:
		for _, rule := range rules.whole {
			if rule.name == "json-bytes" && rule.pattern == "102400" {
				return nil
			}
		}
		fallthrough
	case shapeAny:
		return []string{"任意值没有字节上限，需列入豁免并注明服务层由哪个函数限制序列化后的字节数"}
	default:
		return []string{"无法判定字段类型，请在 externalTypeShapes 中登记它属于哪一类"}
	}
}

func sliceBoundProblems(shape fieldShape, rules fieldRules) []string {
	problems := []string{}
	if !shape.fixedLen && !hasCountBound(rules.whole) {
		problems = append(problems, "切片没有用 max-length 声明条数上限")
	}
	switch shape.elem.kind {
	case shapeFree, shapeStruct:
	case shapeString:
		if !hasStringBound(rules.each) {
			problems = append(problems, "字符串切片没有用 foreach|max-length 限制每个元素的长度")
		}
	default:
		problems = append(problems, "切片元素是映射、任意值或嵌套切片，无法用标签限制，需列入豁免并注明服务层校验函数")
	}
	return problems
}

// inputBoundsChecker 从请求结构体出发检查每个导出字段，并递归进入引用的 api 结构体。
type inputBoundsChecker struct {
	index          apiTypeIndex
	exemptions     map[string]string
	usedExemptions map[string]bool
	visited        map[string]bool
	violations     []string
}

func newInputBoundsChecker(index apiTypeIndex, exemptions map[string]string) *inputBoundsChecker {
	return &inputBoundsChecker{
		index:          index,
		exemptions:     exemptions,
		usedExemptions: map[string]bool{},
		visited:        map[string]bool{},
	}
}

// run 检查所有以 Req 结尾的结构体，返回按字母排序的违规描述和检查过的请求结构体数。
func (c *inputBoundsChecker) run() ([]string, int) {
	roots := []string{}
	for key, def := range c.index {
		if _, isStruct := def.expr.(*ast.StructType); isStruct && strings.HasSuffix(key, "Req") {
			roots = append(roots, key)
		}
	}
	sort.Strings(roots)
	for _, key := range roots {
		c.visitStruct(key, c.index[key])
	}
	c.checkExemptions()
	sort.Strings(c.violations)
	return c.violations, len(roots)
}

func (c *inputBoundsChecker) visitStruct(key string, def apiTypeDef) {
	if c.visited[key] {
		return
	}
	c.visited[key] = true
	c.checkStruct(key, def, def.expr.(*ast.StructType))
}

func (c *inputBoundsChecker) checkStruct(owner string, ctx apiTypeDef, structType *ast.StructType) {
	for _, field := range structType.Fields.List {
		shape := c.index.classify(ctx, field.Type)
		if len(field.Names) == 0 {
			// 嵌入字段：GoFrame 把它的字段平铺进请求，按被嵌入的结构体检查。
			c.descend(owner+"."+types.ExprString(field.Type), shape)
			continue
		}
		rules := parseFieldRules(field.Tag)
		for _, name := range field.Names {
			if !name.IsExported() {
				continue
			}
			key := owner + "." + name.Name
			c.checkField(key, types.ExprString(field.Type), shape, rules)
			c.descend(key, shape)
		}
	}
}

func (c *inputBoundsChecker) checkField(key, typeText string, shape fieldShape, rules fieldRules) {
	problems := fieldBoundProblems(shape, rules)
	if _, exempt := c.exemptions[key]; exempt {
		c.usedExemptions[key] = true
		if len(problems) == 0 {
			c.violations = append(c.violations, fmt.Sprintf("%s (%s): 标签已声明上限，请删除豁免条目", key, typeText))
		}
		return
	}
	for _, problem := range problems {
		c.violations = append(c.violations, fmt.Sprintf("%s (%s): %s", key, typeText, problem))
	}
}

// descend 进入字段引用的结构体（含切片元素）；内联匿名结构体以字段键作为属主。
func (c *inputBoundsChecker) descend(fieldKey string, shape fieldShape) {
	switch shape.kind {
	case shapeSlice:
		c.descend(fieldKey, *shape.elem)
	case shapeStruct:
		if shape.structKey == "" {
			c.checkStruct(fieldKey, shape.structDef, shape.structDef.expr.(*ast.StructType))
			return
		}
		c.visitStruct(shape.structKey, shape.structDef)
	}
}

func (c *inputBoundsChecker) checkExemptions() {
	for key, reason := range c.exemptions {
		if !c.usedExemptions[key] {
			c.violations = append(c.violations, fmt.Sprintf("%s: 豁免条目没有对应的请求字段，请删除", key))
		}
		if utf8.RuneCountInString(strings.TrimSpace(reason)) < minExemptionReasonRunes || strings.Contains(reason, "无需") {
			c.violations = append(c.violations, fmt.Sprintf("%s: 豁免理由要写明在哪个函数里受限", key))
		}
	}
}
