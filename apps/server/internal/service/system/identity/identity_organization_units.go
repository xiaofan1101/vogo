package identity

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
)

// OrganizationUnits 返回身份源的组织单元映射，只包含映射到操作人数据范围内部门的单元（见 identityOrgUnitsInScope）。
func (s *sIdentitySource) OrganizationUnits(ctx context.Context, id int64) ([]model.IdentityOrgUnit, error) {
	if err := identityPermission(ctx, "list"); err != nil {
		return nil, err
	}
	out := []model.IdentityOrgUnit{}
	err := tenancy.Service().WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		if _, err := sourceTx(ctx, tx, id, false); err != nil {
			return err
		}
		scope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
		if err != nil {
			return err
		}
		query := dao.AdminIdentityOrgUnit.Ctx(ctx).TX(tx).Where(do.AdminIdentityOrgUnit{TenantId: bizctx.TenantID(ctx), SourceId: id})
		return identityOrgUnitsInScope(query, scope).Fields("external_id,parent_external_id,external_name,dept_id,status").Order("external_id").Limit(20000).Scan(&out)
	})
	return out, err
}
