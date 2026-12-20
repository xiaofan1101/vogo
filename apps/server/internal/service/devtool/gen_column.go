package devtool

import (
	"strings"

	"vogo/internal/consts"
	"vogo/internal/service/devtool/generator"
	"vogo/internal/service/devtool/parser"
)

// InferColumns 根据数据库列信息智能推断字段配置；引用候选列的「引用的表」按 inferGenReference 推断（table 是这张表的表名）。
func InferColumns(table string, columns []parser.Column, genType int) []map[string]interface{} {
	parents := genReferenceParents()
	result := make([]map[string]interface{}, 0, len(columns))
	for i, col := range columns {
		m := inferColumn(col, genType, i+1)
		m["refTable"] = genColumnReference(table, col, parents)
		result = append(result, m)
	}
	return result
}

// SyncColumns 同步表字段：保留用户配置，更新数据库元数据。「引用的表」随类型和列名变化：不再是引用候选列时清空，
// 是候选列但还没指定时按推断补上，已指定的保留。
func SyncColumns(table string, existing []map[string]interface{}, columns []parser.Column, genType int) []map[string]interface{} {
	parents := genReferenceParents()
	// 存量列按配置顺序保留，新增列按数据库顺序追加。重置才按表结构重新排列全部列。
	remaining := make(map[string]parser.Column, len(columns))
	for _, col := range columns {
		remaining[col.Name] = col
	}
	result := make([]map[string]interface{}, 0, len(columns))
	for _, old := range existing {
		name, _ := old["name"].(string)
		col, ok := remaining[name]
		if !ok {
			continue
		}
		delete(remaining, name)
		old["id"] = len(result) + 1
		if generator.IsManagedColumn(name) {
			old["isEdit"] = false
		}
		old["dataType"] = col.Type
		old["sqlType"] = col.SqlType
		old["length"] = col.Length
		old["isAllowNull"] = boolToYesNo(col.IsNullable)
		old["defaultValue"] = col.Default
		old["index"] = col.Index
		old["isPrimary"] = col.IsPrimary
		old["extra"] = col.Extra
		old["goType"] = col.GoType
		old["tsType"] = col.TsType
		old["goName"] = generator.SnakeToPascal(col.Name)
		old["tsName"] = generator.PascalToCamel(generator.SnakeToPascal(col.Name))
		refTable, _ := old["refTable"].(string)
		if refTable == "" || !generator.IsReferenceCandidate(generator.GenColumn{Name: col.Name, GoType: col.GoType}) {
			old["refTable"] = genColumnReference(table, col, parents)
		}
		normalizeColumnQuery(old, generator.GenColumn{GoType: col.GoType, DataType: col.Type})
		result = append(result, old)
	}
	for _, col := range columns {
		if _, ok := remaining[col.Name]; !ok {
			continue
		}
		m := inferColumn(col, genType, len(result)+1)
		m["refTable"] = genColumnReference(table, col, parents)
		result = append(result, m)
	}
	return result
}

// inferColumn 对单个列进行智能推断
func inferColumn(col parser.Column, genType int, id int) map[string]interface{} {
	name := col.Name
	goName := generator.SnakeToPascal(name)
	tsName := generator.PascalToCamel(goName)
	nameLower := strings.ToLower(name)

	// 基础字段
	m := map[string]interface{}{
		"id":           id,
		"name":         name,
		"dc":           sanitizeGenDisplayText(col.Comment),
		"dataType":     col.Type,
		"sqlType":      col.SqlType,
		"length":       col.Length,
		"isAllowNull":  boolToYesNo(col.IsNullable),
		"defaultValue": col.Default,
		"index":        col.Index,
		"isPrimary":    col.IsPrimary,
		"extra":        col.Extra,
		"goName":       goName,
		"goType":       col.GoType,
		"tsName":       tsName,
		"tsType":       col.TsType,
		// 默认配置
		"formMode":     consts.FormModeInput,
		"formRole":     consts.FormRoleNone,
		"align":        "left",
		"required":     false,
		"unique":       false,
		"dictType":     0,
		"isEdit":       true,
		"isList":       true,
		"isQuery":      true,
		"isSort":       false,
		"isExport":     true,
		"queryWhere":   consts.WhereModeLikeAll,
		"formGridSpan": 1,
	}

	// 如果注释为空（或去掉不允许的字符后为空），使用字段名
	if m["dc"] == "" {
		m["dc"] = name
	}

	// 按优先级匹配推断规则（首个匹配生效）
	switch {
	// 规则1: 主键或 id 字段（tenant_id 也在主键里，按规则2处理）
	case name == "id" || (col.IsPrimary && name != "tenant_id"):
		m["formMode"] = consts.FormModeInputNumber
		m["isEdit"] = false
		m["isList"] = true
		m["isSort"] = true
		m["isQuery"] = false
		m["isExport"] = true
		m["formGridSpan"] = 1

	// 规则2: 租户ID
	case name == "tenant_id":
		m["formMode"] = consts.FormModeInput
		m["isEdit"] = false
		m["isList"] = false
		m["isQuery"] = false
		m["isSort"] = false
		m["isExport"] = false

	// 规则3: 创建时间。列表按创建时间区间查询一律走「更多筛选」的 createdFrom/createdTo（生成的接口总带这两个参数），
	// 不进搜索栏。
	case name == "created_at":
		m["formMode"] = consts.FormModeTimeRange
		m["isEdit"] = false
		m["isList"] = false
		m["isQuery"] = false
		m["queryWhere"] = consts.WhereModeBetween
		m["isExport"] = true

	// 规则4: 更新时间
	case name == "updated_at":
		m["formMode"] = consts.FormModeTime
		m["isEdit"] = false
		m["isList"] = false
		m["isQuery"] = false
		m["isExport"] = false

	// 规则5: 删除时间
	case name == "deleted_at":
		m["formMode"] = consts.FormModeTime
		m["isEdit"] = false
		m["isList"] = false
		m["isQuery"] = false
		m["isExport"] = false

	// 规则6: 操作人字段
	case name == "created_by" || name == "updated_by" || name == "deleted_by" || name == "delete_batch_id":
		m["formMode"] = consts.FormModeInputNumber
		m["isEdit"] = false
		m["isList"] = false
		m["isQuery"] = false
		m["isExport"] = false

	// 规则7: 排序字段
	case name == "sort":
		m["formMode"] = consts.FormModeInputNumber
		m["isEdit"] = true
		m["isList"] = true
		m["isSort"] = false
		m["isExport"] = true

	// 规则8: 备注字段
	case name == "remark":
		m["formMode"] = consts.FormModeInputTextarea
		m["isEdit"] = true
		m["isList"] = false
		m["isExport"] = false
		m["formGridSpan"] = 2

	// 规则9: 状态字段（整数类型）
	case strings.Contains(nameLower, "status") && isIntType(col.GoType):
		m["formMode"] = consts.FormModeSelect
		m["dictType"] = "sys_common_status"
		m["isEdit"] = false
		m["isList"] = true
		m["isQuery"] = true
		m["queryWhere"] = consts.WhereModeEq
		m["isExport"] = true

	// 规则10: 图片字段
	case containsAny(nameLower, "image", "avatar", "logo"):
		m["formMode"] = consts.FormModeUploadImage
		m["isEdit"] = true
		m["isList"] = true
		m["isExport"] = true

	// 规则11: 文件字段
	case containsAny(nameLower, "file", "attach"):
		m["formMode"] = consts.FormModeUploadFile
		m["isEdit"] = true
		m["isList"] = false
		m["isExport"] = false

	// 规则12: 内容字段
	case containsAny(nameLower, "content", "body"):
		m["formMode"] = consts.FormModeInputEditor
		m["isEdit"] = true
		m["isList"] = false
		m["isExport"] = false
		m["formGridSpan"] = 2

	// 规则13: 父级ID字段
	case containsAny(nameLower, "pid", "parent_id"):
		if genType == consts.GenTypeTree {
			m["formMode"] = consts.FormModePidTreeSelect
		} else {
			m["formMode"] = consts.FormModeInputNumber
		}
		m["isEdit"] = true
		m["isList"] = false
		m["isExport"] = false
		m["formGridSpan"] = 2

	// 规则14: 布尔类型
	case col.GoType == "bool":
		m["formMode"] = consts.FormModeSwitch
		m["isEdit"] = true
		m["isList"] = true
		m["isExport"] = true

	// 规则15: 时间类型
	case col.GoType == "*gtime.Time":
		m["formMode"] = consts.FormModeTime
		m["isEdit"] = false
		m["isList"] = true
		m["isQuery"] = false
		m["queryWhere"] = consts.WhereModeBetween
		m["isExport"] = true

	// 规则16: 数字类型
	case col.GoType == "int64" || col.GoType == "int" || col.GoType == "float64":
		m["formMode"] = consts.FormModeInputNumber
		m["isEdit"] = true
		m["isList"] = true
		m["isExport"] = true

	// 规则17: 长文本字符串
	case col.GoType == "string" && col.Length > 500:
		m["formMode"] = consts.FormModeInputTextarea
		m["isEdit"] = true
		m["isList"] = false
		m["isExport"] = false
		m["formGridSpan"] = 2

	// 规则18: 默认（短字符串）
	default:
		m["formMode"] = consts.FormModeInput
		m["isEdit"] = true
		m["isList"] = true
		m["isQuery"] = true
		m["queryWhere"] = consts.WhereModeLikeAll
		m["isExport"] = true
	}

	// 上面的规则按列名选查询方式，没有看类型（例如数字列也落到默认的「包含」）：查询方式不适用于这一列的类型时改用
	// 这类列的默认方式，不能查询的列（JSON 等）不勾选查询；保存和生成时按同一张表校验（validateGenQueryModes）。
	typed := generator.GenColumn{
		Name: name, GoType: col.GoType, DataType: col.Type,
		IsPrimary: col.IsPrimary, FormMode: m["formMode"].(string),
	}
	m["width"] = generator.ListColumnWidth(typed)
	normalizeColumnQuery(m, typed)
	return m
}

func normalizeColumnQuery(m map[string]any, typed generator.GenColumn) {
	mode, _ := m["queryWhere"].(string)
	// 已保存列缺省的查询方式是等值，新列由 inferColumn 单独赋初值。
	typed.QueryWhere = mode
	mode = generator.QueryModeOf(typed)
	if generator.QueryModeSupported(typed, mode) {
		m["queryWhere"] = mode
	} else {
		m["queryWhere"] = generator.DefaultQueryMode(typed)
		if m["queryWhere"] == "" {
			m["isQuery"] = false
		}
	}
}

// boolToYesNo 将布尔值转换为 "YES"/"NO"
func boolToYesNo(b bool) string {
	if b {
		return "YES"
	}
	return "NO"
}

// isIntType 判断 Go 类型是否为整数类型
func isIntType(goType string) bool {
	switch goType {
	case "int", "int64", "int32", "int16", "int8":
		return true
	}
	return false
}

// containsAny 检查字符串是否包含任意一个子串
func containsAny(s string, substrs ...string) bool {
	for _, sub := range substrs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}
