package notification

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	notificationinbox "vogo/internal/service/notification/inbox"
)

// localizeInboxItem 按查看人的语言渲染系统站内信的标题和正文，取出流程站内信对应的流程；公告是用户填写的内容，原样返回。
func localizeInboxItem(ctx context.Context, item *model.NoticeInboxItem) {
	if notificationinbox.IsSystemSource(item.SourceKind) {
		item.Title = i18n.Stored(ctx, item.Title, item.TextParams)
		item.Content = i18n.Stored(ctx, item.Content, item.TextParams)
	}
	item.FlowInstanceId = notificationinbox.FlowInstanceID(item.SourceKey)
	item.TextParams, item.SourceKey = "", ""
}

// applyInboxKeywordFilter 按页面上看到的文字搜索收件箱：公告按标题和正文原文匹配；系统站内信存的是编码，
// 按查看人语言下文案包含关键字的编码匹配，或按参数（含嵌套的编码和取值，如流程标题、文件名、告警摘要）匹配。
func applyInboxKeywordFilter(ctx context.Context, query *gdb.Model, keyword string) *gdb.Model {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return query
	}
	pattern := pgmodel.LikeContains(keyword)
	announcement := fieldpolicy.KeywordSQL(ctx, "(n.title ILIKE ? OR n.content ILIKE ?)")
	condition := "(n.source_kind = 'announcement' AND " + announcement + ")"
	args := []any{pattern, pattern}
	if fieldpolicy.KeywordColumnVisible(ctx, "title") || fieldpolicy.KeywordColumnVisible(ctx, "content") {
		params, paramsArgs := i18n.ParamsSearchCondition(ctx, "n.text_params", keyword)
		system := []string{params}
		systemArgs := paramsArgs
		if keys := i18n.MatchingKeys(i18n.FromContext(ctx), i18n.InboxTextKeys(), keyword); len(keys) > 0 {
			system = append(system, "n.title IN (?)", "n.content IN (?)")
			systemArgs = append(systemArgs, keys, keys)
		}
		condition += " OR (n.source_kind <> 'announcement' AND (" + strings.Join(system, " OR ") + "))"
		args = append(args, systemArgs...)
	}
	return query.Where("("+condition+")", args...)
}
