package generator

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"vogo/internal/consts"
)

// 前端按实际用到的控件导入组件，编辑、列表、查询可以独立勾选。
func (data TplData) HasEditor(modes ...string) bool {
	return hasMode(data.EditColumns, modes)
}
func (data TplData) HasCell(modes ...string) bool {
	return hasMode(data.ListColumns, modes)
}
func (data TplData) HasSearch(modes ...string) bool {
	return hasMode(data.QueryColumns, modes)
}
func hasMode(columns []GenColumn, modes []string) bool {
	return slices.ContainsFunc(columns, func(col GenColumn) bool {
		return slices.Contains(modes, col.FormMode)
	})
}

func (data TplData) GridCols() int {
	preset, _ := data.Options["presetStep"].(map[string]any)
	if n, ok := preset["formGridCols"].(float64); ok && n >= 1 && n <= 4 {
		return int(n)
	}
	return 2
}

func (data TplData) HasWebRules() bool {
	return slices.ContainsFunc(data.EditColumns, func(col GenColumn) bool {
		return col.WebRule() != ""
	})
}

func (col GenColumn) WebRule() string {
	if col.FormMode == consts.FormModeJson {
		return "json"
	}
	return col.Role()
}

func (data TplData) HasDictCell() bool {
	return slices.ContainsFunc(data.ListColumns, func(col GenColumn) bool {
		return col.DictType != "" && !(col.Name == "status" && data.HasStatus)
	})
}

func (col GenColumn) ReferenceCell() bool {
	source := Controls[col.FormMode].Source
	return source == "reference" || source == "tree"
}

func (col GenColumn) WebPlaceholder(data TplData) string {
	if text, _ := col.Props["placeholder"].(string); text != "" {
		return "$t('" + data.ModulePath + "." + webPlaceholderPath(data, col) + "')"
	}
	rule := "required"
	if Controls[col.FormMode].Source != "" && col.FormMode != consts.FormModeJson {
		rule = "selectRequired"
	}
	return "$t('ui.formRules." + rule + "', [$t('" + webFieldKey(data, col) + "')])"
}

// 整数用 :min/:max，bigint 和 numeric 用字符串属性，避免编译为 JS 数字丢失精度。
// 进入模板前已经由 InvalidProp 逐项校验为数字，不插入任意用户文本。
func (col GenColumn) NumberBounds() string {
	var b strings.Builder
	if col.Name == "sort" {
		if col.Props["min"] == nil {
			b.WriteString(` :min="0"`)
		}
		if kind, _, _ := col.Storage(); kind == "smallint" && col.Props["max"] == nil {
			b.WriteString(` :max="32767"`)
		}
	}
	for _, key := range []string{"min", "max"} {
		switch n := col.Props[key].(type) {
		case string:
			fmt.Fprintf(&b, " %s=\"%s\"", key, n)
		case float64:
			fmt.Fprintf(&b, " :%s=\"%s\"", key, strconv.FormatFloat(n, 'f', -1, 64))
		case int:
			fmt.Fprintf(&b, " :%s=\"%d\"", key, n)
		}
	}
	return b.String()
}

func (col GenColumn) WebAlign() string {
	switch col.Align {
	case "left", "center", "right":
		return col.Align
	}
	if col.FormMode == consts.FormModeInputNumber || col.FormMode == consts.FormModeInputDecimal {
		return "right"
	}
	return ""
}

func (col GenColumn) WebFixed(index int) string {
	if fixed, _ := col.Props["fixed"].(string); fixed == "left" || fixed == "right" {
		return fixed
	}
	if index == 0 {
		return "left"
	}
	return ""
}

func (col GenColumn) WebType() string {
	if col.GoType == "int64" {
		return "string"
	}
	return col.TsType
}

func (col GenColumn) UploadKind() string {
	if col.FormMode == consts.FormModeUploadImage || col.FormMode == consts.FormModeUploadImages {
		return "image"
	}
	return "file"
}
