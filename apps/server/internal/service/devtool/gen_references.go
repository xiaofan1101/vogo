package devtool

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/i18n"
	"vogo/internal/library/recyclecatalog"
	"vogo/internal/library/relations"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/service/devtool/generator"
	"vogo/internal/service/devtool/parser"
)

// 生成的模块的表里引用别的表 ID 的列（bigint，名字以 _id 结尾或是 pid，见 generator.IsReferenceCandidate）由生成的 service
// 登记到 relations，跨租户恢复、删除前的引用检查和孤儿巡检都按这份登记。列配置的 refTable 是它引用的父表，或
// generator.RefTableNone（不是引用）。导入表、同步字段时按 inferGenReference 推断默认值；保存配置和生成前，没指定的列再推断
// 一次，推断不出的、父表不允许的、与已有登记不同的都拒绝（resolveGenReferences）。

// genReferenceParents 是生成的模块可以引用的父表（本表另算）：回收站登记的租户资源表（手写模块的和已编进程序的生成模块的），
// 不含平台专用的资源。这些表的记录删除后进回收站，永久删除前按引用检查（relations.ValidateDeletedDataReferences），被引用的
// 父记录不会被删掉。日志、会话、验证码、队列这类表由定时任务按保留期直接清理，不做引用检查，引用它们的记录会变成孤儿，
// 跨租户恢复时找不到父记录而失败；平台表（public schema）不在租户备份里，恢复时同样找不到，都不能选。
func genReferenceParents() map[string]bool {
	parents := map[string]bool{}
	for _, resource := range recyclecatalog.DeletedDataResources {
		if resource.NoTenant || resource.Platform || !tenancy.IsTenantScopedTable(resource.Table) {
			continue
		}
		parents[resource.Table] = true
	}
	return parents
}

// inferGenReference 按已有登记和命名约定推断一列引用的父表，推断不出时返回空串。依次看：
//  1. 这张表这一列已有登记（手写模块的表，或重新生成的模块）：沿用，不能改；
//  2. pid、parent_id：本表（树形的父级）；
//  3. <名字>_id 且有名为 <名字> 的可引用表（如 admin_user_id → admin_user），或与本表同前缀的 <前缀>_<名字>（从长到短，
//     如 shop_order_item 的 order_id → shop_order，tenant_member_checkin 的 level_id → tenant_member_level）；
//  4. 别的表的同名列已登记、父表都是同一张可引用的表（如 dept_id → admin_dept、user_id → admin_user）；父表不止一张
//     （如 menu_id 有 admin_menu、tenant_member_menu）时不猜。
//
// 同前缀的表排在同名列登记之前：同一模块里的 category_id 更可能指本模块的分类表，而不是已有登记里的 CMS 分类。
func inferGenReference(table, column string, parents map[string]bool) string {
	if parent, ok := relations.TenantRestoreReferenceColumns[table][column]; ok {
		return parent
	}
	if column == "pid" || column == "parent_id" {
		return table
	}
	allowed := func(candidate string) bool { return candidate == table || parents[candidate] }
	name := strings.TrimSuffix(column, "_id")
	if allowed(name) {
		return name
	}
	segments := strings.Split(table, "_")
	for end := len(segments) - 1; end > 0; end-- {
		if candidate := strings.Join(segments[:end], "_") + "_" + name; allowed(candidate) {
			return candidate
		}
	}
	inferred := ""
	for _, refs := range relations.TenantRestoreReferenceColumns {
		parent, ok := refs[column]
		if !ok || !allowed(parent) {
			continue
		}
		if inferred != "" && inferred != parent {
			return ""
		}
		inferred = parent
	}
	return inferred
}

// genColumnReference 返回推断时用的引用列默认值：不是引用候选列时为空串。
func genColumnReference(table string, col parser.Column, parents map[string]bool) string {
	if !generator.IsReferenceCandidate(generator.GenColumn{Name: col.Name, GoType: col.GoType}) {
		return ""
	}
	return inferGenReference(table, col.Name, parents)
}

// resolveGenReferences 确定每个引用候选列引用的父表，返回补好 refTable 的新字段列表（不改传入的列表）：没指定的按
// inferGenReference 推断；推断不出的列一次全部报出。指定的父表要与这一列已有的登记相同（有登记时），否则要是本表或
// genReferenceParents 里的表。actual 是真实表结构（生成时传入，保存配置时为 nil）：表里的引用候选列不在字段配置里时
// 也报出，要先同步字段，否则生成的模块不会登记它。
func resolveGenReferences(table string, columns []generator.GenColumn, actual []parser.Column) ([]generator.GenColumn, error) {
	parents := genReferenceParents()
	resolved := make([]generator.GenColumn, 0, len(columns))
	configured := make(map[string]bool, len(columns))
	var unresolved []string
	for _, col := range columns {
		configured[col.Name] = true
		if !generator.IsReferenceCandidate(col) {
			resolved = append(resolved, col)
			continue
		}
		if col.RefTable == "" {
			col.RefTable = inferGenReference(table, col.Name, parents)
		}
		if err := validateGenReference(table, col, parents); err != nil {
			return nil, err
		}
		if col.RefTable == "" {
			unresolved = append(unresolved, col.Name)
		}
		resolved = append(resolved, col)
	}
	for _, col := range actual {
		if !configured[col.Name] && generator.IsReferenceCandidate(generator.GenColumn{Name: col.Name, GoType: col.GoType}) {
			unresolved = append(unresolved, col.Name)
		}
	}
	if len(unresolved) > 0 {
		return nil, newGenParamError("devtool.reference_unresolved", i18n.Params{"columns": strings.Join(unresolved, ", ")})
	}
	return resolved, nil
}

// validateGenReference 检查一个引用候选列指定的父表；没指定时不报错，由调用方汇总。
func validateGenReference(table string, col generator.GenColumn, parents map[string]bool) error {
	if registered, ok := relations.TenantRestoreReferenceColumns[table][col.Name]; ok {
		if col.RefTable != "" && col.RefTable != registered {
			return newGenParamError("devtool.reference_conflict", i18n.Params{"name": col.Name, "registered": registered})
		}
		return nil
	}
	if col.RefTable == "" || col.RefTable == generator.RefTableNone || col.RefTable == table || parents[col.RefTable] {
		return nil
	}
	return newGenParamError("devtool.reference_table_invalid", i18n.Params{"name": col.Name, "table": col.RefTable})
}

// withGenReferenceTables 把确定的 refTable 写回提交的字段配置 JSON：只改引用候选列的 refTable，其余内容按原样保留
// （字段配置里还有 id、index 等 GenColumn 没有的键）。columns 与 raw 里的字段一一对应、顺序相同。
func withGenReferenceTables(raw string, columns []generator.GenColumn) (string, error) {
	var items []map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &items); err != nil || len(items) != len(columns) {
		return "", newGenParamError("devtool.columns_not_array")
	}
	updated := make([]map[string]json.RawMessage, 0, len(items))
	for index, item := range items {
		if !generator.IsReferenceCandidate(columns[index]) {
			updated = append(updated, item)
			continue
		}
		refTable, err := json.Marshal(columns[index].RefTable)
		if err != nil {
			return "", err
		}
		copied := make(map[string]json.RawMessage, len(item)+1)
		for key, value := range item {
			copied[key] = value
		}
		copied["refTable"] = refTable
		updated = append(updated, copied)
	}
	result, err := json.Marshal(updated)
	if err != nil {
		return "", err
	}
	return string(result), nil
}

// genReferenceTableOptions 是字段配置「引用的表」的选项：genReferenceParents 里在数据库 shared schema 中存在的表，
// 按表名排序，标签带表注释。本表和「不是引用」由页面加上。
func genReferenceTableOptions(ctx context.Context) ([]model.GenSelectOption, error) {
	type tableRow struct {
		TableName    string `json:"table_name"`
		TableComment string `json:"table_comment"`
	}
	var tables []tableRow
	err := g.DB().Ctx(ctx).Raw(`
		SELECT c.relname AS table_name, COALESCE(obj_description(c.oid, 'pg_class'), '') AS table_comment
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = ? AND c.relkind IN ('r', 'p')`, genTenantSchema).Scan(&tables)
	if err != nil {
		return nil, err
	}
	parents := genReferenceParents()
	options := make([]model.GenSelectOption, 0, len(parents))
	for _, table := range tables {
		if !parents[table.TableName] {
			continue
		}
		label := table.TableName
		if comment := sanitizeGenDisplayText(table.TableComment); comment != "" {
			label = fmt.Sprintf("%s (%s)", table.TableName, comment)
		}
		options = append(options, model.GenSelectOption{Value: table.TableName, Label: label})
	}
	sort.Slice(options, func(i, j int) bool { return options[i].Value.(string) < options[j].Value.(string) })
	return options, nil
}
