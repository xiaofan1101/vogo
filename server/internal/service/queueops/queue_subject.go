package queueops

import (
	"context"
	"maps"
	"slices"

	"vogo/internal/library/i18n"
	"vogo/internal/library/pgmodel"
	"vogo/internal/service/system/exporttask"
)

// 队列摘要里的代码（告警渠道、导出类型）到名称编码的对照。渠道名称与前端 alertChannelOptions 一致。
var (
	deliveryChannelNames = map[string]string{
		"inbox":   "queue_ops.channel_inbox",
		"email":   "queue_ops.channel_email",
		"webhook": "queue_ops.channel_webhook",
		"bot":     "queue_ops.channel_bot",
	}
	exportTypeNames = exporttask.TypeNameKeys()
)

// codeName 按查看人的语言显示代码的名称，没有名称的显示代码本身。
func codeName(ctx context.Context, names map[string]string, code string) string {
	if key, ok := names[code]; ok {
		return i18n.T(ctx, key, nil)
	}
	return code
}

// codeSearchCondition 生成按页面上看到的名称搜索代码列的条件：有名称的代码只按名称匹配，没有名称的按代码本身匹配。
func codeSearchCondition(ctx context.Context, column string, names map[string]string, keyword string) (string, []any) {
	condition := "(" + column + " ILIKE ? AND " + column + " NOT IN (?))"
	args := []any{pgmodel.LikeContains(keyword), slices.Sorted(maps.Keys(names))}
	matchedKeys := i18n.MatchingKeys(i18n.FromContext(ctx), slices.Collect(maps.Values(names)), keyword)
	var matched []string
	for code, key := range names {
		if slices.Contains(matchedKeys, key) {
			matched = append(matched, code)
		}
	}
	if len(matched) == 0 {
		return condition, args
	}
	return "(" + condition + " OR " + column + " IN (?))", append(args, matched)
}
