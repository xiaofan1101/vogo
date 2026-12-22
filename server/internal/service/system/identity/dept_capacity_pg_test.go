package identity

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/directory"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemaccess "vogo/internal/service/system/access"
	systemorg "vogo/internal/service/system/org"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// fillTenantDeptsTx 用顶级部门把当前租户的未删除部门补到 total 个。
func fillTenantDeptsTx(ctx context.Context, tx gdb.TX, total int) error {
	current, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: bizctx.TenantID(ctx)}).Count()
	if err != nil {
		return err
	}
	if current > total {
		return fmt.Errorf("tenant already has %d departments, more than %d", current, total)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO admin_dept (id, tenant_id, name, level, tree_path, created_by)
		SELECT $1::bigint + n, $2, '容量部门' || ($1::bigint + n), 1, '0/', 0 FROM generate_series(1, $3::int) AS n`,
		snowflake.GenID(), bizctx.TenantID(ctx), total-current)
	return err
}

func isDeptCapacityError(err error) bool {
	return err != nil && gerror.Code(err).Code() == consts.CodeParamInvalid && strings.Contains(err.Error(), "部门数已达上限")
}

// 修复前部门数没有上限：手工新建和身份源同步可以把部门做到任意多，部门列表一次返回整棵树，开销随之无界增长。
// 上限按未删除的部门计，正好到上限可以，超出时新建和同步都被拒绝。
func TestTenantDeptCountIsCappedPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:dept:add"}); err != nil {
			return err
		}
		if err := fillTenantDeptsTx(ctx, tx, systemorg.MaxTenantDepts-1); err != nil {
			return err
		}
		last := &model.DeptCreateInput{Name: fmt.Sprintf("最后一个部门%d", snowflake.GenID()), Status: 1}
		if err := systemorg.NewDeptService().Create(ctx, last); err != nil {
			return fmt.Errorf("the department that reaches the cap must be created, got %v", err)
		}
		over := &model.DeptCreateInput{Name: fmt.Sprintf("超出上限%d", snowflake.GenID()), Status: 1}
		if err := systemorg.NewDeptService().Create(ctx, over); !isDeptCapacityError(err) {
			return fmt.Errorf("a department over the cap must be rejected, got %v", err)
		}

		tenant := bizctx.TenantID(ctx)
		source := entity.AdminIdentitySource{Id: snowflake.GenID(), TenantId: tenant, Kind: "ldap", Name: "容量目录", Status: 1, Version: 1, StaleSeconds: 600}
		if err := pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: source.Id, TenantId: tenant, Kind: source.Kind, Name: source.Name, Settings: gjson.New(map[string]any{})}).Insert()); err != nil {
			return err
		}
		snap := directory.Snapshot{Departments: []directory.Department{{ID: "a", Name: "研发"}}}
		if _, err := applyIdentityDepartmentsTx(ctx, tx, &source, snap, nil); !isDeptCapacityError(err) {
			return fmt.Errorf("a directory sync over the cap must be rejected, got %v", err)
		}
		return nil
	})
}
