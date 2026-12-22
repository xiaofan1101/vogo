package devtool

import (
	"regexp"

	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/consts"
	"vogo/internal/library/i18n"
	"vogo/internal/service/devtool/generator"
	"vogo/internal/service/devtool/parser"
)

// 索引名只取真实表元数据。普通组合唯一、表达式、只覆盖部分活动记录的索引不能保证该字段唯一。
func bindUniqueIndexes(data *generator.TplData, columns []parser.Column) error {
	indexes := make(map[string][]string, len(columns))
	for _, col := range columns {
		indexes[col.Name] = col.UniqueIndexes
	}
	data.UniqueIndexes = make(map[string]string)
	for _, col := range data.AllColumns {
		if !col.Unique {
			continue
		}
		if len(indexes[col.Name]) == 0 {
			return newGenParamError("devtool.unique_index_required", i18n.Params{"name": col.Name})
		}
		for _, index := range indexes[col.Name] {
			data.UniqueIndexes[index] = data.UniqueKey(col)
		}
	}
	return nil
}

var genDictCode = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

// 保存、预览和执行生成共用这个入口。只在按真实列重建物理类型之后检查控件。
func prepareGenColumns(table string, genType int, options *gjson.Json, configured []generator.GenColumn, actual []parser.Column) ([]generator.GenColumn, error) {
	columns, err := reconcileGenColumns(configured, actual)
	if err != nil {
		return nil, err
	}
	if genType != consts.GenTypeCrud && genType != consts.GenTypeTree {
		return nil, newGenParamError("devtool.options_incomplete")
	}
	grid := options.Get("presetStep.formGridCols").Int()
	pid, title := options.Get("tree.pidColumn").String(), options.Get("tree.titleColumn").String()
	hasPID, hasTitle := false, false
	for index := range columns {
		col := &columns[index]
		if generator.IsManagedColumn(col.Name) && col.FormMode == "" {
			col.FormMode = generator.InferControl(*col, genType)
		}
		invalid := func(field string) error {
			return newGenParamError("devtool.control_invalid", i18n.Params{"name": col.Name, "field": field})
		}
		if !col.AllowsControl(col.FormMode, genType) {
			return nil, invalid("formMode")
		}
		col.SetControlTypes()
		if col.FormRole == "" {
			col.FormRole = consts.FormRoleNone
		}
		if _, ok := consts.FormRoleMap[col.FormRole]; !ok || !col.AllowsRole() {
			return nil, invalid("formRole")
		}
		if col.FormGridSpan == 0 {
			col.FormGridSpan = 1
		}
		if col.FormGridSpan < 1 || col.FormGridSpan > grid {
			return nil, invalid("formGridSpan")
		}
		if field := col.InvalidProp(); field != "" {
			return nil, invalid(field)
		}
		if text, ok := col.Props["placeholder"].(string); ok && validateGenDisplayText("devtool.label_column_comment", text) != nil {
			return nil, invalid("placeholder")
		}
		if col.Props == nil {
			col.Props = map[string]any{}
		}
		for key, value := range col.DefaultProps() {
			if _, ok := col.Props[key]; !ok {
				col.Props[key] = value
			}
		}
		spec := generator.Controls[col.FormMode]
		if spec.Source == "dict" {
			if !genDictCode.MatchString(col.DictType) {
				return nil, invalid("dictType")
			}
		} else if col.DictType != "" {
			return nil, invalid("dictType")
		}
		switch spec.Source {
		case "attachment":
			if col.RefTable != "" && col.RefTable != "sys_attachment" {
				return nil, invalid("refTable")
			}
			col.RefTable = "sys_attachment"
		case "reference", "tree":
			if col.RefTable == "" || col.RefTable == generator.RefTableNone {
				return nil, invalid("refTable")
			}
			if spec.Source == "tree" && !isTreeParent(col.RefTable) && !(col.RefTable == table && genType == consts.GenTypeTree) {
				return nil, invalid("refTable")
			}
		case "parent":
			if col.Name != pid || (col.RefTable != "" && col.RefTable != table) {
				return nil, invalid("refTable")
			}
			col.RefTable = table
			hasPID = true
		case "json":
			if col.IsList {
				return nil, invalid("isList")
			}
		}
		kind, _, _ := col.Storage()
		if col.Name == title && !generator.IsManagedColumn(title) && (kind == "varchar" || kind == "text") {
			hasTitle = true
		}
	}
	if genType == consts.GenTypeTree && (!hasPID || !hasTitle) {
		return nil, newGenParamError("devtool.options_tree_incomplete")
	}
	columns, err = resolveGenReferences(table, columns, actual)
	if err != nil {
		return nil, err
	}
	for _, col := range columns {
		if col.FormMode == consts.FormModeInputNumber && col.RefTable != "" && col.RefTable != generator.RefTableNone {
			return nil, newGenParamError("devtool.control_invalid", i18n.Params{"name": col.Name, "field": "refTable"})
		}
	}
	// 插入时没有写入来源的业务列必须允许 NULL 或具有数据库默认值。也检查未提交的列。
	written := make(map[string]bool, len(columns))
	for _, col := range columns {
		written[col.Name] = col.IsEdit
	}
	for _, col := range actual {
		if !generator.IsManagedColumn(col.Name) && !col.IsNullable && col.Default == "" && !written[col.Name] {
			return nil, newGenParamError("devtool.control_invalid", i18n.Params{"name": col.Name, "field": "isEdit"})
		}
	}
	return columns, nil
}

// 接口未指定列配置时，从实际表结构推断树的父级和名称。
func initializeGenLayout(genType int, options *gjson.Json, columns []generator.GenColumn) error {
	grid := options.Get("presetStep.formGridCols").Int()
	pid, title := options.Get("tree.pidColumn").String(), options.Get("tree.titleColumn").String()
	for i := range columns {
		col := &columns[i]
		col.FormGridSpan = min(col.FormGridSpan, grid)
		if genType != consts.GenTypeTree || generator.IsManagedColumn(col.Name) {
			continue
		}
		if col.FormMode == consts.FormModePidTreeSelect {
			if pid == "" {
				pid = col.Name
			}
			if col.Name != pid {
				col.FormMode = consts.FormModeReference
			}
		}
		kind, _, _ := col.Storage()
		if title == "" && (kind == "varchar" || kind == "text") {
			title = col.Name
		}
	}
	if genType != consts.GenTypeTree {
		return nil
	}
	if err := options.Set("tree.pidColumn", pid); err != nil {
		return err
	}
	return options.Set("tree.titleColumn", title)
}
