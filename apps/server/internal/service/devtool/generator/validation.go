package generator

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"vogo/internal/consts"
	"vogo/internal/library/genfield"
)

func (col GenColumn) AllowsRole() bool {
	if col.FormRole == "" || col.FormRole == consts.FormRoleNone {
		return true
	}
	if !col.IsEdit || col.Name == "sort" {
		return false
	}
	switch col.FormMode {
	case consts.FormModeInput:
		return true
	case consts.FormModeInputNumber:
		return col.FormRole == consts.FormRoleNum || col.FormRole == consts.FormRoleAmount
	case consts.FormModeInputDecimal:
		return col.FormRole == consts.FormRoleAmount
	}
	return false
}

func (col GenColumn) Role() string {
	if col.FormMode == consts.FormModeColor {
		return "color"
	}
	if col.FormRole == consts.FormRoleNone {
		return ""
	}
	return col.FormRole
}

func (data TplData) UniqueKey(col GenColumn) string { return fieldTextKey(data, col, "unique") }

func (data TplData) InvalidKey(col GenColumn) string { return fieldTextKey(data, col, "invalid") }

func invalidRule(data TplData, col GenColumn) fieldRule {
	return fieldRule{key: data.InvalidKey(col), zh: chineseLabel(col) + "格式或取值不正确", en: englishLabel(col) + " has an invalid value."}
}

func roleRule(data TplData, col GenColumn) fieldRule {
	rule := invalidRule(data, col)
	if col.FormMode == consts.FormModeJson {
		rule.rule = genfield.JSONRule
	} else if role := col.Role(); role != "" {
		if role == consts.FormRoleIp {
			rule.rule = "ip"
		} else if pattern := genfield.Pattern(role); pattern != "" {
			rule.rule = "regex:" + strings.ReplaceAll(pattern, `\`, `\\`)
		}
	}
	return rule
}

func (col GenColumn) Decimal() bool { return col.FormMode == consts.FormModeInputDecimal }

func (col GenColumn) TimestampWithoutZone() bool {
	kind, _, _ := col.Storage()
	return kind == "timestamp"
}

func (col GenColumn) Precision() int { _, n, _ := col.Storage(); return n }

func (col GenColumn) Scale() int { _, _, s := col.Storage(); return s }

func (col GenColumn) RichText() bool { return col.FormMode == consts.FormModeInputEditor }

func (col GenColumn) NeedsValidation() bool {
	return col.FormMode == consts.FormModeJson || col.RichText() || col.Role() != "" || col.Decimal() || col.FormMode == consts.FormModeRate || (col.FormMode == consts.FormModeSwitch && col.GoType == "int") || col.HasBounds()
}

func (col GenColumn) HasBounds() bool {
	return col.Name != "sort" && (col.Props["min"] != nil || col.Props["max"] != nil)
}

func (col GenColumn) Bound(key string) string {
	if col.Props[key] == nil {
		return ""
	}
	if v, ok := col.Props[key].(float64); ok {
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return fmt.Sprint(col.Props[key])
}

func (data TplData) HasListEditor() bool {
	return slices.ContainsFunc(data.ItemColumns, GenColumn.RichText)
}

func (data TplData) HasFieldChecks() bool {
	return data.HasListEditor() || len(data.UniqueIndexes) > 0 || slices.ContainsFunc(data.QueryColumns, GenColumn.Decimal) || slices.ContainsFunc(data.EditColumns, func(col GenColumn) bool {
		return col.NullablePointer() || col.FormMode == consts.FormModeJson || col.RichText() || col.Role() != "" || col.Decimal() || col.HasBounds()
	})
}

func (data TplData) EditTime() bool { return usesGoType("gtime.Time", data.EditColumns) }

// 可空整数要区分未填写、显式 0 和有效值，查询条件仍沿用自己的参数类型。
func (col GenColumn) OptionalInteger() bool {
	return col.FormMode == consts.FormModeInputNumber && col.IsAllowNull == "YES" && !col.Required && col.Name != "sort" && !IsManagedColumn(col.Name)
}

func (col GenColumn) ValueType() string {
	if col.OptionalInteger() {
		return "*" + col.GoType
	}
	return col.GoType
}

func (col GenColumn) NullablePointer() bool {
	return col.IsAllowNull == "YES" && !col.Required && (col.OptionalInteger() || col.GoType == "*gtime.Time" || col.GoType == "*gjson.Json")
}

func (data TplData) HasNullableEdit() bool {
	return slices.ContainsFunc(data.EditColumns, GenColumn.NullablePointer)
}

func (col GenColumn) ResponseType() string {
	if col.GoType == "*gtime.Time" {
		return "string"
	}
	return col.ValueType()
}

func (col GenColumn) OutputValue(object string) string {
	expr := object + "." + col.GoName
	if col.GoType == "*gtime.Time" {
		kind, _, _ := col.Storage()
		return fmt.Sprintf("genfield.Time(%s, %t)", expr, kind == "date")
	}
	return expr
}
