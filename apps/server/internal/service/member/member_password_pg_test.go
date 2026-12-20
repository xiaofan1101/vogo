package member

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 修改已有会员的密码只能走「重置密码」（单独的权限码），编辑接口带密码时拒绝且不改密码。
func TestMemberEditCannotChangeAnExistingPasswordPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		username := fmt.Sprintf("pw_member_%d", snowflake.GenID())
		if err := NewMemberService().Create(ctx, &model.MemberCreateInput{Username: username, Password: "Member-Pass-9274!", Status: 1}); err != nil {
			return err
		}
		row, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: consts.DefaultTenantId, Username: username}).Fields("id,password").One()
		if err != nil {
			return err
		}
		err = NewMemberService().Update(ctx, &model.MemberUpdateInput{Id: row["id"].Int64(), MemberCreateInput: model.MemberCreateInput{Username: username, Password: "Changed-Pass-8642!", Status: 1}})
		if err == nil || !strings.Contains(err.Error(), "重置密码") {
			return fmt.Errorf("editing a member must not change its password, got %v", err)
		}
		after, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{Id: row["id"].Int64()}).Fields("password").Value()
		if err != nil || after.String() != row["password"].String() {
			return fmt.Errorf("the password must stay unchanged, err=%v", err)
		}
		return nil
	})
}

// 负数 id 不能被当成新建，绕过只对 id=0 做的字段权限和密码必填检查。
func TestMemberEditRejectsNegativeIDPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		username := fmt.Sprintf("neg_member_%d", snowflake.GenID())
		if err := NewMemberService().Update(ctx, &model.MemberUpdateInput{Id: -1, MemberCreateInput: model.MemberCreateInput{Username: username, Status: 1}}); err == nil {
			return fmt.Errorf("a negative member id must be rejected")
		}
		n, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: consts.DefaultTenantId, Username: username}).Count()
		if err != nil || n != 0 {
			return fmt.Errorf("a negative member id must not create a member, count=%d err=%v", n, err)
		}
		return nil
	})
}

// 修复前分组、会员菜单、会员公告的保存接口接受负数 ID：只有 id=0 会生成新 ID，负数直接插入，
// 之后删除和启停都因 ID 无效被拒绝，能植入删不掉的外链菜单或公告。
func TestMemberOperationSavesRejectNegativeIDsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if _, err := NewMemberService().GroupUpdate(ctx, &model.MemberGroupUpdateInput{Id: -7, MemberGroupCreateInput: model.MemberGroupCreateInput{Name: "neg", Code: "neg_group", Status: 1}}); err == nil {
			return fmt.Errorf("a group save with a negative id must be rejected")
		}
		if _, err := NewMemberService().MenuUpdate(ctx, &model.MemberMenuUpdateInput{Id: -7, MemberMenuCreateInput: model.MemberMenuCreateInput{Name: "neg", Path: "https://evil.example/", MenuType: "link", External: true, Status: 1}}); err == nil {
			return fmt.Errorf("a menu save with a negative id must be rejected")
		}
		if _, err := NewMemberService().NoticeUpdate(ctx, &model.MemberNoticeUpdateInput{Id: -7, MemberNoticeCreateInput: model.MemberNoticeCreateInput{Title: "neg", Content: "neg", TargetType: "all", Status: 2}}); err == nil {
			return fmt.Errorf("a notice save with a negative id must be rejected")
		}
		return nil
	})
}
