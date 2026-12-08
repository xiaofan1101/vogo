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
	"vogo/internal/library/operlog"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 操作日志按操作对象编号精确筛选；记着操作对象和变更前后的日志不能手动删除或清空，只按保留天数自动清理。
func TestOperationLogTargetFilterAndProtectedChangesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"monitor:oper-log:list", "monitor:oper-log:delete"}); err != nil {
			return err
		}
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.Actor})
		username := fmt.Sprintf("target_filter_%d", snowflake.GenID())
		target := fmt.Sprintf("acme%d", snowflake.GenID())
		insert := func(changes ...operlog.Change) (int64, error) {
			id := snowflake.GenID()
			row := do.SysLog{Id: id, TenantId: consts.DefaultTenantId, UserId: f.Actor, Username: username, Method: "POST", Url: "/api/v1/admin/platform/tenant/status", Status: 1}
			if len(changes) > 0 {
				row.ChangeDetail, row.TargetType, row.TargetIds = gjson.New(changes), changes[0].Type, gjson.New(operlog.TargetIds(changes))
			}
			_, err := dao.SysLog.Ctx(ctx).TX(tx).Data(row).Insert()
			return id, err
		}
		changed, err := insert(operlog.Change{Type: "tenant", Id: "other", Action: "status"}, operlog.Change{Type: "tenant", Id: target, Action: "status"})
		if err != nil {
			return err
		}
		lookalike, err := insert(operlog.Change{Type: "tenant", Id: target + "x", Action: "status"})
		if err != nil {
			return err
		}
		plain, err := insert()
		if err != nil {
			return err
		}

		list, err := OperLog().ListTx(ctx, tx, consts.DefaultTenantId, &model.OperLogListInput{Page: 1, PageSize: 20, Target: target, Username: username})
		if err != nil {
			return err
		}
		if list.Total != 1 || list.Items[0].Id != changed || !slices.Equal(list.Items[0].TargetIds, []string{"other", target}) || list.Items[0].ChangeDetail == "" {
			return fmt.Errorf("target filter = %+v, want only the log that changed %s", list.Items, target)
		}

		if err := OperLog().Delete(ctx, []int64{changed, lookalike, plain}); err != nil {
			return err
		}
		remaining, err := dao.SysLog.Ctx(ctx).TX(tx).Where(do.SysLog{TenantId: consts.DefaultTenantId, Username: username}).Fields("id").Array()
		if err != nil {
			return err
		}
		kept := make([]int64, 0, len(remaining))
		for _, id := range remaining {
			kept = append(kept, id.Int64())
		}
		slices.Sort(kept)
		want := []int64{changed, lookalike}
		slices.Sort(want)
		if !slices.Equal(kept, want) {
			return fmt.Errorf("after delete kept %v, want only the logs with changes %v", kept, want)
		}
		return nil
	})
}
