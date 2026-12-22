package member

import (
	"context"
	"slices"
	"testing"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/model"
)

// 同一批积分流水按查看人的语言显示：系统写的原因（签到奖励、删除会员清零）翻译，管理员调整时填写的原因原样返回。
func TestMemberPointsLogReasonFollowsViewerLanguage(t *testing.T) {
	items := []model.MemberPointsLogItem{
		{ChangeType: memberPointsChangeCheckin, Reason: memberPointsReasonCheckin},
		{ChangeType: memberPointsChangeDataCleared, Reason: memberPointsReasonDataCleared},
		// 管理员填写的原因即使碰巧是编码的样子，也是用户数据，不翻译。
		{ChangeType: memberPointsChangeAdjust, Reason: memberPointsReasonCheckin},
		{ChangeType: memberPointsChangeAdjust, Reason: "活动补发"},
	}
	reasons := func(lang i18n.Lang) []string {
		ctx := bizctx.WithValues(context.Background(), bizctx.Values{Language: string(lang)})
		localized := localizeMemberPointsLogItems(ctx, items)
		result := make([]string, len(localized))
		for index, item := range localized {
			result[index] = item.Reason
		}
		return result
	}

	zh := reasons(i18n.ZhCN)
	en := reasons(i18n.EnUS)

	wantZh := []string{"每日签到奖励", "删除满保留年数，清除个人数据时积分清零", memberPointsReasonCheckin, "活动补发"}
	wantEn := []string{"Daily check-in reward", "Points cleared when personal data was removed after the deleted-member retention period",
		memberPointsReasonCheckin, "活动补发"}
	if !slices.Equal(zh, wantZh) {
		t.Fatalf("中文读出 = %q，期望 %q", zh, wantZh)
	}
	if !slices.Equal(en, wantEn) {
		t.Fatalf("English = %q, want %q", en, wantEn)
	}
	if items[0].Reason != memberPointsReasonCheckin {
		t.Fatalf("localizing must not modify the stored rows, got %q", items[0].Reason)
	}
}
