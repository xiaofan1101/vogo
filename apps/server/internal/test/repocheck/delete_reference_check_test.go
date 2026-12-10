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

// 删除前的引用检查：受保护的表（relations.ReferenceProtectedTables：回收站登记的租户资源，以及被强关系引用的租户表，
// 含代码生成的模块登记的）被删除时，要在同一个事务里、删除之前调用 relations.RestrictDeletedDataChildrenTx 或
// relations.ValidateDeletedDataReferences：还有子记录以强关系指向它时拦下。代码生成的模块可以引用任何回收站登记的租户
// 资源，所以现在没有表引用的资源也要检查。确实不需要检查的删除登记在下面的 deleteReferenceCheckExemptions。
//
// 用静态检查而不是逐个模块连库删一遍：受保护的表有五十张，各模块删除前的权限、数据范围、状态和配额条件都不同，逐个造数据
// 既慢又容易漏掉新加的删除入口；扫源码能覆盖每一处删除写法，不连库也能跑。
//
// 认定为「删除这张表」的写法：
//   - Data(do.<表>{DeletedBy: ...})，或 Data 的参数是赋过这种 do 对象的局部变量（项目约定软删除先写删除人再 Delete；
//     gdb.Raw("NULL") 是恢复时清空，不算）；
//   - 对 dao.<表>、tx.Model(dao.<表>.Table())、tx.Model("<表>") 开头的查询，以及赋过这类查询的局部变量调用 Delete()，
//     Unscoped 之后的物理删除也算；
//   - SQL 里的 DELETE FROM <表>，以及 UPDATE <表> SET ... deleted_at = NOW()/参数；
//   - 连带删除从属记录：relations.SoftDeletePermissionRelationsTx、recycle.SoftDeleteOwnedRelationsTx 的父表参数（字面量）
//     算作删除这张父表。删除前的引用检查要看到还没删除的从属记录，才能查出引用它们的数据，所以检查要在连带删除之前。
//
// 要求所在的函数（含其中的回调）在这一处之前对同一张表做引用检查（表名参数是字面量），或这个函数登记了豁免这张表；
// 拼 SQL、执行删除的未导出辅助函数，看它在包内的每个调用方调用之前做了没有。模块自己连带删除别的受保护表（没登记成从属
// 关系的）也是一处删除，要对被连带删除的记录做引用检查。把查询当参数传进来、表名是变量的删除认不出来，所以还要求每个
// 回收站资源至少找到一处删除，或写进 tenantResourcesWithoutModuleDelete 并写明理由。

// deleteReferenceCheckExemption 是一个函数里不做删除前引用检查的删除：豁免哪些表、为什么。unreferenced 为 true 时理由依赖
// 「没有强关系引用这些表」：一旦有表以强关系引用它们（手写的或代码生成的模块登记的），检查失败，要改为做引用检查。
type deleteReferenceCheckExemption struct {
	tables       []string
	reason       string
	unreferenced bool
}

// deleteReferenceCheckExemptions 是全部豁免，键是函数（internal 下的目录.接收者.函数名）。名单只给这个检查读，业务代码
// 里没有对应的调用：豁免的函数整段都不要求检查。用不到的条目（函数已不存在、已改为做检查、不再删这些表）检查会失败。
var deleteReferenceCheckExemptions = map[string]deleteReferenceCheckExemption{
	"service/tenant.sTenantPackage.syncTenantMenusTx": {
		tables: []string{"admin_menu"},
		reason: "平台变更套餐时收回套餐外的内置菜单：套餐变更不能因租户里的数据失败；同一批里的上下级菜单一起删除，角色的菜单授权先物理删除",
	},
	"service/system/attachment.DeleteAttachmentsTx": {
		tables: []string{"sys_attachment"},
		reason: "系统生成的导出文件（deleted_by 为 0）：不属于文件管理、不进回收站，导出任务到期、失败或成为孤儿时直接申请永久删除；" +
			"引用它的只有导出任务自己（sys_export_task.attachment_id），到期清理在同一事务里清掉（exporttask 的 clearExpiredExportArtifact）",
	},
	"service/devtool.sGen.Delete": {
		tables:       []string{"gen_codes"},
		reason:       "平台专用的代码生成配置：代码生成器不允许引用平台专用资源（devtool 的 genReferenceParents），也没有手写的引用",
		unreferenced: true,
	},
	"service/member.softDeleteMemberTx": {
		tables: []string{"tenant_member"},
		reason: "会员本人注销（deletedBy 为 0）不做检查：注销是会员本人的权利，不能因为商家后台的数据被拦下，提示里也不能让会员看到后台有" +
			"哪些数据；注销只打删除标记，引用它的记录照样保留，本人在保留期内登录即恢复。后台删除会员照常检查",
	},
	"service/system/attachment.finalizeAttachmentPurgeTx": {
		tables: []string{"sys_attachment"},
		reason: "回收站永久删除附件分两步：申请时已按永久删除做过引用检查（ValidateDeletedDataReferences(..., false)），对象存储删完后再删记录；" +
			"这期间附件一直是已删除状态，强关系引用要求附件有效，不会新增引用；删除队列里这个附件的其他定位记录同时清掉附件编号",
	},
	"service/system/attachment.sAttachment.removeChunkUpload": {
		tables: []string{"sys_attachment_chunk_upload"},
		reason: "分片上传的临时记录：同一事务里先删它的分片（唯一的强关系子表），再删上传记录",
	},
	"service/configcenter.deleteExcessReleasesSQL": {
		tables: []string{"config_release"},
		reason: "按保留数清理发布记录（定时清理和写入发布记录后的修剪共用这条语句）：同一条语句保留命名空间当前的全量、灰度版本和保留记录的" +
			"对比基线，并把仍保留的记录里指向被删记录的基线清成 0",
	},
	"service/flowcenter.maintenanceTx": {
		tables: []string{"flow_instance"},
		reason: "按保留期清理已结束的流程实例：同一事务里先删它们的任务和事件（实例的强关系子表），再删实例",
	},
	"service/jobcenter.Service.cleanupTenantJobData": {
		tables: []string{"job_log_chunk", "job_alert_event", "job_execution", "job_execution_attempt", "job_execution_shard"},
		reason: "按保留期清理任务执行历史：同一条语句连同执行记录的分片、尝试和日志一起删，还有未清理告警事件或未删除子执行" +
			"（parent_execution_id）的执行记录不删，等子记录清理后再删",
	},
	"service/system/identity.deleteIdentitySourceTx": {
		tables: []string{"admin_identity_sync_run", "admin_identity_mapping"},
		reason: "删除没用过的身份源时一并删除：同步记录的明细先删；同步或绑定过数据（含目录授权）的身份源不让删（identitySourceSyncedData），" +
			"角色映射没有被引用。身份源本身照常检查",
	},
	"service/system/identity.sIdentitySource.Save": {
		tables: []string{"admin_identity_mapping"},
		reason: "保存身份源时整体替换角色映射：同一事务里先收回这个身份源的全部目录授权（引用映射的唯一子表），下次同步按新映射重新授予",
	},
	"service/system/identity.cleanupIdentityHistoryTx": {
		tables: []string{"admin_identity_sync_run"},
		reason: "按保留期清理身份同步记录：同一事务里先删它们的明细（唯一的强关系子表）",
	},
}

// tenantResourcesWithoutModuleDelete 是没有模块删除入口的租户资源：键是表名，值是理由。
var tenantResourcesWithoutModuleDelete = map[string]string{
	"agent_configuration": "从属于运行环境（deletedOwnedRelations）：只随运行环境一起删除、一起恢复（relations.SoftDeletePermissionRelationsTx），" +
		"删除运行环境前的引用检查会查引用这些配置的数据",
	"agent_enrollment_ticket": "接入票据不删除：过期、用过或撤销后按状态保留为历史",
	"monitor_alert_incident":  "告警事件只会被确认、解决，不删除",
}

type deleteReferenceSite struct {
	table    string
	function string
	position string
	pos      token.Pos
}

// deleteReferenceCheck 是一次引用检查，或函数登记的豁免（exemption 是登记豁免的函数）。
type deleteReferenceCheck struct {
	table     string
	exemption string
	pos       token.Pos
}

func TestTenantResourceDeletesCheckReferences(t *testing.T) {
	resources := tenantDeletedDataResources()
	protected := relations.ReferenceProtectedTables()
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
	index := scanner.scan(t)
	found := checkDeleteSites(t, protected, index)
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

// checkDeleteSites 检查受保护的表的每处删除之前都做了引用检查或有豁免（同一函数同一张表只报一次），返回找到删除代码的表。
func checkDeleteSites(t *testing.T, protected map[string]bool, index *deleteReferenceIndex) map[string]bool {
	t.Helper()
	strongReferences := map[string]string{}
	for _, relation := range relations.TenantOrphanRelations() {
		if !relation.Historical {
			strongReferences[relation.ParentTable] = relation.ChildTable + "." + relation.ChildColumn
		}
	}
	found, reported, usedExemptions := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, site := range index.sites {
		if !protected[site.table] {
			continue
		}
		found[site.table] = true
		key := site.table + " " + site.function
		exemptions, covered := index.covered(site.function, site.table, site.pos, map[string]bool{})
		for _, name := range exemptions {
			usedExemptions[name] = true
			if deleteReferenceCheckExemptions[name].unreferenced && strongReferences[site.table] != "" && !reported[key] {
				reported[key] = true
				t.Errorf("%s: 豁免 %q 要求没有强关系引用 %s，但现在 %s 引用了它：在删除之前调用 relations.RestrictDeletedDataChildrenTx(ctx, tx, %q, id)，"+
					"再从 deleteReferenceCheckExemptions 里去掉这张表",
					site.position, name, site.table, strongReferences[site.table], site.table)
			}
		}
		if covered || reported[key] {
			continue
		}
		reported[key] = true
		t.Errorf("%s: %s 删除了受保护的表 %s（回收站资源或被强关系引用），之前没有做引用检查。在这个函数的删除事务里、删除之前调用 "+
			"relations.RestrictDeletedDataChildrenTx(ctx, tx, %q, id)（已锁住记录时也可以 relations.ValidateDeletedDataReferences(ctx, tx, %q, id, true)），"+
			"写法见 internal/service/system/org/post.go 的 Delete；确实不需要检查的，在 internal/test/repocheck/delete_reference_check_test.go 的 "+
			"deleteReferenceCheckExemptions 里按函数登记豁免的表并写明理由",
			site.position, site.function, site.table, site.table, site.table)
	}
	for name := range deleteReferenceCheckExemptions {
		if !usedExemptions[name] {
			t.Errorf("豁免 %q 已经用不到（函数已不存在、已改为做引用检查，或不再删除登记的表），从 deleteReferenceCheckExemptions 里去掉", name)
		}
	}
	return found
}

// deleteReferenceIndex 是扫描的结果：删除、引用检查和豁免，以及包内函数的调用位置（用来认调用方做的检查）。
type deleteReferenceIndex struct {
	sites   []deleteReferenceSite
	checks  map[string][]deleteReferenceCheck
	callers map[string][]deleteReferenceCall
	helpers map[string]bool
}

// deleteReferenceCall 是一处对包内函数的调用：调用方和调用位置。
type deleteReferenceCall struct {
	function string
	pos      token.Pos
}

// covered 判断函数里这处删除之前对同一张表做了引用检查或豁免；没有时，未导出的包内函数（拼 SQL、执行删除的辅助函数）
// 看它在包内的每个调用方，调用之前做了就算。返回用到的豁免。
func (index *deleteReferenceIndex) covered(function, table string, pos token.Pos, path map[string]bool) ([]string, bool) {
	if checked, exemptions := checksBefore(index.checks[function], table, pos); checked || len(exemptions) > 0 {
		return exemptions, true
	}
	calls := index.callers[function]
	if !index.helpers[function] || len(calls) == 0 || path[function] || len(path) >= 5 {
		return nil, false
	}
	nested := map[string]bool{function: true}
	for caller := range path {
		nested[caller] = true
	}
	var exemptions []string
	for _, call := range calls {
		used, ok := index.covered(call.function, table, call.pos, nested)
		if !ok {
			return nil, false
		}
		exemptions = append(exemptions, used...)
	}
	return exemptions, true
}

// checksBefore 返回函数里在 pos 之前有没有对 table 做引用检查，以及豁免 table 的豁免。
func checksBefore(checks []deleteReferenceCheck, table string, pos token.Pos) (bool, []string) {
	checked := false
	var exemptions []string
	for _, check := range checks {
		if check.table != table || check.pos >= pos {
			continue
		}
		if check.exemption == "" {
			checked = true
		} else {
			exemptions = append(exemptions, check.exemption)
		}
	}
	return checked, exemptions
}

type deleteReferenceScanner struct {
	internalDir string
	doTables    map[string]string
	daoTables   map[string]string
	fileSet     *token.FileSet
}

// deleteReferenceSkippedDirs 是不扫描的目录：生成的 dao、do、entity 和测试工具。
var deleteReferenceSkippedDirs = map[string]bool{"dao": true, "model": true, "test": true}

func (s *deleteReferenceScanner) scan(t *testing.T) *deleteReferenceIndex {
	t.Helper()
	index := &deleteReferenceIndex{checks: map[string][]deleteReferenceCheck{}, callers: map[string][]deleteReferenceCall{}, helpers: map[string]bool{}}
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
		pkg := filepath.ToSlash(relDir)
		names := fileImportNames(file)
		for _, decl := range file.Decls {
			function, ok := decl.(*ast.FuncDecl)
			if !ok || function.Body == nil {
				continue
			}
			label := pkg + "." + functionLabel(function)
			if function.Recv == nil && !ast.IsExported(function.Name.Name) {
				index.helpers[label] = true
			}
			scan := s.scanFunction(names, function, label)
			index.sites = append(index.sites, scan.sites...)
			index.checks[label] = append(index.checks[label], scan.checks...)
			for _, call := range scan.calls {
				callee := pkg + "." + call.name
				index.callers[callee] = append(index.callers[callee], deleteReferenceCall{function: label, pos: call.pos})
			}
			// 登记了豁免的函数整段都不要求检查：豁免算在函数开头。
			for _, table := range deleteReferenceCheckExemptions[label].tables {
				index.checks[label] = append(index.checks[label], deleteReferenceCheck{table: table, exemption: label, pos: function.Pos()})
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return index
}

func (s *deleteReferenceScanner) position(pos token.Pos) string {
	position := s.fileSet.Position(pos)
	rel, _ := filepath.Rel(s.internalDir, position.Filename)
	return "internal/" + filepath.ToSlash(rel) + ":" + strconv.Itoa(position.Line)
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

// deleteReferenceDeleteSQL 认出 SQL 里的物理删除：DELETE FROM <表>（可带 schema 和引号）。
var deleteReferenceDeleteSQL = regexp.MustCompile(`(?is)\bdelete\s+from\s+(?:only\s+)?(?:"?\w+"?\.)?("?\w+"?)`)

// deleteReferenceSoftDeleteSQL 认出 SQL 里的软删除：UPDATE <表> SET ... deleted_at = NOW()、CURRENT_TIMESTAMP 或参数。
var deleteReferenceSoftDeleteSQL = regexp.MustCompile(`(?is)\bupdate\s+(?:\w+\.)?(\w+)(?:\s+\w+)?\s+set\b[^;]*?\bdeleted_at\s*=\s*(?:now\(\)|current_timestamp|clock_timestamp\(\)|\$\d+|\?)`)

// deleteReferenceChain 是一个查询对应的表（物理删除、软删除都算删除，不区分是否 Unscoped）。
type deleteReferenceChain struct {
	table string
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
	calls     []plainCall
}

// plainCall 是一处不带包名的函数调用（可能是包内函数）。
type plainCall struct {
	name string
	pos  token.Pos
}

func (s *deleteReferenceScanner) scanFunction(names map[string]string, function *ast.FuncDecl, label string) *deleteReferenceFunctionScan {
	scan := &deleteReferenceFunctionScan{
		deleteReferenceScanner: s, names: names, label: label,
		variables: map[string]deleteReferenceChain{}, stamps: map[string]string{},
	}
	ast.Inspect(function.Body, scan.visit)
	return scan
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
			for _, pattern := range []*regexp.Regexp{deleteReferenceSoftDeleteSQL, deleteReferenceDeleteSQL} {
				for _, match := range pattern.FindAllStringSubmatch(value, -1) {
					f.addSite(strings.ToLower(strings.Trim(match[1], `"`)), current.Pos())
				}
			}
		}
	case *ast.CallExpr:
		f.visitCall(current)
	}
	return true
}

func (f *deleteReferenceFunctionScan) visitCall(call *ast.CallExpr) {
	if ident, ok := call.Fun.(*ast.Ident); ok {
		f.calls = append(f.calls, plainCall{name: ident.Name, pos: call.Pos()})
	}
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
		f.addSite(f.chainTable(f.names, selector.X, f.variables).table, call.Pos())
	}
}

func (f *deleteReferenceFunctionScan) addSite(table string, pos token.Pos) {
	if table == "" {
		return
	}
	f.sites = append(f.sites, deleteReferenceSite{table: table, function: f.label, pos: pos, position: f.position(pos)})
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
	for {
		switch current := expr.(type) {
		case *ast.ParenExpr:
			expr = current.X
		case *ast.CallExpr:
			selector, ok := current.Fun.(*ast.SelectorExpr)
			if !ok {
				return deleteReferenceChain{}
			}
			if selector.Sel.Name == "Model" && len(current.Args) > 0 {
				if table := s.modelArgumentTable(names, current.Args[0]); table != "" {
					return deleteReferenceChain{table: table}
				}
			}
			expr = selector.X
		case *ast.SelectorExpr:
			if pkg, ok := current.X.(*ast.Ident); ok && names["dao"] != "" && pkg.Name == names["dao"] {
				return deleteReferenceChain{table: s.daoTables[current.Sel.Name]}
			}
			return deleteReferenceChain{}
		case *ast.Ident:
			chain, ok := variables[current.Name]
			if !ok {
				return deleteReferenceChain{}
			}
			return chain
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
		if activeOnly, ok := call.Args[4].(*ast.Ident); !ok || (activeOnly.Name != "true" && activeOnly.Name != "false") {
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
