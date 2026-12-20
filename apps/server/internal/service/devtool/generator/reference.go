package generator

import "strings"

// RefTableNone 是列配置「引用的表」里的「不是引用」：列名像引用列，但不引用别的表的 ID，生成的模块不登记它。
// 「-」不是合法的表名，不会和表名混淆。
const RefTableNone = "-"

// IsReferenceCandidate 匹配 bigint 的命名约定、显式引用和附件控件（含 jsonb 多值引用）。系统列不登记。
func IsReferenceCandidate(col GenColumn) bool {
	if IsManagedColumn(col.Name) {
		return false
	}
	source := Controls[col.FormMode].Source
	if col.IsArray() {
		return source == "reference" || source == "attachment"
	}
	if col.GoType != "int64" {
		return false
	}
	return col.Name == "pid" || strings.HasSuffix(col.Name, "_id") || source == "reference" || source == "tree" || source == "attachment"
}

// Reference 是生成的模块登记的一条引用：列和它引用的父表。Edit 为 true 时列在编辑表单里，生成的保存先锁住父记录、检查它
// 还在，不在时报 MissingKey（字段提示，文案见 FieldTexts）。
type Reference struct {
	Col        GenColumn
	Parent     string
	Edit       bool
	MissingKey string
}

// referencesOf 按列配置的「引用的表」列出引用：只看引用候选列（IsReferenceCandidate），没指定和「不是引用」的不登记。
// 没指定的候选列在保存配置和生成前已经推断或拒绝（devtool 的 resolveGenReferences），到这里的配置都已确定。
func referencesOf(data TplData) []Reference {
	var references []Reference
	for _, col := range data.AllColumns {
		if !IsReferenceCandidate(col) || col.RefTable == "" || col.RefTable == RefTableNone {
			continue
		}
		references = append(references, Reference{
			Col:        col,
			Parent:     col.RefTable,
			Edit:       col.IsEdit,
			MissingKey: fieldTextKey(data, col, "reference_missing"),
		})
	}
	return references
}

// EditReferences 是编辑表单里的引用列，生成的保存按它们锁住父记录。
func (data TplData) EditReferences() []Reference {
	var references []Reference
	for _, reference := range data.References {
		if reference.Edit {
			references = append(references, reference)
		}
	}
	return references
}

// ReferenceTableNameKey 是这张表在删除被拦的提示里作为引用方的名称编码（「仍有数据引用该记录：<名称> 3 条」）：表有引用列时
// 生成的 service 在 init 里用 relations.RegisterGeneratedTableName 登记，文案是表注释（没填时用表名），见 FieldTexts。
func (data TplData) ReferenceTableNameKey() string {
	return TextKeyPrefix(data.ModulePath, data.ShortTable) + "table_name"
}

// referenceMissingRule 是引用列的父记录不在（不存在、已删除或属于别的租户）时的提示，不是校验标签里的规则。
func referenceMissingRule(reference Reference) fieldRule {
	return fieldRule{
		key: reference.MissingKey,
		zh:  chineseLabel(reference.Col) + "：引用的记录不存在或已删除，请重新选择",
		en:  englishLabel(reference.Col) + ": the referenced record does not exist or has been deleted. Choose another one.",
	}
}
