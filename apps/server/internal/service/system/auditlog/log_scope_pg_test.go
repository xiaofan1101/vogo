package auditlog

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 「仅本人」的登录日志按账号 ID 关联：把自己改成别人用过的用户名后，看不到那个名字留下的日志（他人的、
// 以及没对应到账号的失败尝试）；自己改名前的登录日志照常可见。后台导出任务的上下文没有用户名，也按账号 ID 过滤。
func TestSelfScopedLoginLogsFollowTheAccountNotTheUsernamePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeSelf, []string{"monitor:login-log:list"}); err != nil {
			return err
		}
		actorName, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.Actor}).Fields("username").Value()
		if err != nil {
			return err
		}
		reused := fmt.Sprintf("reused_name_%d", snowflake.GenID())
		own := snowflake.GenID()
		others := []int64{snowflake.GenID(), snowflake.GenID()}
		for _, row := range []do.SysLoginLog{
			{Id: own, TenantId: consts.DefaultTenantId, UserId: f.Actor, Username: actorName.String(), Status: 1},
			{Id: others[0], TenantId: consts.DefaultTenantId, UserId: f.User, Username: reused, Status: 1},
			{Id: others[1], TenantId: consts.DefaultTenantId, UserId: UnresolvedLoginUserId, Username: reused, Status: 1},
		} {
			if _, err := dao.SysLoginLog.Ctx(ctx).TX(tx).Data(row).Insert(); err != nil {
				return err
			}
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: f.Actor}).Data(do.AdminUser{Username: reused}).Update(); err != nil {
			return err
		}
		background := bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.Actor})
		list, err := NewLoginLogService().ListTx(background, tx, consts.DefaultTenantId, &model.LoginLogListInput{Page: 1, PageSize: 20})
		if err != nil {
			return err
		}
		ids := make([]int64, 0, len(list.Items))
		for _, item := range list.Items {
			ids = append(ids, item.Id)
		}
		if !slices.Contains(ids, own) || slices.Contains(ids, others[0]) || slices.Contains(ids, others[1]) {
			return fmt.Errorf("a self scope must list the account's own login logs only, got %v", ids)
		}
		return nil
	})
}
