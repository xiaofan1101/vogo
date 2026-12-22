package generator

import (
	"fmt"
	"strings"
	"unicode"

	"vogo/internal/library/i18n"
)

// 生成的接口按项目约定在校验标签里写编码（v:"规则#编码"），由后端按请求语言翻译。通用提示复用 common 里已登记的编码；
// 与字段有关的提示（必填、长度）每个字段一条，编码是 <模块>.generated.<表>.<字段>_<规则>，中英文文案由 FieldTexts 给出，
// 执行生成时合并进模块的翻译表 internal/library/i18n/locales/<语言>/<模块>.json。

// Keys 是生成的接口复用的通用提示编码，都登记在 common 的翻译表里。
type Keys struct {
	PageInvalid       string
	PageSizeTooSmall  string
	PageSizeTooLarge  string
	IdRequired        string
	DeleteIdsRequired string
	StatusIdsRequired string
	BatchLimit        string
	StatusRequired    string
	StatusInvalid     string

	// 列表的「更多筛选」和创建时间区间，与手写列表（如岗位）同样的参数和提示。
	FiltersTooLong     string
	CreatedFromInvalid string
	CreatedToInvalid   string
}

var commonKeys = Keys{
	PageInvalid:       "common.page_invalid",
	PageSizeTooSmall:  "common.page_size_too_small",
	PageSizeTooLarge:  "common.page_size_max_100",
	IdRequired:        "common.id_required",
	DeleteIdsRequired: "common.delete_ids_required",
	StatusIdsRequired: "common.batch_ids_required",
	BatchLimit:        "common.batch_limit",
	StatusRequired:    "common.status_required",
	StatusInvalid:     "common.status_invalid",

	FiltersTooLong:     "common.filters_too_long",
	CreatedFromInvalid: "common.created_from_invalid",
	CreatedToInvalid:   "common.created_to_invalid",
}

// fieldRule 是请求字段上的一条校验规则：规则、提示编码和中英文提示。
type fieldRule struct {
	rule string
	key  string
	zh   string
	en   string
}

// TextKeyPrefix 是一张表生成的字段提示编码的共同前缀；重新生成时按它替换这张表以前登记的编码，不动翻译表里的其他编码。
func TextKeyPrefix(module, shortTable string) string {
	return module + ".generated." + shortTable + "."
}

func fieldTextKey(data TplData, col GenColumn, rule string) string {
	return TextKeyPrefix(data.ModulePath, data.ShortTable) + col.Name + "_" + rule
}

func requiredRule(data TplData, col GenColumn) fieldRule {
	return fieldRule{
		rule: "required",
		key:  fieldTextKey(data, col, "required"),
		zh:   chineseLabel(col) + "不能为空",
		en:   englishLabel(col) + " is required.",
	}
}

func maxLengthRule(data TplData, col GenColumn) fieldRule {
	limit := stringFieldMaxLength(col)
	return fieldRule{
		rule: fmt.Sprintf("max-length:%d", limit),
		key:  fieldTextKey(data, col, "too_long"),
		zh:   fmt.Sprintf("%s不能超过%d个字符", chineseLabel(col), limit),
		en:   fmt.Sprintf("%s cannot exceed %d characters.", englishLabel(col), limit),
	}
}

// tooManyValuesRule 是 IN、NOT IN 参数的条数上限。
func tooManyValuesRule(data TplData, col GenColumn) fieldRule {
	return fieldRule{
		rule: fmt.Sprintf("max-length:%d", maxQueryListValues),
		key:  fieldTextKey(data, col, "too_many"),
		zh:   fmt.Sprintf("%s最多填写%d个值", chineseLabel(col), maxQueryListValues),
		en:   fmt.Sprintf("%s can contain at most %d values.", englishLabel(col), maxQueryListValues),
	}
}

// eachLengthRule 是文字 IN、NOT IN 参数里每个值的长度上限：同一个标签里已有条数的 max-length，GoFrame 的提示按规则名
// 登记，元素改用 length（见 api/admin 的 input_bounds_test.go），提示与单值的长度上限相同。
func eachLengthRule(data TplData, col GenColumn) fieldRule {
	rule := maxLengthRule(data, col)
	rule.rule = fmt.Sprintf("length:0,%d", stringFieldMaxLength(col))
	return rule
}

// queryRules 是查询参数的校验规则：文字按列宽限长；IN、NOT IN 限条数，文字的每个值也按列宽限长（foreach 只作用于
// 其后一条规则，提示位置留空）。字段说明在服务端已拒绝引号、反引号等字符。区间的起止参数用通用提示，见 queryFieldOf。
func queryRules(data TplData, field QueryField) []fieldRule {
	col := field.Col
	if field.List {
		rules := []fieldRule{tooManyValuesRule(data, col)}
		if col.GoType == "string" || col.IsArray() {
			rules = append(rules, fieldRule{rule: "foreach"}, eachLengthRule(data, col))
		}
		return rules
	}
	if col.GoType != "string" {
		return nil
	}
	return []fieldRule{maxLengthRule(data, col)}
}

// editRules 是编辑字段的校验规则：必填规则与字符串长度上限。
func editRules(data TplData, col GenColumn) []fieldRule {
	var rules []fieldRule
	if col.Required {
		rules = append(rules, requiredRule(data, col))
	}
	if col.IsArray() {
		rules = append(rules, arrayLimitRule(data, col), fieldRule{rule: "foreach"}, eachLengthRule(data, col))
	}
	if col.GoType == "string" {
		rules = append(rules, maxLengthRule(data, col))
	}
	if rule := roleRule(data, col); rule.rule != "" {
		rules = append(rules, rule)
	}
	return rules
}

// validationTag 把规则写成一个 v 标签，每条规则一个提示编码；没有规则返回空串。
func validationTag(rules []fieldRule) string {
	if len(rules) == 0 {
		return ""
	}
	names := make([]string, 0, len(rules))
	keys := make([]string, 0, len(rules))
	for _, rule := range rules {
		names = append(names, rule.rule)
		keys = append(keys, rule.key)
	}
	return fmt.Sprintf(` v:"%s#%s"`, strings.Join(names, "|"), strings.Join(keys, "|"))
}

// editBoundTag 返回编辑字段的校验标签：必填规则与字符串长度上限合在一个 v 标签里。
func editBoundTag(data TplData, col GenColumn) string {
	return validationTag(editRules(data, col))
}

// FieldTexts 返回生成的接口里字段提示的文案：语言 → 编码 → 文案，与查询参数（QueryField.Tag）、editBoundTag 写进标签的
// 生成编码，生成的保存检查引用列时报的编码（Reference.MissingKey），以及表有引用列时删除被拦的提示里这张表的名称
// （ReferenceTableNameKey）一一对应；复用的通用编码和 foreach 不在这里。
func FieldTexts(data TplData) map[i18n.Lang]map[string]string {
	texts := map[i18n.Lang]map[string]string{i18n.ZhCN: {}, i18n.EnUS: {}}
	add := func(rules []fieldRule) {
		for _, rule := range rules {
			if rule.zh == "" {
				continue
			}
			texts[i18n.ZhCN][rule.key] = rule.zh
			texts[i18n.EnUS][rule.key] = rule.en
		}
	}
	for _, field := range data.QueryFields {
		add(queryRules(data, field))
	}
	for _, col := range data.EditColumns {
		add(editRules(data, col))
		if col.NeedsValidation() {
			add([]fieldRule{invalidRule(data, col)})
		}
	}
	for _, col := range data.AllColumns {
		if col.Unique {
			add([]fieldRule{{key: data.UniqueKey(col), zh: chineseLabel(col) + "已存在", en: englishLabel(col) + " already exists."}})
		}
		if col.IsQuery && col.Decimal() {
			add([]fieldRule{invalidRule(data, col)})
		}
	}
	for _, reference := range data.EditReferences() {
		add([]fieldRule{referenceMissingRule(reference)})
	}
	if len(data.References) > 0 {
		zh, en := ResourceNames(data)
		add([]fieldRule{{key: data.ReferenceTableNameKey(), zh: zh, en: en}})
	}
	return withOtherLanguages(texts)
}

// chineseLabel 是中文文字里的字段名：字段说明，没填时用列名。
func chineseLabel(col GenColumn) string {
	return chineseText(col.Dc, col.Name)
}

// englishLabel 是英文文字里的字段名：字段说明全是 ASCII 时用说明，否则按列名写（created_at → Created at）。
func englishLabel(col GenColumn) string {
	return englishText(col.Dc, col.Name)
}

// chineseText 是中文文字里的名称：用户填写的说明（字段说明、表注释），没填时用标识符（列名、表名）。
func chineseText(label, name string) string {
	if label = strings.TrimSpace(label); label != "" {
		return label
	}
	return name
}

// englishText 是英文文字里的名称：说明全是 ASCII 时用说明，否则按标识符写（created_at → Created at）。
func englishText(label, name string) string {
	if label = strings.TrimSpace(label); label != "" && isASCII(label) {
		return label
	}
	words := []rune(strings.ReplaceAll(name, "_", " "))
	if len(words) > 0 {
		words[0] = unicode.ToUpper(words[0])
	}
	return string(words)
}

func isASCII(text string) bool {
	for _, char := range text {
		if char > unicode.MaxASCII {
			return false
		}
	}
	return true
}
