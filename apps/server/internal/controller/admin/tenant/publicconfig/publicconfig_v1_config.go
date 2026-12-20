package publicconfig

import (
	"context"

	"vogo/api/admin/tenant/publicconfig/v1"
)

// Config 获取租户公开配置
func (c *ControllerV1) Config(ctx context.Context, req *v1.ConfigReq) (res *v1.ConfigRes, err error) {
	output, err := c.tenantRuntimeSvc.PublicConfig(ctx, tenantPublicConfigInput(req))
	if err != nil {
		return nil, err
	}
	return tenantPublicConfigResponse(output), nil
}
