package recycle

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemorg "vogo/internal/service/system/org"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility/snowflake"
)

// 回收站里的部门不计入部门上限：修复前恢复部门不检查上限，删一批、补满、再恢复，就能把部门数做到上限以上。
func TestDeletedDeptRestoreRespectsTheTenantDeptCapPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		id := snowflake.GenID()
		if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{Id: id, TenantId: consts.DefaultTenantId, Name: fmt.Sprintf("恢复上限%d", id), Level: 1, TreePath: "0/", CreatedBy: f.Actor}).Insert(); err != nil {
			return err
		}
		if err := systemorg.Dept().Delete(ctx, []int64{id}); err != nil {
			return err
		}
		current, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: consts.DefaultTenantId}).Count()
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO admin_dept (id, tenant_id, name, level, tree_path, created_by)
			SELECT $1::bigint + n, 'default', '容量部门' || ($1::bigint + n), 1, '0/', 0 FROM generate_series(1, $2::int) AS n`,
			snowflake.GenID(), systemorg.MaxTenantDepts-current); err != nil {
			return err
		}
		err = DeletedData().Restore(ctx, &model.DeletedDataMutationInput{Resource: "system:dept", Ids: []int64{id}})
		if err == nil || gerror.Code(err).Code() != consts.CodeParamInvalid || !strings.Contains(err.Error(), "部门数已达上限") {
			return fmt.Errorf("restoring a department over the cap must be rejected, got %v", err)
		}
		return nil
	})
}
