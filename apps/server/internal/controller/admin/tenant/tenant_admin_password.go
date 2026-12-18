package tenant

import (
	"context"

	v1 "vogo/api/admin/tenant"
	"vogo/internal/service/system/protection"
	tenantservice "vogo/internal/service/tenant"
)

// Admins 列出可重置密码的租户管理员。
func (c *cTenant) Admins(ctx context.Context, req *v1.TenantAdminListReq) (res *v1.TenantAdminListRes, err error) {
	output, err := tenantservice.Tenant().AdminCandidates(ctx, req.TenantId)
	if err != nil {
		return nil, err
	}
	res = &v1.TenantAdminListRes{Items: make([]v1.TenantAdminItem, 0, len(output.Items)), FallbackAll: output.FallbackAll}
	for _, item := range output.Items {
		res.Items = append(res.Items, v1.TenantAdminItem{UserId: item.UserID, Username: item.Username, RealName: item.RealName,
			Status: item.Status, IsTenantAdmin: item.IsTenantAdmin})
	}
	return res, nil
}

// ResetAdminPassword 为租户管理员生成只显示一次的临时密码。
func (c *cTenant) ResetAdminPassword(ctx context.Context, req *v1.TenantAdminPasswordResetReq) (res *v1.TenantAdminPasswordResetRes, err error) {
	ctx, verifyErr := protection.Confirm(ctx, req.OperatorPassword)
	if verifyErr != nil {
		return nil, verifyErr
	}
	output, err := tenantservice.Tenant().ResetAdminPassword(ctx, req.TenantId, req.UserId, req.ClearIpAllowlist)
	if err != nil {
		return nil, err
	}
	return &v1.TenantAdminPasswordResetRes{UserId: output.UserID, Username: output.Username, TemporaryPassword: output.TemporaryPassword, MfaCleared: output.MfaCleared, IpAllowlistCleared: output.IPAllowlistCleared}, nil
}
