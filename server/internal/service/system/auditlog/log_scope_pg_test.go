package auditlog

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 「仅本人」的登录日志按账号 ID 关联：把自己改成别人用过的用户名后，看不到那个名字留下的日志（他人的、
// 以及没对应到账号的失败尝试）；自己改名前的登录日志照常可见。后台导出任务的上下文没有用户名，也按账号 ID 过滤。
func TestSelfScopedLoginLogsFollowTheAccountNotTheUsernamePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeSelf, []string{"security:login-log:list", "security:admin-alert:list"}); err != nil {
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
			{Id: own, TenantId: consts.DefaultTenantId, UserId: f.Actor, Username: actorName.String(), Status: 1, AlertReason: "both"},
			{Id: others[0], TenantId: consts.DefaultTenantId, UserId: f.User, Username: reused, Status: 1, AlertReason: "device"},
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
		alerts, err := NewLoginLogService().Alerts(background, model.LoginAlertInput{Page: 1, PageSize: 10})
		if err != nil {
			return err
		}
		if alerts.AccountCount != 1 || alerts.Total != 1 || alerts.BothCount != 1 || alerts.DeviceCount != 0 || len(alerts.Items) != 1 || alerts.Items[0].Id != own {
			return fmt.Errorf("a self scope must count and list only its own alerts, got %+v", alerts)
		}
		return nil
	})
}

func TestAuditLogsFollowAccountDepartmentsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		parent, child, err := bizfixture.InsertDeptTree(ctx, tx)
		if err != nil {
			return err
		}
		if err = bizfixture.SetActorDept(ctx, tx, f, parent); err != nil {
			return err
		}
		colleague, err := bizfixture.InsertGrantEffectUser(ctx, tx, parent)
		if err != nil {
			return err
		}
		subordinate, err := bizfixture.InsertGrantEffectUser(ctx, tx, child)
		if err != nil {
			return err
		}
		username := fmt.Sprintf("deptreview%d", f.Actor)
		for _, id := range []int64{f.Actor, colleague, subordinate, f.User} {
			if _, err = dao.SysLoginLog.Ctx(ctx).TX(tx).Data(do.SysLoginLog{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, UserId: id, Username: username, Status: 1, AlertReason: "location"}).Insert(); err != nil {
				return err
			}
			if _, err = dao.SysLog.Ctx(ctx).TX(tx).Data(do.SysLog{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, UserId: id, Username: username, Method: "POST", Url: "/api/v1/admin/tenant/update", TargetType: "tenant", TargetIds: gjson.New([]string{username}), Status: 1}).Insert(); err != nil {
				return err
			}
		}
		for _, tc := range []struct{ scope, want int }{{systemaccess.DataScopeSelf, 1}, {systemaccess.DataScopeDept, 2}, {systemaccess.DataScopeDeptAndChildren, 3}, {systemaccess.DataScopeAll, 4}} {
			if err = bizfixture.SetActorPermissions(ctx, tx, f, tc.scope, []string{"security:admin-alert:list", "security:login-log:list", "security:oper-log:list"}); err != nil {
				return err
			}
			alerts, err := NewLoginLogService().Alerts(ctx, model.LoginAlertInput{Username: username, Page: 1, PageSize: 1})
			if err != nil {
				return err
			}
			logs, err := NewLoginLogService().List(ctx, &model.LoginLogListInput{Username: username, Page: 1, PageSize: 10})
			if err != nil {
				return err
			}
			ops, err := NewOperLogService().List(ctx, &model.OperLogListInput{Username: username, Page: 1, PageSize: 10})
			if err != nil {
				return err
			}
			activities, err := NewOperLogService().TenantActivities(ctx, username)
			if err != nil {
				return err
			}
			if len(activities) != tc.want {
				t.Errorf("scope %d returned %d activities, want %d", tc.scope, len(activities), tc.want)
			}
			if alerts.Total != tc.want || alerts.AccountCount != tc.want || alerts.LocationCount != tc.want || len(alerts.Items) != 1 || logs.Total != tc.want || ops.Total != tc.want {
				t.Errorf("scope %d want %d accounts, alerts=%d accounts=%d location=%d login=%d operations=%d", tc.scope, tc.want, alerts.Total, alerts.AccountCount, alerts.LocationCount, logs.Total, ops.Total)
			}
		}
		if err = bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeSelf, []string{"security:admin-alert:list"}); err != nil {
			return err
		}
		role, err := bizfixture.ActorRoleID(ctx, tx, f)
		if err != nil {
			return err
		}
		if err = systemaccess.ReplaceRoleDeptIdsTx(ctx, tx, consts.DefaultTenantId, role, []int64{child}, f.Actor); err != nil {
			return err
		}
		// 本人加额外部门应包含下级部门账号，但不包含同事。调岗后历史记录也按新部门判断。
		for _, want := range []int{2, 1} {
			if want == 1 {
				if _, err = dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: subordinate}).Data(do.AdminUser{DeptId: parent}).Update(); err != nil {
					return err
				}
			}
			a, err := NewLoginLogService().Alerts(ctx, model.LoginAlertInput{Username: username, Page: 1, PageSize: 10})
			if err != nil {
				return err
			}
			if a.Total != want || a.AccountCount != want {
				t.Errorf("expected self and current extra department, got %d, want %d", a.Total, want)
			}
			for _, item := range a.Items {
				if item.AccountId != f.Actor && item.AccountId != subordinate {
					t.Error("unexpected account outside additional departments")
				}
			}
		}
		return nil
	})
}

func TestLoginLogReasonNeedsAlertGrantPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		username := fmt.Sprintf("alert_visibility_%d", f.Actor)
		if _, err := dao.SysLoginLog.Ctx(ctx).TX(tx).Data(do.SysLoginLog{TenantId: consts.DefaultTenantId, Id: snowflake.GenID(), UserId: f.Actor, Username: username, Status: 1, AlertReason: "device"}).Insert(); err != nil {
			return err
		}
		for _, grant := range []string{"security:member-alert:list", "security:admin-alert:list"} {
			if err := bizfixture.SetActorPermissions(ctx, tx, f, 1, []string{"security:login-log:list", grant}); err != nil {
				return err
			}
			svc := NewLoginLogService()
			in := &model.LoginLogListInput{Username: username, Page: 1, PageSize: 10}
			out, err := svc.List(ctx, in)
			if err != nil {
				return err
			}
			want := grant == "security:admin-alert:list"
			if len(out.Items) != 1 || (out.Items[0].AlertReason == "device") != want {
				t.Errorf("incorrect login log field visibility with %s", grant)
			}
			in.AlertReason = "device"
			if _, err = svc.List(ctx, in); (err == nil) != want {
				t.Errorf("incorrect login log filter access with %s: %v", grant, err)
			}
			if _, err = svc.Alerts(ctx, model.LoginAlertInput{Page: 1, PageSize: 10, Username: username}); (err == nil) != want {
				t.Errorf("incorrect alert list access with %s: %v", grant, err)
			}
		}
		// 具备异常权限也不能覆盖隐藏字段。隐藏 ID 时不计算账号数，其他统计仍可用。
		role, err := bizfixture.ActorRoleID(ctx, tx, f)
		if err != nil {
			return err
		}
		if err = bizfixture.SetRoleFieldPermissions(ctx, tx, role, "security:login-log.userId:hidden"); err != nil {
			return err
		}
		svc := NewLoginLogService()
		alertFilter := model.LoginAlertInput{Username: username, Page: 1, PageSize: 10}
		a, err := svc.Alerts(ctx, alertFilter)
		if err != nil {
			return err
		}
		if a.AccountCount != 0 || a.Total != 1 || a.DeviceCount != 1 {
			t.Error("hidden account ID must suppress only the account count")
		}
		if err = bizfixture.SetRoleFieldPermissions(ctx, tx, role, "security:login-log.alertReason:hidden"); err != nil {
			return err
		}
		if _, err = svc.Alerts(ctx, alertFilter); err == nil {
			t.Error("hidden reason must deny alert list")
		}
		if _, err = svc.List(ctx, &model.LoginLogListInput{Page: 1, PageSize: 10, AlertReason: "device"}); err == nil {
			t.Error("hidden reason must deny filtering")
		}
		return nil
	})
}

func TestAuditLogsStayInTenantForSharedAccountIDPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		other := fmt.Sprintf("audit_%d", f.Actor)
		if err := pgtest.CreateTenantTx(ctx, tx, other); err != nil {
			return err
		}
		// 两个租户的日志使用相同账号编号和快照，租户边界不能依赖编号是否全局唯一。
		for _, tenant := range []string{other, consts.DefaultTenantId} {
			if err := tenancy.SetTenantScopeTx(ctx, tx, tenant); err != nil {
				return err
			}
			if _, err := dao.SysLoginLog.Ctx(ctx).TX(tx).Data(do.SysLoginLog{Id: snowflake.GenID(), TenantId: tenant, UserId: f.Actor, Username: other, Status: 1, AlertReason: "device"}).Insert(); err != nil {
				return err
			}
			if _, err := dao.SysLog.Ctx(ctx).TX(tx).Data(do.SysLog{Id: snowflake.GenID(), TenantId: tenant, UserId: f.Actor, Username: other, Method: "POST", Url: "/api/v1/admin/user/update", Status: 1}).Insert(); err != nil {
				return err
			}
		}
		for _, scope := range []int{systemaccess.DataScopeSelf, systemaccess.DataScopeAll} {
			if err := bizfixture.SetActorPermissions(ctx, tx, f, scope, []string{"security:admin-alert:list", "security:login-log:list", "security:oper-log:list"}); err != nil {
				return err
			}
			alerts, err := NewLoginLogService().Alerts(ctx, model.LoginAlertInput{Username: other, Page: 1, PageSize: 10})
			if err != nil {
				return err
			}
			login, err := NewLoginLogService().List(ctx, &model.LoginLogListInput{Username: other, Page: 1, PageSize: 10})
			if err != nil {
				return err
			}
			ops, err := NewOperLogService().List(ctx, &model.OperLogListInput{Username: other, Page: 1, PageSize: 10})
			if err != nil {
				return err
			}
			if alerts.Total != 1 || alerts.DeviceCount != 1 || login.Total != 1 || ops.Total != 1 {
				t.Errorf("incorrect per-tenant totals for scope %d", scope)
			}
		}
		return nil
	})
}
