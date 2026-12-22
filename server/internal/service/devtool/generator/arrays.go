package generator

import (
	"fmt"
	"slices"
)

func (col GenColumn) IsAttachment() bool { return Controls[col.FormMode].Source == "attachment" }

func (col GenColumn) ArrayLimit() int {
	if !col.IsAttachment() {
		return maxQueryListValues
	}
	switch n := col.Props["limit"].(type) {
	case float64:
		return int(n)
	case int:
		return n
	}
	return col.DefaultProps()["limit"].(int)
}

func (col GenColumn) DetailURLSuffix() string {
	if col.IsArray() {
		return "Urls"
	}
	return "Url"
}

func (data TplData) HasEditArray() bool {
	return slices.ContainsFunc(data.EditColumns, GenColumn.IsArray)
}

func (data TplData) HasListAttachment() bool {
	return slices.ContainsFunc(data.ItemColumns, GenColumn.IsAttachment)
}

func (data TplData) HasEditAttachment() bool {
	return slices.ContainsFunc(data.EditColumns, GenColumn.IsAttachment)
}

// 普通引用控件也可能选择 sys_attachment，保存时与上传控件执行相同的附件权限检查。
func (data TplData) HasAttachmentReference() bool {
	return slices.ContainsFunc(data.References, func(ref Reference) bool { return ref.Edit && ref.Parent == "sys_attachment" })
}

func (data TplData) ArrayLimitKey(col GenColumn) string {
	return fieldTextKey(data, col, "array_limit")
}

func (data TplData) RequiredKey(col GenColumn) string { return requiredRule(data, col).key }

func arrayLimitRule(data TplData, col GenColumn) fieldRule {
	n := col.ArrayLimit()
	return fieldRule{
		rule: fmt.Sprintf("max-length:%d", n), key: data.ArrayLimitKey(col),
		zh: fmt.Sprintf("%s最多填写%d个值", chineseLabel(col), n),
		en: fmt.Sprintf("%s can contain at most %d values.", englishLabel(col), n),
	}
}
