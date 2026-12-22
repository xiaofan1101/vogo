package identity

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	systemaccess "vogo/internal/service/system/access"
)

// OrganizationUnits 返回身份源的组织单元映射，只包含映射到操作人数据范围内部门的单元（见 identityOrgUnitsInScope）。
func (s *Service) OrganizationUnits(ctx context.Context, id int64) ([]model.IdentityOrgUnit, error) {
	if err := identityPermission(ctx, "list"); err != nil {
		return nil, err
	}
	out := []model.IdentityOrgUnit{}
	err := tenancy.WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		if _, err := sourceTx(ctx, tx, id, false); err != nil {
			return err
		}
		scope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
		if err != nil {
			return err
		}
		// 连上本地部门带出名称，页面不用为了显示名称去读租户的全部部门。
		query := dao.AdminIdentityOrgUnit.Ctx(ctx).TX(tx).As("o").Where("o.tenant_id", bizctx.TenantID(ctx)).Where("o.source_id", id).
			LeftJoin("admin_dept d", "d.tenant_id=o.tenant_id AND d.id=o.dept_id AND d.deleted_at IS NULL")
		return identityOrgUnitsInScope(query, scope).Fields("o.external_id, o.parent_external_id, o.external_name, o.dept_id, COALESCE(d.name, '') AS dept_name, o.status").Order("o.external_id").Limit(20000).Scan(&out)
	})
	return out, err
}
