package auditlog

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/listfilter"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 按模块筛选操作日志：只列出选中模块的记录，操作名称里碰巧带着这个模块名的其他模块记录不算。
func TestOperationLogListFiltersByModulePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"security:oper-log:list"}); err != nil {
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

		list, err := NewOperLogService().ListTx(ctx, tx, consts.DefaultTenantId, &model.OperLogListInput{Page: 1, PageSize: 20, Module: "role", Username: username})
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

// 多个历史用户名的记录交错且时间相同时，按模块和用户名筛选的分页不丢不重，升序和隐藏字段也按同样条件处理。
func TestOperationLogModuleUsernamePagesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"security:oper-log:list"}); err != nil {
			return err
		}
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.Actor})
		prefix := fmt.Sprintf("audit_%d", snowflake.GenID())
		title, params := OperationLogTitle("role", "edit")
		var ids []int64
		add := func(name string) error {
			id := snowflake.GenID()
			_, err := dao.SysLog.Ctx(ctx).TX(tx).Data(do.SysLog{
				Id: id, TenantId: consts.DefaultTenantId, UserId: f.Actor, Username: name, Title: title,
				TextParams: OperationLogTitleParams(params), CreatedAt: gtime.New("2026-03-01T10:00:00Z"),
			}).Insert()
			ids = append(ids, id)
			return err
		}
		for _, suffix := range []string{"A", "b", "A", "c", "b", "c"} {
			if err := add(prefix + suffix); err != nil {
				return err
			}
		}
		keyword := prefix
		check := func(ctx context.Context, page, total int, want ...int64) error {
			list, err := NewOperLogService().ListTx(ctx, tx, consts.DefaultTenantId, &model.OperLogListInput{
				Module: "role", Username: keyword, Page: page, PageSize: 2,
			})
			if err != nil {
				return err
			}
			got := make([]int64, 0, len(list.Items))
			for _, item := range list.Items {
				got = append(got, item.Id)
			}
			if list.Total != total || !slices.Equal(got, want) {
				return fmt.Errorf("page %d: total %d, IDs %v, want %d and %v", page, list.Total, got, total, want)
			}
			return nil
		}
		if err := check(ctx, 2, 6, ids[3], ids[2]); err != nil {
			return err
		}
		asc, err := listfilter.WithSort(ctx, "operLog", "createdAt", "asc")
		if err != nil {
			return err
		}
		if err := check(asc, 2, 6, ids[2], ids[3]); err != nil {
			return err
		}
		for _, field := range []string{"title", "username"} {
			hidden := fieldpolicy.With(ctx, fieldpolicy.Policy{"security:oper-log." + field: "hidden"}, "security:oper-log")
			if err := check(hidden, 1, 0); err != nil {
				return err
			}
		}
		for _, suffix := range []string{"d", "e"} {
			if err := add(prefix + suffix); err != nil {
				return err
			}
		}
		return check(ctx, 1, 8, ids[7], ids[6])
	})
}
