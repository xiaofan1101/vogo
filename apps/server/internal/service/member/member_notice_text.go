package member

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/fieldpolicy"
	"vogo/internal/i18n"
	"vogo/internal/service/notification/inbox"
)

// memberNoticeText 按查看人的语言渲染系统发出的会员消息（标题、正文存编码）；商家发布的通知是用户填写的内容，原样返回。
func memberNoticeText(ctx context.Context, sourceKind, text string, params any) string {
	if sourceKind != memberNoticeSourceSystem {
		return text
	}
	return i18n.Stored(ctx, text, storedParamsText(params))
}

func storedParamsText(params any) string {
	switch typed := params.(type) {
	case *gjson.Json:
		if typed == nil {
			return ""
		}
		return typed.MustToJsonString()
	case string:
		return typed
	default:
		return ""
	}
}

// applyMemberNoticeKeyword 按页面上看到的标题搜索会员消息：商家通知按原文匹配，系统消息按查看人语言下的文案和参数匹配。
func applyMemberNoticeKeyword(ctx context.Context, query *gdb.Model, keyword string) *gdb.Model {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return query
	}
	if !fieldpolicy.KeywordColumnVisible(ctx, "title") {
		return query.Where("1 = 0")
	}
	condition, args := i18n.SearchCondition(ctx, "n.title", "n.text_params", inbox.TextKeys(), keyword)
	return query.Where(condition, args...)
}
