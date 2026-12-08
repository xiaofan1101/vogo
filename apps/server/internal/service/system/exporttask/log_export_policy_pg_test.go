package exporttask

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility/snowflake"
)

// 隐藏了登录 IP 的角色不能用 IP 做导出筛选，否则可按导出行数推断出隐藏值；列表接口对同样的筛选也会拒绝。
func TestLogExportRejectsFiltersOnHiddenFieldsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, 1, []string{"monitor:login-log:list", "monitor:oper-log:list", "system:export:create"}); err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).
			Where("id IN (?)", dao.AdminUserRole.Ctx(ctx).TX(tx).Fields("role_id").Where(do.AdminUserRole{TenantId: consts.DefaultTenantId, UserId: f.Actor})).
			Data(do.AdminRole{FieldPermissions: gjson.New([]string{"monitor:login-log.ip:hidden", "monitor:oper-log.username:hidden"})}).Update(); err != nil {
			return err
		}
		if err := systemsession.BumpAdminSessionVersionTx(ctx, tx, consts.DefaultTenantId, f.Actor); err != nil {
			return err
		}
		version, err := systemsession.CurrentSessionVersionTx(ctx, tx, consts.DefaultTenantId, "admin", f.Actor)
		if err != nil {
			return err
		}
		envelope := exportTaskEnvelope{ActorUserId: f.Actor, ActorSessionVersion: version}

		_, err = exportLoginLogPage(ctx, envelope, "", &model.LoginLogListInput{Page: 1, PageSize: 10, Ip: "10.1."})
		if !isFieldDenied(err) {
			return fmt.Errorf("a hidden IP filter must be rejected, got %v", err)
		}
		_, err = exportOperLogPage(ctx, envelope, "", &model.OperLogListInput{Page: 1, PageSize: 10, Username: "adm"})
		if !isFieldDenied(err) {
			return fmt.Errorf("a hidden username filter must be rejected, got %v", err)
		}
		if _, err := exportLoginLogPage(ctx, envelope, "", &model.LoginLogListInput{Page: 1, PageSize: 10}); err != nil {
			return fmt.Errorf("an export without hidden filters must run, got %v", err)
		}
		return nil
	})
}

func isFieldDenied(err error) bool {
	return err != nil && strings.Contains(err.Error(), "无权访问或修改所选字段")
}

// 日志按时间倒序分页导出，导出期间新写入的日志会把后面的页整体后移，造成重复行；没有结束时间时以导出开始时刻为界。
func TestLogExportPagesStopAtTheExportStartPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, 1, []string{"monitor:login-log:list", "system:export:create"}); err != nil {
			return err
		}
		if err := systemsession.BumpAdminSessionVersionTx(ctx, tx, consts.DefaultTenantId, f.Actor); err != nil {
			return err
		}
		version, err := systemsession.CurrentSessionVersionTx(ctx, tx, consts.DefaultTenantId, "admin", f.Actor)
		if err != nil {
			return err
		}
		envelope := exportTaskEnvelope{ActorUserId: f.Actor, ActorSessionVersion: version}
		username := fmt.Sprintf("snapshot_%d", snowflake.GenID())
		started := time.Now()
		earlier, later := snowflake.GenID(), snowflake.GenID()
		for id, at := range map[int64]time.Time{earlier: started.Add(-time.Minute), later: started.Add(time.Minute)} {
			if _, err := dao.SysLoginLog.Ctx(ctx).TX(tx).Data(do.SysLoginLog{Id: id, TenantId: consts.DefaultTenantId, Username: username, Status: 1, LoginTime: gtime.New(at)}).Insert(); err != nil {
				return err
			}
		}
		result, err := exportLoginLogPage(ctx, envelope, exportSnapshotEnd(started), &model.LoginLogListInput{Page: 1, PageSize: 10, Username: username})
		if err != nil {
			return err
		}
		if result.Total != 1 || len(result.Items) != 1 || result.Items[0].Id != earlier {
			return fmt.Errorf("logs written after the export started must be left out, got total=%d", result.Total)
		}
		return nil
	})
}
