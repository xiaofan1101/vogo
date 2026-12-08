package member

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
	"vogo/internal/model"
)

// 积分流水的变动类型（tenant_member_points_log.change_type）和系统写的原因（reason 列存编码，没有参数）。
// 签到奖励、删除会员清零的原因由系统写，读出时按查看人的语言渲染；管理员调整积分（adjust）的原因是填写的内容，原样返回。
const (
	memberPointsChangeAdjust      = "adjust"
	memberPointsChangeCheckin     = "checkin"
	memberPointsChangeDataCleared = "data_cleared"

	memberPointsReasonCheckin     = "member.points_reason_checkin"
	memberPointsReasonDataCleared = "member.points_reason_data_cleared"
)

// memberPointsReasonKeys 是 reason 列里可能存的编码，按页面上看到的原因搜索时只在这些编码里找。
var memberPointsReasonKeys = []string{memberPointsReasonCheckin, memberPointsReasonDataCleared}

// memberPointsReasonText 按查看人的语言渲染一条积分流水的原因：只翻译系统写的原因，管理员填写的原因原样返回。
func memberPointsReasonText(ctx context.Context, changeType, reason string) string {
	if changeType != memberPointsChangeCheckin && changeType != memberPointsChangeDataCleared {
		return reason
	}
	return i18n.T(ctx, reason, nil)
}

// localizeMemberPointsLogItems 返回原因已按查看人语言渲染的积分流水副本，不修改传入的切片。
func localizeMemberPointsLogItems(ctx context.Context, items []model.MemberPointsLogItem) []model.MemberPointsLogItem {
	localized := make([]model.MemberPointsLogItem, len(items))
	for index, item := range items {
		item.Reason = memberPointsReasonText(ctx, item.ChangeType, item.Reason)
		localized[index] = item
	}
	return localized
}

// applyMemberPointsReasonKeyword 按页面上看到的原因搜索积分流水：管理员填写的原因按原文匹配，系统写的原因按查看人语言下的文案匹配。
// 原因列被字段权限隐藏时搜索不命中任何记录。
func applyMemberPointsReasonKeyword(ctx context.Context, query *gdb.Model, keyword string) *gdb.Model {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return query
	}
	if !fieldpolicy.KeywordColumnVisible(ctx, "reason") {
		return query.Where("1 = 0")
	}
	condition, args := i18n.SearchCondition(ctx, "l.reason", "", memberPointsReasonKeys, keyword)
	return query.Where(condition, args...)
}
