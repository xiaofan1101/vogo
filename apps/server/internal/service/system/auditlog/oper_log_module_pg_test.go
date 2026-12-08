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

// 按模块筛选操作日志：只列出选中模块的记录，操作名称里碰巧带着这个模块名的其他模块记录不算。
func TestOperationLogListFiltersByModulePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"monitor:oper-log:list"}); err != nil {
			return err
		}
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.Actor})
		username := fmt.Sprintf("module_filter_%d", snowflake.GenID())
		insert := func(module, action string) (int64, error) {
			id := snowflake.GenID()
			title, params := OperationLogTitle(module, action)
			_, err := dao.SysLog.Ctx(ctx).TX(tx).Data(do.SysLog{
				Id: id, TenantId: consts.DefaultTenantId, UserId: f.Actor, Username: username,
				Title: title, TextParams: OperationLogTitleParams(params), Method: "POST", Url: "/admin/" + module + "/" + action, Status: 1,
			}).Insert()
			return id, err
		}
		roleEdit, err := insert("role", "edit")
		if err != nil {
			return err
		}
		roleDelete, err := insert("role", "delete")
		if err != nil {
			return err
		}
		// 操作这一段写成 role 的用户模块记录：按模块筛选时不能被当成角色管理。
		if _, err := insert("user", "role"); err != nil {
			return err
		}

		list, err := OperLog().ListTx(ctx, tx, consts.DefaultTenantId, &model.OperLogListInput{Page: 1, PageSize: 20, Module: "role", Username: username})
		if err != nil {
			return err
		}
		got := make([]int64, 0, len(list.Items))
		for _, item := range list.Items {
			got = append(got, item.Id)
		}
		slices.Sort(got)
		want := []int64{roleEdit, roleDelete}
		slices.Sort(want)
		if list.Total != len(want) || !slices.Equal(got, want) {
			return fmt.Errorf("module filter = %v (total %d), want only the role records %v", got, list.Total, want)
		}
		return nil
	})
}
