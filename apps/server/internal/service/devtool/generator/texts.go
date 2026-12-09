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

// queryRules 是查询字段的校验规则：字符串字段按列宽限长。字段说明在服务端已拒绝引号、反引号等字符。
func queryRules(data TplData, col GenColumn) []fieldRule {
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
	if col.GoType == "string" {
		rules = append(rules, maxLengthRule(data, col))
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

// queryBoundTag 返回查询字段的校验标签。
func queryBoundTag(data TplData, col GenColumn) string {
	return validationTag(queryRules(data, col))
}

// editBoundTag 返回编辑字段的校验标签：必填规则与字符串长度上限合在一个 v 标签里。
func editBoundTag(data TplData, col GenColumn) string {
	return validationTag(editRules(data, col))
}

// FieldTexts 返回生成的接口里字段提示的文案：语言 → 编码 → 文案，与 queryBoundTag、editBoundTag 写进标签的编码一一对应。
func FieldTexts(data TplData) map[i18n.Lang]map[string]string {
	texts := map[i18n.Lang]map[string]string{i18n.ZhCN: {}, i18n.EnUS: {}}
	add := func(rules []fieldRule) {
		for _, rule := range rules {
			texts[i18n.ZhCN][rule.key] = rule.zh
			texts[i18n.EnUS][rule.key] = rule.en
		}
	}
	for _, col := range data.QueryColumns {
		add(queryRules(data, col))
	}
	for _, col := range data.EditColumns {
		add(editRules(data, col))
	}
	return texts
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
