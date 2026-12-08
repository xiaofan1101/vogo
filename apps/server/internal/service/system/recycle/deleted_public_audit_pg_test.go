package recycle

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility/snowflake"
)

// 回收站恢复或清除套餐、配额、订阅，与在租户管理里直接修改一样把操作对象交给操作日志：每条数据一个操作对象，
// 请求成功时写进本次请求的日志，这类日志不能手动删除。
func TestDeletedPublicResourceChangesAreHandedToTheOperationLogPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		id := fmt.Sprintf("pkg_%d", snowflake.GenID())
		if _, err := dao.TenantPackage.Ctx(ctx).TX(tx).Data(do.TenantPackage{Id: id, Name: "audited package", Code: id, Status: 1, CreatedBy: f.Actor, DeletedAt: gtime.Now()}).Insert(); err != nil {
			return err
		}
		input := &model.DeletedDataMutationInput{Resource: "tenant:package", Keys: []string{id}}
		if err := DeletedData().Restore(ctx, input); err != nil {
			return err
		}
		if _, err := tx.Ctx(ctx).Exec(`UPDATE public.tenant_package SET deleted_at=now() WHERE id=$1`, id); err != nil {
			return err
		}
		if err := DeletedData().Purge(ctx, input); err != nil {
			return err
		}
		changes := f.OperationLog.Changes()
		if len(changes) != 2 {
			return fmt.Errorf("changes = %+v, want the restore and the purge", changes)
		}
		for index, action := range []string{"restore", "purge"} {
			if change := changes[index]; change.Type != "deleted_data" || change.Action != action || change.Id != "tenant_package:"+id {
				return fmt.Errorf("the %s of a platform resource = %+v, want it handed to the operation log", action, change)
			}
		}
		return nil
	})
}
