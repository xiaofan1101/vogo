package platform

import (
	"context"

	v1 "vogo/api/admin/platform"
	"vogo/internal/service"
)

var PlatformAudit = cPlatformAudit{}

type cPlatformAudit struct{}

// List 获取平台审计日志
func (c *cPlatformAudit) List(ctx context.Context, req *v1.PlatformAuditListReq) (res *v1.PlatformAuditListRes, err error) {
	return service.Audit().List(ctx, req)
}
