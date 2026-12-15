package notification

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	notificationinbox "vogo/internal/service/notification/inbox"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 全员公告重新同步收件人时（重新发布公告、再次发配额提醒），租户里已经没有启用的后台用户：解析出的名单为空，
// 旧的收件行要全部删掉，与名单不为空时删掉已不在名单里的人一致：停用的账号不能继续留在收件人名单里。
func TestAllStaffNoticeWithNoActiveUsersClearsItsRecipientsPostgres(t *testing.T) {
	tenant := pgtest.NewTenant(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenant})
	user, notice := snowflake.GenID(), snowflake.GenID()

	err := tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: user, TenantId: tenant, Username: fmt.Sprintf("notice_user_%d", user), Password: "unusable-test-hash", Status: 1}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminNotice.Ctx(ctx).TX(tx).Data(do.AdminNotice{Id: notice, TenantId: tenant, Title: "全员公告", Content: "正文", Type: 1, Status: 1, TargetType: "all"}).Insert(); err != nil {
			return err
		}
		resolved, err := notificationinbox.SyncNoticeRecipients(ctx, tx, tenant, notice, "all", nil)
		if err != nil {
			return err
		}
		if len(resolved) != 1 || resolved[0] != user {
			return fmt.Errorf("the all-staff notice resolved %v, want the only active user %d", resolved, user)
		}
		if _, err = dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: user}).Data(do.AdminUser{Status: 2}).Update(); err != nil {
			return err
		}

		resolved, err = notificationinbox.SyncNoticeRecipients(ctx, tx, tenant, notice, "all", nil)
		if err != nil {
			return err
		}

		if len(resolved) != 0 {
			return fmt.Errorf("a tenant without active users resolved %v, want nobody", resolved)
		}
		left, err := dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Where(do.AdminNoticeRecipient{TenantId: tenant, NoticeId: notice}).Count()
		if err == nil && left != 0 {
			return fmt.Errorf("%d recipient rows are left for the disabled user, want none", left)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
