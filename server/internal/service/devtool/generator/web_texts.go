package generator

import (
	"maps"
	"strings"

	"vogo/internal/library/i18n"
)

// 生成的前端页面（index.vue、edit.vue）按前端规则用 $t 显示界面文字：查询、重置、新增、修改、删除、操作和「请输入…」
// 「操作成功」等提示复用前端已有的通用文案（common.*、ui.*）；表名和字段名每张表一组，登记在前端语言包
// web/apps/web-antd-vogo/src/locales/langs/<语言>/<模块>.json 的 generated.<表> 下，执行生成时合并写入。前端按文件名
// 加命名空间，页面里的编码是 <模块>.generated.<表>.title 和 <模块>.generated.<表>.fields.<字段>。

// WebTextPrefix 是一张表的页面文字在模块语言包里的位置；重新生成时整组替换，不动语言包里的其他键。
func WebTextPrefix(shortTable string) string {
	return "generated." + shortTable
}

func webTitlePath(data TplData) string {
	return WebTextPrefix(data.ShortTable) + ".title"
}

func webFieldPath(data TplData, col GenColumn) string {
	return WebTextPrefix(data.ShortTable) + ".fields." + col.TsName
}

func webPlaceholderPath(data TplData, col GenColumn) string {
	return WebTextPrefix(data.ShortTable) + ".placeholders." + col.TsName
}

func (data TplData) WebRuleKey(col GenColumn) string {
	return data.ModulePath + "." + WebTextPrefix(data.ShortTable) + ".rules." + col.TsName
}

// WebTitleKey 和 webFieldKey 是页面里 $t 用的编码：语言包的命名空间（模块名）加位置。
func WebTitleKey(data TplData) string {
	return data.ModulePath + "." + webTitlePath(data)
}

func webFieldKey(data TplData, col GenColumn) string {
	return data.ModulePath + "." + webFieldPath(data, col)
}

// ResourceNames 返回生成模块在字段权限目录里的资源名（中文、英文），与生成页面的标题一致。
func ResourceNames(data TplData) (string, string) {
	return chineseText(data.Comment, data.ShortTable), englishText(data.Comment, data.ShortTable)
}

// WebTexts 返回页面文字：语言 → 语言包里的位置（generated.<表>.…）→ 文字，与模板里 webTitleKey、webFieldKey 写出的编码
// 一一对应：表名，以及查询、列表、编辑三处用到的字段名。
func WebTexts(data TplData) map[i18n.Lang]map[string]string {
	texts := map[i18n.Lang]map[string]string{
		i18n.ZhCN: {webTitlePath(data): webMessage(chineseText(data.Comment, data.ShortTable))},
		i18n.EnUS: {webTitlePath(data): webMessage(englishText(data.Comment, data.ShortTable))},
	}
	fieldGroups := [][]GenColumn{data.QueryColumns, data.ListColumns, data.EditColumns}
	if data.IsTree() {
		fieldGroups = append(fieldGroups, []GenColumn{data.TreeTitle()})
	}
	for _, columns := range fieldGroups {
		for _, col := range columns {
			// 人工顺序列和输入框使用公共组件的标题，只有单独配置的筛选项需要生成字段名。
			if col.Name == "sort" && !col.IsQuery {
				continue
			}
			path := webFieldPath(data, col)
			texts[i18n.ZhCN][path] = webMessage(chineseLabel(col))
			texts[i18n.EnUS][path] = webMessage(englishLabel(col))
		}
	}
	for _, col := range data.EditColumns {
		if text, _ := col.Props["placeholder"].(string); text != "" {
			path := webPlaceholderPath(data, col)
			texts[i18n.ZhCN][path] = webMessage(text)
			texts[i18n.EnUS][path] = webMessage(englishText(text, col.Name))
		}
		if rule := col.WebRule(); rule != "" && rule != "color" {
			path := strings.TrimPrefix(data.WebRuleKey(col), data.ModulePath+".")
			if rule == "json" {
				texts[i18n.ZhCN][path] = webMessage(chineseLabel(col) + "必须是有效的 JSON，序列化后不能超过 100 KiB。请将超出安全范围或会丢失精度的数字写成字符串")
				texts[i18n.EnUS][path] = webMessage(englishLabel(col) + " must be valid JSON of at most 100 KiB when serialized. Use strings for unsafe integers and numbers that would lose precision.")
			} else {
				texts[i18n.ZhCN][path] = webMessage(chineseLabel(col) + "格式不正确")
				texts[i18n.EnUS][path] = webMessage("Invalid format for " + englishLabel(col) + ".")
			}
		}
	}
	return withOtherLanguages(texts)
}

// withOtherLanguages 给中英文以外的语言补上文字：生成时只有中文（注释）和英文（由表名、列名推出）两个来源，
// 繁中界面用中文，其他语言先用英文，由人工在语言包里补译。
func withOtherLanguages(texts map[i18n.Lang]map[string]string) map[i18n.Lang]map[string]string {
	for _, lang := range i18n.Languages {
		if _, ok := texts[lang]; ok {
			continue
		}
		source := texts[i18n.EnUS]
		if i18n.IsChinese(lang) {
			source = texts[i18n.ZhCN]
		}
		texts[lang] = maps.Clone(source)
	}
	return texts
}

// webMessageSyntax 是 vue-i18n 消息语法的特殊字符：{ } 插值、@ 链接、$、| 分隔复数。
const webMessageSyntax = "{}@$|"

// webMessage 把用户填写的说明里的 vue-i18n 特殊字符写成字面插值（{'@'}），原样显示；否则构建时预编译语言包报错。
func webMessage(text string) string {
	var out strings.Builder
	for _, char := range text {
		if strings.ContainsRune(webMessageSyntax, char) {
			out.WriteString("{'" + string(char) + "'}")
			continue
		}
		out.WriteRune(char)
	}
	return out.String()
}
