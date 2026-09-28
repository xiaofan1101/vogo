package system

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/tenancy"
)

func (s *sIdentitySource) OrganizationUnits(ctx context.Context, id int64) ([]model.IdentityOrgUnit, error) {
	if err := identityPermission(ctx, "list"); err != nil {
		return nil, err
	}
	out := []model.IdentityOrgUnit{}
	err := tenancy.Service().WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		if _, err := sourceTx(ctx, tx, id, false); err != nil {
			return err
		}
		return dao.AdminIdentityOrgUnit.Ctx(ctx).TX(tx).Where(do.AdminIdentityOrgUnit{TenantId: bizctx.TenantID(ctx), SourceId: id}).Fields("external_id,parent_external_id,external_name,dept_id,status").Order("external_id").Limit(20000).Scan(&out)
	})
	return out, err
}
