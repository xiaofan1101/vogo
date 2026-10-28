package exporttask

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemservice "vogo/internal/service/system"
	"vogo/internal/testutil/bizfixture"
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
		if err := systemservice.BumpAdminSessionVersionTx(ctx, tx, consts.DefaultTenantId, f.Actor); err != nil {
			return err
		}
		version, err := systemservice.CurrentSessionVersionTx(ctx, tx, consts.DefaultTenantId, "admin", f.Actor)
		if err != nil {
			return err
		}
		envelope := exportTaskEnvelope{ActorUserId: f.Actor, ActorSessionVersion: version}

		_, err = exportLoginLogPage(ctx, envelope, 1, &model.LoginLogListInput{Page: 1, PageSize: 10, Ip: "10.1."})
		if !isFieldDenied(err) {
			return fmt.Errorf("a hidden IP filter must be rejected, got %v", err)
		}
		_, err = exportOperLogPage(ctx, envelope, 1, &model.OperLogListInput{Page: 1, PageSize: 10, Username: "adm"})
		if !isFieldDenied(err) {
			return fmt.Errorf("a hidden username filter must be rejected, got %v", err)
		}
		if _, err := exportLoginLogPage(ctx, envelope, 1, &model.LoginLogListInput{Page: 1, PageSize: 10}); err != nil {
			return fmt.Errorf("an export without hidden filters must run, got %v", err)
		}
		return nil
	})
}

func isFieldDenied(err error) bool {
	return err != nil && strings.Contains(err.Error(), "无权访问或修改所选字段")
}
