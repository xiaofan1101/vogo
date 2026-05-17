package admin

import (
	"context"

	v1 "vogo/api/admin/v1"
	"vogo/internal/service"
)

var TenantPublic = cTenantPublic{}

type cTenantPublic struct{}

// Config 获取租户公开配置
func (c *cTenantPublic) Config(ctx context.Context, req *v1.TenantPublicConfigReq) (res *v1.TenantPublicConfigRes, err error) {
	return service.Tenant().PublicConfig(ctx, req)
}
