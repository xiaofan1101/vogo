package member

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
)

// memberNoticeText 按查看人的语言渲染系统发出的会员消息（标题、正文存编码）；商家发布的通知是用户填写的内容，原样返回。
func memberNoticeText(ctx context.Context, sourceKind, text, params string) string {
	if sourceKind != memberNoticeSourceSystem {
		return text
	}
	return i18n.Stored(ctx, text, params)
}

// applyMemberNoticeKeyword 商家后台只按公告原始标题搜索，包括与系统翻译编码同名的标题。
func applyMemberNoticeKeyword(ctx context.Context, query *gdb.Model, keyword string) *gdb.Model {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return query
	}
	if !fieldpolicy.KeywordColumnVisible(ctx, "title") {
		return query.Where("1 = 0")
	}
	return query.Where("n.title ILIKE ?", i18n.LikePattern(keyword))
}
