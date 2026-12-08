package auditlog

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/base/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility/snowflake"
)

// 只能查看本人数据的管理员，删除、清空操作日志和登录日志时也只能作用于自己数据范围内的记录。
func TestLogDeleteAndCleanFollowDataScopePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeSelf, []string{"monitor:oper-log:delete", "monitor:login-log:delete"}); err != nil {
			return err
		}
		actorName, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.Actor}).Fields("username").Value()
		if err != nil {
			return err
		}
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.Actor, Username: actorName.String()})
		own, other, otherKept := snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
		for _, row := range []do.SysLog{
			{Id: own, TenantId: consts.DefaultTenantId, UserId: f.Actor, Username: actorName.String(), Title: "own", Method: "POST", Url: "/x", Status: 1},
			{Id: other, TenantId: consts.DefaultTenantId, UserId: f.User, Username: f.Username, Title: "other", Method: "POST", Url: "/x", Status: 1},
			{Id: otherKept, TenantId: consts.DefaultTenantId, UserId: f.User, Username: f.Username, Title: "other", Method: "POST", Url: "/x", Status: 1},
		} {
			if _, err := dao.SysLog.Ctx(ctx).TX(tx).Data(row).Insert(); err != nil {
				return err
			}
		}
		ownLogin, otherLogin := snowflake.GenID(), snowflake.GenID()
		for _, row := range []do.SysLoginLog{
			{Id: ownLogin, TenantId: consts.DefaultTenantId, UserId: f.Actor, Username: actorName.String(), Status: 1},
			{Id: otherLogin, TenantId: consts.DefaultTenantId, UserId: f.User, Username: f.Username, Status: 1},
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

// 「仅本人」的登录日志按账号 ID 关联：把自己改成别人用过的用户名后，看不到也删不掉那个名字留下的日志（他人的、
// 以及没对应到账号的失败尝试）；自己改名前的登录日志照常可见。后台导出任务的上下文没有用户名，也按账号 ID 过滤。
func TestSelfScopedLoginLogsFollowTheAccountNotTheUsernamePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeSelf, []string{"monitor:login-log:list", "monitor:login-log:delete"}); err != nil {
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
		list, err := LoginLog().ListTx(background, tx, consts.DefaultTenantId, &model.LoginLogListInput{Page: 1, PageSize: 20})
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
		if _, err := LoginLog().Delete(ctx, others); err != nil {
			return err
		}
		kept, err := dao.SysLoginLog.Ctx(ctx).TX(tx).Where(do.SysLoginLog{TenantId: consts.DefaultTenantId}).WhereIn("id", others).Count()
		if err != nil {
			return err
		}
		if kept != len(others) {
			return fmt.Errorf("renaming oneself must not allow deleting login logs left under that name, kept %d of %d", kept, len(others))
		}
		return nil
	})
}
