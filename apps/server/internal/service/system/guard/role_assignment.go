package guard

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	tenantruntime "vogo/internal/service/tenant/runtime"
)

func EnsureUserQuotaAvailableTx(ctx context.Context, tx gdb.TX, tenantID string, count int64) error {
	row, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Where(do.Tenant{Id: tenantID}).Fields("id").LockUpdate().One()
	if err != nil {
		return err
	}
	if row.IsEmpty() {
		return inputerror.Invalid("user.tenant_unavailable")
	}
	return tenantRuntimeSvc.EnsureQuotaAvailable(ctx, tenantID, "max_users", count)
}

func EnsureTenantRoleIdsAssignable(ctx context.Context, tenantId string, roleIds []int64) error {
	if len(roleIds) == 0 {
		return nil
	}
	values, err := dao.AdminRole.Ctx(ctx).
		Fields("id").
		Where(do.AdminRole{TenantId: tenantId}).
		WhereIn("id", roleIds).
		Order("id ASC").
		LockUpdate().
		Array()
	if err != nil {
		return err
	}
	allowed := make([]int64, 0, len(values))
	for _, value := range values {
		allowed = append(allowed, value.Int64())
	}
	if !systemaccess.RequestedIDsAllowed(roleIds, allowed) {
		return inputerror.New(consts.CodeNoPermission, "user.roles_not_assignable")
	}
	return nil
}

func LoadUserRoleIds(ctx context.Context, tenantId string, userId int64) ([]int64, error) {
	values, err := dao.AdminUserRole.Ctx(ctx).
		Fields("role_id").
		Where(do.AdminUserRole{TenantId: tenantId, UserId: userId}).
		Array()
	if err != nil {
		return nil, err
	}
	roleIds := make([]int64, 0, len(values))
	for _, value := range values {
		roleIds = append(roleIds, value.Int64())
	}
	return roleIds, nil
}

var tenantRuntimeSvc = tenantruntime.New()
