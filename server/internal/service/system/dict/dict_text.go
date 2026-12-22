package dict

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
)

// 内置字典（初始化 SQL 写入）的名称、备注和标签存内置数据编码（dict.seed.*），由统一响应按请求语言换成译文；
// 这里只处理按页面上看到的文字搜索。

// applyDictTextKeyword 按页面上看到的文字搜索字典的名称或标签：内置字典按查看人语言下的译文匹配，其余按原文匹配。
func applyDictTextKeyword(ctx context.Context, query *gdb.Model, column, keyword string) *gdb.Model {
	condition, args := fieldpolicy.TranslatedKeywordSQL(ctx, column, i18n.SeedKeys("dict"), keyword)
	if condition == "" {
		return query
	}
	return query.Where(condition, args...)
}
