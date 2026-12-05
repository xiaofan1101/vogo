package system

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/fieldpolicy"
	"vogo/internal/i18n"
	"vogo/internal/model"
)

// 内置字典（初始化 SQL 写入）的名称、备注和标签存翻译编码（dict.seed.*），接口按请求语言返回；
// 管理员自己建的字典和改过的文字是数据，原样返回。
const dictSeedKeyPrefix = "dict.seed."

func dictText(ctx context.Context, value string) string {
	if !strings.HasPrefix(value, dictSeedKeyPrefix) {
		return value
	}
	return i18n.T(ctx, value, nil)
}

// localizeDictOptions 返回按请求语言渲染标签后的选项副本；缓存里的选项保持存储原值，不随语言变化。
func localizeDictOptions(ctx context.Context, options map[string][]model.DictOption) map[string][]model.DictOption {
	localized := make(map[string][]model.DictOption, len(options))
	for dictType, items := range options {
		copied := make([]model.DictOption, len(items))
		for index, item := range items {
			item.Label = dictText(ctx, item.Label)
			copied[index] = item
		}
		localized[dictType] = copied
	}
	return localized
}

func localizeDictDataItems(ctx context.Context, items []model.DictDataItem) {
	for index := range items {
		items[index].Label = dictText(ctx, items[index].Label)
	}
}

func localizeDictTypeItems(ctx context.Context, items []model.DictTypeItem) {
	for index := range items {
		items[index].Name = dictText(ctx, items[index].Name)
		items[index].Remark = dictText(ctx, items[index].Remark)
	}
}

// applyDictTextKeyword 按页面上看到的文字搜索字典的名称或标签：内置字典按查看人语言下的译文匹配，其余按原文匹配。
func applyDictTextKeyword(ctx context.Context, query *gdb.Model, column, keyword string) *gdb.Model {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return query
	}
	if !fieldpolicy.KeywordColumnVisible(ctx, column) {
		return query.Where("1 = 0")
	}
	condition, args := i18n.SearchCondition(ctx, column, "", i18n.KeysWithPrefix(dictSeedKeyPrefix), keyword)
	return query.Where(condition, args...)
}
