package member

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 发给分组的会员通知：发布时只发给目标分组里的启用会员，别的分组和没分组的会员收不到；目标里有停用的分组时整条拒绝
// （member.notice_targets_unavailable），不会只发给其中启用的那几个分组。
func TestMemberNoticeToGroupsReachesOnlyTheTargetGroupPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, noticeOperatorPermissions); err != nil {
			return err
		}
		groups := map[string]int64{}
		for name, status := range map[string]int{"target": consts.StatusEnabled, "other": consts.StatusEnabled, "disabled": consts.StatusDisabled} {
			groups[name] = snowflake.GenID()
			if _, err := dao.TenantMemberGroup.Ctx(ctx).TX(tx).Data(do.TenantMemberGroup{Id: groups[name], TenantId: consts.DefaultTenantId, Name: "通知分组 " + name,
				Code: lockTestGroupCode(groups[name]), Status: status, CreatedBy: f.Actor}).Insert(); err != nil {
				return err
			}
		}
		members := map[string]int64{}
		for name, group := range map[string]any{"first": groups["target"], "second": groups["target"], "other": groups["other"], "ungrouped": nil} {
			members[name] = snowflake.GenID()
			userID, err := generateMemberUserID()
			if err != nil {
				return err
			}
			if _, err = dao.TenantMember.Ctx(ctx).TX(tx).Data(do.TenantMember{Id: members[name], TenantId: consts.DefaultTenantId, UserId: userID,
				Username: fmt.Sprintf("notice_group_%d", members[name]), Password: "unused", GroupId: group, Status: consts.StatusEnabled, CreatedBy: f.Actor}).Insert(); err != nil {
				return err
			}
		}
		notice := &model.MemberNoticeCreateInput{Title: fmt.Sprintf("分组通知_%d", f.User), Content: "通知正文", TargetType: "groups",
			TargetIds: []int64{groups["target"], groups["disabled"]}, Status: memberNoticePublished}
		if _, err := NewMemberService().NoticeCreate(ctx, notice); !hasErrorKey(err, "member.notice_targets_unavailable") {
			t.Fatalf("a notice to a disabled group was accepted: %v", err)
		}
		notice.TargetIds = []int64{groups["target"]}
		noticeID, err := NewMemberService().NoticeCreate(ctx, notice)
		if err != nil {
			return err
		}
		recipients, err := noticeRecipientsTx(ctx, tx, noticeID)
		if err != nil {
			return err
		}
		got := slices.Sorted(maps.Keys(recipients))
		want := []int64{members["first"], members["second"]}
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Fatalf("group notice recipients: got %v want the target group's members %v", got, want)
		}
		return nil
	})
}
