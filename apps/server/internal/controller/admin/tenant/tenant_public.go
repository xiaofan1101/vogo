package tenant

import (
	"context"

	v1 "vogo/api/admin/tenant"
	"vogo/internal/service"
)

var TenantPublic = cTenantPublic{}

type cTenantPublic struct{}

// Config 获取租户公开配置
func (c *cTenantPublic) Config(ctx context.Context, req *v1.TenantPublicConfigReq) (res *v1.TenantPublicConfigRes, err error) {
	output, err := service.Tenant().PublicConfig(ctx, tenantPublicConfigInput(req))
	if err != nil {
		return nil, err
	}
	return tenantPublicConfigResponse(output), nil
}
