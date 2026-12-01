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
	"vogo/utility"
)

// 修复前回收站恢复或清除套餐、配额、订阅不写平台审计，只留下可被清空的操作日志；
// 在租户管理里直接改同样的数据会写平台审计。现在回收站对平台资源的恢复和清除在同一事务里写平台审计。
func TestDeletedPublicResourceChangesArePlatformAuditedPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		id := fmt.Sprintf("pkg_%d", utility.GenID())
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
		for _, action := range []string{"restore", "purge"} {
			count, err := dao.PlatformAuditLog.Ctx(ctx).TX(tx).Where(do.PlatformAuditLog{Module: "deleted_data", Action: action, TargetId: "tenant_package:" + id}).Count()
			if err != nil {
				return err
			}
			if count != 1 {
				return fmt.Errorf("the %s of a platform resource must write one platform audit record, got %d", action, count)
			}
		}
		return nil
	})
}
