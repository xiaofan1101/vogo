package tenant

import (
	"context"

	v1 "vogo/api/admin/tenant"
	tenantruntime "vogo/internal/service/tenant/runtime"
)

var TenantPublic = cTenantPublic{}

type cTenantPublic struct{}

// Config 获取租户公开配置
func (c *cTenantPublic) Config(ctx context.Context, req *v1.TenantPublicConfigReq) (res *v1.TenantPublicConfigRes, err error) {
	output, err := tenantruntime.Service().PublicConfig(ctx, tenantPublicConfigInput(req))
	if err != nil {
		return nil, err
	}
	return tenantPublicConfigResponse(output), nil
}
