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
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

// 修改已有会员的密码只能走「重置密码」（单独的权限码），编辑接口带密码时拒绝且不改密码。
func TestMemberEditCannotChangeAnExistingPasswordPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		username := fmt.Sprintf("pw_member_%d", utility.GenID())
		if err := Member().Edit(ctx, &model.MemberEditInput{Username: username, Password: "Member-Pass-9274!", Status: 1}); err != nil {
			return err
		}
		row, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: consts.DefaultTenantId, Username: username}).Fields("id,password").One()
		if err != nil {
			return err
		}
		err = Member().Edit(ctx, &model.MemberEditInput{Id: row["id"].Int64(), Username: username, Password: "Changed-Pass-8642!", Status: 1})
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
		username := fmt.Sprintf("neg_member_%d", utility.GenID())
		if err := Member().Edit(ctx, &model.MemberEditInput{Id: -1, Username: username, Status: 1}); err == nil {
			return fmt.Errorf("a negative member id must be rejected")
		}
		n, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: consts.DefaultTenantId, Username: username}).Count()
		if err != nil || n != 0 {
			return fmt.Errorf("a negative member id must not create a member, count=%d err=%v", n, err)
		}
		return nil
	})
}
