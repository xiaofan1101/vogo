package devtool

import (
	"strconv"

	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/consts"
	"vogo/internal/service/devtool/generator"
	"vogo/internal/service/devtool/parser"
)

// InferColumns 根据数据库列信息智能推断字段配置；引用候选列的「引用的表」按 inferGenReference 推断（table 是这张表的表名）。
func InferColumns(table string, columns []parser.Column, genType int) []map[string]interface{} {
	parents := genReferenceParents()
	result := make([]map[string]interface{}, 0, len(columns))
	for i, col := range columns {
		m := inferColumn(col, genType, i+1, genColumnReference(table, col, parents))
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
		oldType, _ := old["sqlType"].(string)
		old["dataType"] = col.Type
		old["sqlType"] = col.SqlType
		old["length"] = col.Length
		old["isAllowNull"] = boolToYesNo(col.IsNullable)
		old["defaultValue"] = col.Default
		old["index"] = col.Index
		old["isPrimary"] = col.IsPrimary
		old["extra"] = col.Extra
		old["goName"] = generator.SnakeToPascal(col.Name)
		old["tsName"] = generator.PascalToCamel(generator.SnakeToPascal(col.Name))
		ref, _ := old["refTable"].(string)
		mode, _ := old["formMode"].(string)
		typed := generator.GenColumn{Name: name, GoType: col.GoType, TsType: col.TsType, SqlType: col.SqlType, DataType: col.Type, Length: col.Length, FormMode: mode}
		source := generator.Controls[mode].Source
		if !typed.AllowsControl(mode, genType) {
			if ref != generator.RefTableNone || col.GoType != "int64" {
				ref = genColumnReference(table, col, parents)
			}
			typed.RefTable = ref
			typed.FormMode = generator.InferControl(typed, genType)
			old["formMode"] = typed.FormMode
			old["props"] = typed.DefaultProps()
			old["dictType"] = ""
			if typed.FormMode == consts.FormModeSelect {
				old["dictType"] = "sys_common_status"
			}
			source = generator.Controls[typed.FormMode].Source
		} else {
			props, _ := old["props"].(map[string]any)
			old["props"] = syncControlProps(typed, oldType, props)
		}
		if source == "attachment" {
			ref = "sys_attachment"
		} else if ref == "" || (!generator.IsReferenceCandidate(typed) && source != "reference") {
			ref = genColumnReference(table, col, parents)
		}
		if source == "json" {
			old["isList"] = false
		}
		typed.SetControlTypes()
		old["goType"], old["tsType"], old["refTable"] = typed.GoType, typed.TsType, ref
		normalizeColumnQuery(old, typed)
		result = append(result, old)
	}
	for _, col := range columns {
		if _, ok := remaining[col.Name]; !ok {
			continue
		}
		m := inferColumn(col, genType, len(result)+1, genColumnReference(table, col, parents))
		result = append(result, m)
	}
	return result
}

// 同一个控件跨存储类型时，保留展示设置。布尔值不能当作整数开关的业务取值。
func syncControlProps(col generator.GenColumn, oldType string, props map[string]any) map[string]any {
	if props == nil {
		return col.DefaultProps()
	}
	before, _, _ := generator.ColumnType(oldType)
	kind, _, scale := col.Storage()
	switch col.FormMode {
	case consts.FormModeInputDecimal:
		props["precision"] = scale
	case consts.FormModeSwitch:
		if (before == "boolean") != (kind == "boolean") {
			delete(props, "checked-value")
			delete(props, "unchecked-value")
			for key, value := range col.DefaultProps() {
				props[key] = value
			}
		}
	case consts.FormModeInputNumber:
		for _, key := range []string{"min", "max"} {
			value, ok := props[key]
			if !ok || before == kind {
				continue
			}
			if kind == "bigint" {
				props[key] = gconv.String(value)
			} else if before == "bigint" {
				if n, err := strconv.ParseInt(gconv.String(value), 10, 32); err == nil {
					props[key] = int(n)
				}
			}
		}
	}
	return props
}

// inferColumn 对单个列进行智能推断
func inferColumn(col parser.Column, genType int, id int, reference string) map[string]interface{} {
	name := col.Name
	goName := generator.SnakeToPascal(name)
	tsName := generator.PascalToCamel(goName)
	typed := generator.GenColumn{Name: name, DataType: col.Type, SqlType: col.SqlType, Length: col.Length, GoType: col.GoType, TsType: col.TsType, RefTable: reference, IsPrimary: col.IsPrimary}
	typed.FormMode = generator.InferControl(typed, genType)
	typed.SetControlTypes()
	if generator.Controls[typed.FormMode].Source == "attachment" {
		reference = "sys_attachment"
	}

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
		"goType":       typed.GoType,
		"tsName":       tsName,
		"tsType":       typed.TsType,
		// 默认配置
		"formMode":     typed.FormMode,
		"props":        typed.DefaultProps(),
		"refTable":     reference,
		"formRole":     consts.FormRoleNone,
		"align":        "left",
		"required":     false,
		"unique":       false,
		"dictType":     "",
		"isEdit":       true,
		"isList":       true,
		"isQuery":      true,
		"isSort":       false,
		"isExport":     true,
		"queryWhere":   generator.DefaultQueryMode(typed),
		"formGridSpan": 1,
	}

	// 如果注释为空（或去掉不允许的字符后为空），使用字段名
	if m["dc"] == "" {
		m["dc"] = name
	}

	if generator.IsManagedColumn(name) || col.IsPrimary {
		m["isEdit"], m["isQuery"] = false, false
		m["isList"], m["isSort"] = name == "id", name == "id"
		m["isExport"] = name == "id" || name == "created_at"
	} else {
		m["required"] = !col.IsNullable && name != "sort"
		switch typed.FormMode {
		case consts.FormModeSelect:
			m["dictType"] = "sys_common_status"
			// 无默认值的必填状态必须有新增入口。
			m["isEdit"] = !col.IsNullable && col.Default == ""
			m["required"] = m["isEdit"]
		case consts.FormModeInputTextarea, consts.FormModeInputEditor, consts.FormModePidTreeSelect:
			m["formGridSpan"] = 2
			m["isList"], m["isExport"] = false, false
		case consts.FormModeJson, consts.FormModeUploadFile, consts.FormModeUploadFiles:
			m["isList"], m["isExport"] = false, false
		case consts.FormModeInputNumber, consts.FormModeInputDecimal:
			m["align"] = "right"
		}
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
