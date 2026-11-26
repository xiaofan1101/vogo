package system

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

// 只能查看本人数据的管理员，删除、清空操作日志和登录日志时也只能作用于自己数据范围内的记录。
func TestLogDeleteAndCleanFollowDataScopePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, DataScopeSelf, []string{"monitor:oper-log:delete", "monitor:login-log:delete"}); err != nil {
			return err
		}
		actorName, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.Actor}).Fields("username").Value()
		if err != nil {
			return err
		}
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.Actor, Username: actorName.String()})
		own, other, otherKept := utility.GenID(), utility.GenID(), utility.GenID()
		for _, row := range []do.SysLog{
			{Id: own, TenantId: consts.DefaultTenantId, UserId: f.Actor, Username: actorName.String(), Title: "own", Method: "POST", Url: "/x", Status: 1},
			{Id: other, TenantId: consts.DefaultTenantId, UserId: f.User, Username: f.Username, Title: "other", Method: "POST", Url: "/x", Status: 1},
			{Id: otherKept, TenantId: consts.DefaultTenantId, UserId: f.User, Username: f.Username, Title: "other", Method: "POST", Url: "/x", Status: 1},
		} {
			if _, err := dao.SysLog.Ctx(ctx).TX(tx).Data(row).Insert(); err != nil {
				return err
			}
		}
		ownLogin, otherLogin := utility.GenID(), utility.GenID()
		for _, row := range []do.SysLoginLog{
			{Id: ownLogin, TenantId: consts.DefaultTenantId, Username: actorName.String(), Status: 1},
			{Id: otherLogin, TenantId: consts.DefaultTenantId, Username: f.Username, Status: 1},
		} {
			if _, err := dao.SysLoginLog.Ctx(ctx).TX(tx).Data(row).Insert(); err != nil {
				return err
			}
		}

		if err := OperLog().Delete(ctx, []int64{other}); err != nil {
			return err
		}
		if err := OperLog().Clean(ctx); err != nil {
			return err
		}
		if _, err := LoginLog().Clean(ctx); err != nil {
			return err
		}

		for table, expect := range map[string]map[int64]bool{
			"sys_log":       {own: false, other: true, otherKept: true},
			"sys_login_log": {ownLogin: false, otherLogin: true},
		} {
			for id, kept := range expect {
				count, err := tx.Model(table).Ctx(ctx).Where("id", id).Count()
				if err != nil {
					return err
				}
				if (count == 1) != kept {
					return fmt.Errorf("%s row %d kept=%v, want %v", table, id, count == 1, kept)
				}
			}
		}
		return nil
	})
}

// 异步导出等后台任务的上下文里没有登录时的用户名；按用户名过滤的“仅本人”范围要用账号当前的用户名，否则导出为空。
func TestSelfScopedLoginLogsWorkWithoutAUsernameInContextPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, DataScopeSelf, []string{"monitor:login-log:list"}); err != nil {
			return err
		}
		actorName, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.Actor}).Fields("username").Value()
		if err != nil {
			return err
		}
		if _, err := dao.SysLoginLog.Ctx(ctx).TX(tx).Data(do.SysLoginLog{Id: utility.GenID(), TenantId: consts.DefaultTenantId, Username: actorName.String(), Status: 1}).Insert(); err != nil {
			return err
		}
		scope, err := Role().CurrentDataScopeTx(ctx, tx)
		if err != nil {
			return err
		}
		if scope.Username != actorName.String() {
			return fmt.Errorf("a self scope must use the account's username, got %q", scope.Username)
		}
		return nil
	})
}
