package repocheck

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"vogo/internal/library/recyclecatalog"
	"vogo/internal/library/relations"
)

// 删除前的引用检查：回收站登记的租户资源（recyclecatalog.DeletedDataResources 里不带 NoTenant 的资源，生成的模块在 init 里
// 登记的也算）被模块删除时，要在同一个事务里、软删除之前调用 relations.RestrictDeletedDataChildrenTx，或在已锁住记录后调用
// relations.ValidateDeletedDataReferences(..., true)：还有未删除的子记录以强关系指向它时拦下。漏了的话软删除不拦，强关系的
// 子记录指向已删除的父记录，只在回收站永久删除时才检查。代码生成的模块可以引用任何回收站登记的租户资源，所以没有登记的
// 表引用它的资源也要检查。
//
// 用静态检查而不是逐个模块连库删一遍：资源有四十多个，各模块删除前的权限、数据范围、状态和配额条件都不同，逐个造数据既慢又
// 容易漏掉新加的删除入口；扫源码能覆盖每一处删除写法，不连库也能跑。连库的行为测试在 devtool 的
// TestGeneratedReferencesBlockDeletingTheirParentsPostgres（代码生成的模块引用用户、角色、菜单、公告和从属的 Agent 配置）。
//
// 认定为「软删除这张表」的写法（Unscoped 之后的 Delete 是物理删除，属于回收站永久删除和保留期清理，不算）：
//   - Data(do.<表>{DeletedBy: ...})，或 Data 的参数是赋过这种 do 对象的局部变量（项目约定软删除先写删除人再 Delete；
//     gdb.Raw("NULL") 是恢复时清空，不算）；
//   - 对 dao.<表>、tx.Model(dao.<表>.Table())、tx.Model("<表>") 开头的查询，以及赋过这类查询的局部变量调用 Delete()；
//   - SQL 里 UPDATE <表> SET ... deleted_at = NOW()/参数；
//   - 连带删除从属记录：relations.SoftDeletePermissionRelationsTx、recycle.SoftDeleteOwnedRelationsTx 的父表参数（字面量）
//     算作删除这张父表。删除前的引用检查要看到还没删除的从属记录，才能查出引用它们的数据，所以检查要在连带删除之前。
//
// 要求所在的函数（含其中的回调）在这一处之前调用引用检查，表名参数是同一张表的字面量。模块自己连带删除别的资源表（没登记成
// 从属关系的）也是一处软删除，要对被连带删除的记录做引用检查（例如删除节点前检查它的证书）。连带删除从属记录只能经
// SoftDeletePermissionRelationsTx，它按回收站目录的从属关系登记删除，引用检查按同一份登记查从属记录有没有被引用。
// 把查询当参数传进来的删除认不出来，所以还要求每个租户资源至少找到一处删除，或写进 tenantResourcesWithoutModuleDelete 并写明理由。

// deleteReferenceCheckExemption 是不在删除前做引用检查的一处软删除的理由。unreferenced 为 true 时理由依赖「没有登记的表引用
// 这张表」：一旦有引用登记（手写的或代码生成的模块的），检查失败，要改为做引用检查。
type deleteReferenceCheckExemption struct {
	reason       string
	unreferenced bool
}

// deleteReferenceCheckExemptions 的键是「表 函数」，函数写成 internal 下的目录.接收者.函数名。
var deleteReferenceCheckExemptions = map[string]deleteReferenceCheckExemption{
	"admin_menu service/tenant.sTenantPackage.syncTenantMenusTx": {
		reason: "平台变更套餐时收回套餐外的内置菜单：套餐变更不能因租户里的数据失败；同一批里的上下级菜单一起删除，" +
			"角色的菜单授权先物理删除",
	},
	"sys_attachment service/system/attachment.DeleteAttachmentsTx": {
		reason: "系统生成的导出文件（deleted_by 为 0）：不属于文件管理、不进回收站，导出任务到期、失败或成为孤儿时直接申请永久删除；" +
			"引用它的只有导出任务自己（sys_export_task.attachment_id），清理时随后清掉",
	},
	"gen_codes service/devtool.sGen.Delete": {
		reason:       "平台专用的代码生成配置：代码生成器不允许引用平台专用资源（devtool 的 genReferenceParents），也没有手写的引用",
		unreferenced: true,
	},
}

// tenantResourcesWithoutModuleDelete 是没有模块删除入口的租户资源：键是表名，值是理由。
var tenantResourcesWithoutModuleDelete = map[string]string{
	"agent_configuration": "从属于运行环境（deletedOwnedRelations）：只随运行环境一起删除、一起恢复（relations.SoftDeletePermissionRelationsTx），" +
		"删除运行环境前的引用检查会查引用这些配置的数据",
	"agent_enrollment_ticket": "接入票据不删除：过期、用过或撤销后按状态保留为历史",
	"job_execution":           "执行记录只由保留期清理物理删除（jobcenter/maintenance.go），没有模块删除入口",
	"job_execution_shard":     "执行分片随执行记录由保留期清理物理删除，没有模块删除入口",
	"job_execution_attempt":   "执行尝试随执行记录由保留期清理物理删除，没有模块删除入口",
	"job_log_chunk":           "执行日志只由保留期清理物理删除，没有模块删除入口",
	"job_alert_event":         "任务告警事件只由保留期清理物理删除，没有模块删除入口",
	"monitor_alert_incident":  "告警事件只会被确认、解决，不删除",
}

type deleteReferenceSite struct {
	table    string
	function string
	position string
	pos      token.Pos
}

type deleteReferenceCheck struct {
	table string
	pos   token.Pos
}

func TestTenantResourceDeletesCheckReferences(t *testing.T) {
	resources := tenantDeletedDataResources()
	internalDir, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	scanner := &deleteReferenceScanner{
		internalDir: internalDir,
		doTables:    readDOTables(t, filepath.Join(internalDir, "model", "do")),
		daoTables:   readDAOTables(t, filepath.Join(internalDir, "dao")),
		fileSet:     token.NewFileSet(),
	}
	sites, checks := scanner.scan(t)
	found := checkDeleteSites(t, resources, sites, checks)
	for table, keys := range resources {
		_, exempt := tenantResourcesWithoutModuleDelete[table]
		switch {
		case found[table] && exempt:
			t.Errorf("%s 已经有删除代码，从 tenantResourcesWithoutModuleDelete 里去掉", table)
		case !found[table] && !exempt:
			t.Errorf("回收站资源 %s（表 %s）没找到删除代码：删除时用 Data(do.<表>{DeletedBy: ...}) 写删除人，或对 dao 开头的查询调用 Delete()，"+
				"检查才认得出；确实没有模块删除入口的，在 internal/test/repocheck/delete_reference_check_test.go 的 "+
				"tenantResourcesWithoutModuleDelete 里写明理由", strings.Join(keys, "、"), table)
		}
	}
	for table := range tenantResourcesWithoutModuleDelete {
		if _, ok := resources[table]; !ok {
			t.Errorf("%s 不是回收站登记的租户资源，从 tenantResourcesWithoutModuleDelete 里去掉", table)
		}
	}
}

// tenantDeletedDataResources 返回回收站登记的租户资源：表 → 资源键。
func tenantDeletedDataResources() map[string][]string {
	resources := map[string][]string{}
	for key, resource := range recyclecatalog.DeletedDataResources {
		if !resource.NoTenant {
			resources[resource.Table] = append(resources[resource.Table], key)
		}
	}
	for table := range resources {
		sort.Strings(resources[table])
	}
	return resources
}

// checkDeleteSites 检查每处软删除之前都做了引用检查或有豁免（同一函数同一张表只报一次），返回找到删除代码的表。
func checkDeleteSites(t *testing.T, resources map[string][]string, sites []deleteReferenceSite, checks map[string][]deleteReferenceCheck) map[string]bool {
	t.Helper()
	referencedBy := map[string]string{}
	for _, relation := range relations.TenantOrphanRelations() {
		referencedBy[relation.ParentTable] = relation.ChildTable + "." + relation.ChildColumn
	}
	found, reported, usedExemptions := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, site := range sites {
		if _, ok := resources[site.table]; !ok {
			continue
		}
		found[site.table] = true
		key := site.table + " " + site.function
		if reported[key] || checkedBefore(checks[site.function], site) {
			continue
		}
		reported[key] = true
		exemption, exempt := deleteReferenceCheckExemptions[key]
		if !exempt {
			t.Errorf("%s: %s 软删除了 %s（回收站资源 %s），之前没有做引用检查。在这个函数的删除事务里、软删除之前调用 "+
				"relations.RestrictDeletedDataChildrenTx(ctx, tx, %q, id)（已锁住记录时也可以 relations.ValidateDeletedDataReferences(ctx, tx, %q, id, true)），"+
				"写法见 internal/service/system/org/post.go 的 Delete；确实不需要检查的，在 internal/test/repocheck/delete_reference_check_test.go 的 "+
				"deleteReferenceCheckExemptions 里登记 %q 并写明理由",
				site.position, site.function, site.table, strings.Join(resources[site.table], "、"), site.table, site.table, key)
			continue
		}
		usedExemptions[key] = true
		if exemption.unreferenced && referencedBy[site.table] != "" {
			t.Errorf("%s: %s 的豁免要求没有表引用 %s，但现在 %s 引用了它：在软删除之前调用 relations.RestrictDeletedDataChildrenTx(ctx, tx, %q, id)，"+
				"再从 internal/test/repocheck/delete_reference_check_test.go 的 deleteReferenceCheckExemptions 里去掉 %q",
				site.position, site.function, site.table, referencedBy[site.table], site.table, key)
		}
	}
	for key := range deleteReferenceCheckExemptions {
		if !usedExemptions[key] {
			t.Errorf("豁免 %q 已经用不到（删除前已做引用检查，或这处删除已不存在），从 deleteReferenceCheckExemptions 里去掉", key)
		}
	}
	return found
}

// checkedBefore 判断函数里在这处软删除之前对同一张表做了引用检查。
func checkedBefore(checks []deleteReferenceCheck, site deleteReferenceSite) bool {
	for _, check := range checks {
		if check.table == site.table && check.pos < site.pos {
			return true
		}
	}
	return false
}

type deleteReferenceScanner struct {
	internalDir string
	doTables    map[string]string
	daoTables   map[string]string
	fileSet     *token.FileSet
}

// deleteReferenceSkippedDirs 是不扫描的目录：生成的 dao、do、entity 和测试工具。
var deleteReferenceSkippedDirs = map[string]bool{"dao": true, "model": true, "test": true}

func (s *deleteReferenceScanner) scan(t *testing.T) ([]deleteReferenceSite, map[string][]deleteReferenceCheck) {
	t.Helper()
	var sites []deleteReferenceSite
	checks := map[string][]deleteReferenceCheck{}
	err := filepath.WalkDir(s.internalDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if rel, _ := filepath.Rel(s.internalDir, path); deleteReferenceSkippedDirs[filepath.ToSlash(rel)] {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(s.fileSet, path, nil, 0)
		if err != nil {
			return err
		}
		relDir, _ := filepath.Rel(s.internalDir, filepath.Dir(path))
		names := fileImportNames(file)
		for _, decl := range file.Decls {
			function, ok := decl.(*ast.FuncDecl)
			if !ok || function.Body == nil {
				continue
			}
			label := filepath.ToSlash(relDir) + "." + functionLabel(function)
			functionSites, functionChecks := s.scanFunction(names, function, label)
			sites = append(sites, functionSites...)
			checks[label] = append(checks[label], functionChecks...)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return sites, checks
}

func functionLabel(function *ast.FuncDecl) string {
	if function.Recv == nil || len(function.Recv.List) == 0 {
		return function.Name.Name
	}
	receiver := function.Recv.List[0].Type
	if star, ok := receiver.(*ast.StarExpr); ok {
		receiver = star.X
	}
	if ident, ok := receiver.(*ast.Ident); ok {
		return ident.Name + "." + function.Name.Name
	}
	return function.Name.Name
}

// fileImportNames 返回 dao、do、relations、recycle 几个包在文件里的导入名；文件就在 relations 包里时，relations 的函数不带包名调用。
func fileImportNames(file *ast.File) map[string]string {
	names := map[string]string{}
	for _, spec := range file.Imports {
		path, _ := strconv.Unquote(spec.Path.Value)
		name := path[strings.LastIndex(path, "/")+1:]
		if spec.Name != nil {
			name = spec.Name.Name
		}
		switch path {
		case "vogo/internal/dao":
			names["dao"] = name
		case "vogo/internal/model/do":
			names["do"] = name
		case "vogo/internal/library/relations":
			names["relations"] = name
		case "vogo/internal/service/system/recycle":
			names["recycle"] = name
		}
	}
	if file.Name.Name == "relations" {
		names["relations"] = ""
	}
	return names
}

// deleteReferenceSoftDeleteSQL 认出 SQL 里的软删除：UPDATE <表> SET ... deleted_at = NOW()、CURRENT_TIMESTAMP 或参数。
var deleteReferenceSoftDeleteSQL = regexp.MustCompile(`(?is)\bupdate\s+(?:\w+\.)?(\w+)(?:\s+\w+)?\s+set\b[^;]*?\bdeleted_at\s*=\s*(?:now\(\)|current_timestamp|clock_timestamp\(\)|\$\d+|\?)`)

type deleteReferenceChain struct {
	table    string
	unscoped bool
}

// deleteReferenceFunctionScan 是扫描一个函数时的状态：局部变量赋过的查询和写了删除人的 do 对象，找到的软删除和引用检查。
type deleteReferenceFunctionScan struct {
	*deleteReferenceScanner
	names     map[string]string
	label     string
	variables map[string]deleteReferenceChain
	stamps    map[string]string
	sites     []deleteReferenceSite
	checks    []deleteReferenceCheck
}

func (s *deleteReferenceScanner) scanFunction(names map[string]string, function *ast.FuncDecl, label string) ([]deleteReferenceSite, []deleteReferenceCheck) {
	scan := &deleteReferenceFunctionScan{
		deleteReferenceScanner: s, names: names, label: label,
		variables: map[string]deleteReferenceChain{}, stamps: map[string]string{},
	}
	ast.Inspect(function.Body, scan.visit)
	return scan.sites, scan.checks
}

func (f *deleteReferenceFunctionScan) visit(node ast.Node) bool {
	switch current := node.(type) {
	case *ast.AssignStmt:
		if len(current.Lhs) == len(current.Rhs) {
			for index, lhs := range current.Lhs {
				if ident, ok := lhs.(*ast.Ident); ok {
					f.trackVariable(f.names, ident.Name, current.Rhs[index], f.variables, f.stamps)
				}
			}
		}
	case *ast.ValueSpec:
		if len(current.Names) == len(current.Values) {
			for index, name := range current.Names {
				f.trackVariable(f.names, name.Name, current.Values[index], f.variables, f.stamps)
			}
		}
	case *ast.BasicLit:
		if value, err := strconv.Unquote(current.Value); current.Kind == token.STRING && err == nil {
			for _, match := range deleteReferenceSoftDeleteSQL.FindAllStringSubmatch(value, -1) {
				f.addSite(strings.ToLower(match[1]), current.Pos())
			}
		}
	case *ast.CallExpr:
		f.visitCall(current)
	}
	return true
}

func (f *deleteReferenceFunctionScan) visitCall(call *ast.CallExpr) {
	if check, ok := referenceCheckCall(f.names, call); ok {
		f.checks = append(f.checks, check)
		return
	}
	if table, ok := ownedCascadeCall(f.names, call); ok {
		f.addSite(table, call.Pos())
		return
	}
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return
	}
	switch {
	case selector.Sel.Name == "Data" && len(call.Args) == 1:
		f.addSite(f.stampTable(f.names, call.Args[0], f.stamps), call.Pos())
	case selector.Sel.Name == "Delete" && len(call.Args) == 0:
		if chain := f.chainTable(f.names, selector.X, f.variables); !chain.unscoped {
			f.addSite(chain.table, call.Pos())
		}
	}
}

func (f *deleteReferenceFunctionScan) addSite(table string, pos token.Pos) {
	if table == "" {
		return
	}
	position := f.fileSet.Position(pos)
	rel, _ := filepath.Rel(f.internalDir, position.Filename)
	f.sites = append(f.sites, deleteReferenceSite{
		table: table, function: f.label, pos: pos,
		position: "internal/" + filepath.ToSlash(rel) + ":" + strconv.Itoa(position.Line),
	})
}

// trackVariable 记下局部变量赋的值：查询（用于认出之后的 Delete()）或写了删除人的 do 对象（用于认出之后的 Data(变量)）。
func (s *deleteReferenceScanner) trackVariable(names map[string]string, name string, value ast.Expr, variables map[string]deleteReferenceChain, stamps map[string]string) {
	if chain := s.chainTable(names, value, variables); chain.table != "" {
		variables[name] = chain
	}
	if literal, ok := value.(*ast.CompositeLit); ok {
		if table := s.deletedByStamp(names, literal); table != "" {
			stamps[name] = table
		}
	}
}

// stampTable 返回 Data 参数里写了删除人的 do 对象对应的表：do 字面量，或赋过这种字面量的局部变量。
func (s *deleteReferenceScanner) stampTable(names map[string]string, arg ast.Expr, stamps map[string]string) string {
	switch current := arg.(type) {
	case *ast.CompositeLit:
		return s.deletedByStamp(names, current)
	case *ast.Ident:
		return stamps[current.Name]
	}
	return ""
}

// deletedByStamp 返回写了删除人（DeletedBy 不是 gdb.Raw("NULL")）的 do 对象对应的表。
func (s *deleteReferenceScanner) deletedByStamp(names map[string]string, literal *ast.CompositeLit) string {
	selector, ok := literal.Type.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	if pkg, ok := selector.X.(*ast.Ident); !ok || names["do"] == "" || pkg.Name != names["do"] {
		return ""
	}
	for _, element := range literal.Elts {
		field, ok := element.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		if key, ok := field.Key.(*ast.Ident); !ok || key.Name != "DeletedBy" {
			continue
		}
		if call, ok := field.Value.(*ast.CallExpr); ok {
			if raw, ok := call.Fun.(*ast.SelectorExpr); ok && raw.Sel.Name == "Raw" {
				return ""
			}
		}
		return s.doTables[selector.Sel.Name]
	}
	return ""
}

// chainTable 顺着链式调用找到查询的表：dao.<表>、Model(dao.<表>.Table())、Model("<表>")，或赋过这类查询的局部变量。
func (s *deleteReferenceScanner) chainTable(names map[string]string, expr ast.Expr, variables map[string]deleteReferenceChain) deleteReferenceChain {
	unscoped := false
	for {
		switch current := expr.(type) {
		case *ast.ParenExpr:
			expr = current.X
		case *ast.CallExpr:
			selector, ok := current.Fun.(*ast.SelectorExpr)
			if !ok {
				return deleteReferenceChain{}
			}
			if selector.Sel.Name == "Unscoped" {
				unscoped = true
			}
			if selector.Sel.Name == "Model" && len(current.Args) > 0 {
				if table := s.modelArgumentTable(names, current.Args[0]); table != "" {
					return deleteReferenceChain{table: table, unscoped: unscoped}
				}
			}
			expr = selector.X
		case *ast.SelectorExpr:
			if pkg, ok := current.X.(*ast.Ident); ok && names["dao"] != "" && pkg.Name == names["dao"] {
				return deleteReferenceChain{table: s.daoTables[current.Sel.Name], unscoped: unscoped}
			}
			return deleteReferenceChain{}
		case *ast.Ident:
			chain, ok := variables[current.Name]
			if !ok {
				return deleteReferenceChain{}
			}
			return deleteReferenceChain{table: chain.table, unscoped: unscoped || chain.unscoped}
		default:
			return deleteReferenceChain{}
		}
	}
}

func (s *deleteReferenceScanner) modelArgumentTable(names map[string]string, arg ast.Expr) string {
	switch current := arg.(type) {
	case *ast.BasicLit:
		value, _ := strconv.Unquote(current.Value)
		return value
	case *ast.CallExpr:
		selector, ok := current.Fun.(*ast.SelectorExpr)
		if !ok || selector.Sel.Name != "Table" {
			return ""
		}
		if inner, ok := selector.X.(*ast.SelectorExpr); ok {
			if pkg, ok := inner.X.(*ast.Ident); ok && names["dao"] != "" && pkg.Name == names["dao"] {
				return s.daoTables[inner.Sel.Name]
			}
		}
	}
	return ""
}

// ownedCascadeCall 认出连带删除从属记录的调用：relations.SoftDeletePermissionRelationsTx 或
// recycle.SoftDeleteOwnedRelationsTx(ctx, tx, tenantID, "<父表>", ...)，返回父表。
func ownedCascadeCall(names map[string]string, call *ast.CallExpr) (string, bool) {
	name := calledFunction(names, call, "relations")
	if name != "SoftDeletePermissionRelationsTx" {
		if name = calledFunction(names, call, "recycle"); name != "SoftDeleteOwnedRelationsTx" {
			return "", false
		}
	}
	if len(call.Args) < 4 {
		return "", false
	}
	literal, ok := call.Args[3].(*ast.BasicLit)
	if !ok || literal.Kind != token.STRING {
		return "", false
	}
	table, err := strconv.Unquote(literal.Value)
	return table, err == nil
}

// calledFunction 返回调用的函数名，调用的不是 pkg 包（导入名见 fileImportNames，包内调用不带包名）时返回空串。
func calledFunction(names map[string]string, call *ast.CallExpr, pkg string) string {
	pkgName, imported := names[pkg]
	if !imported {
		return ""
	}
	switch fn := call.Fun.(type) {
	case *ast.Ident:
		if pkgName == "" {
			return fn.Name
		}
	case *ast.SelectorExpr:
		if ident, ok := fn.X.(*ast.Ident); ok && pkgName != "" && ident.Name == pkgName {
			return fn.Sel.Name
		}
	}
	return ""
}

// referenceCheckCall 认出删除前的引用检查：RestrictDeletedDataChildrenTx(ctx, tx, "<表>", id) 或
// ValidateDeletedDataReferences(ctx, tx, "<表>", id, true)，表名要写成字面量。
func referenceCheckCall(names map[string]string, call *ast.CallExpr) (deleteReferenceCheck, bool) {
	name := calledFunction(names, call, "relations")
	switch name {
	case "RestrictDeletedDataChildrenTx":
		if len(call.Args) != 4 {
			return deleteReferenceCheck{}, false
		}
	case "ValidateDeletedDataReferences":
		if len(call.Args) != 5 {
			return deleteReferenceCheck{}, false
		}
		if activeOnly, ok := call.Args[4].(*ast.Ident); !ok || activeOnly.Name != "true" {
			return deleteReferenceCheck{}, false
		}
	default:
		return deleteReferenceCheck{}, false
	}
	literal, ok := call.Args[2].(*ast.BasicLit)
	if !ok || literal.Kind != token.STRING {
		return deleteReferenceCheck{}, false
	}
	table, err := strconv.Unquote(literal.Value)
	if err != nil {
		return deleteReferenceCheck{}, false
	}
	return deleteReferenceCheck{table: table, pos: call.Pos()}, true
}

// readDOTables 读出 do 结构体名到表名的对应（结构体的 orm:"table:<表>" 标签）。
func readDOTables(t *testing.T, dir string) map[string]string {
	t.Helper()
	tables := map[string]string{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, entry.Name()), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			spec, ok := node.(*ast.TypeSpec)
			if !ok {
				return true
			}
			structType, ok := spec.Type.(*ast.StructType)
			if !ok {
				return false
			}
			for _, field := range structType.Fields.List {
				if field.Tag == nil {
					continue
				}
				tag, _ := strconv.Unquote(field.Tag.Value)
				orm := reflect.StructTag(tag).Get("orm")
				if table, ok := strings.CutPrefix(orm, "table:"); ok {
					table, _, _ = strings.Cut(table, ",")
					tables[spec.Name.Name] = strings.TrimSpace(table)
				}
			}
			return false
		})
	}
	if len(tables) == 0 {
		t.Fatalf("no do structs found in %s", dir)
	}
	return tables
}

// readDAOTables 读出 dao 变量名到表名的对应：gf gen dao 按表名命名文件，每个文件声明一个变量。
func readDAOTables(t *testing.T, dir string) map[string]string {
	t.Helper()
	tables := map[string]string{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, entry.Name()), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.VAR {
				continue
			}
			for _, spec := range gen.Specs {
				for _, name := range spec.(*ast.ValueSpec).Names {
					tables[name.Name] = strings.TrimSuffix(entry.Name(), ".go")
				}
			}
		}
	}
	if len(tables) == 0 {
		t.Fatalf("no dao variables found in %s", dir)
	}
	return tables
}
