package admin

import (
	"context"

	v1 "vogo/api/admin/v1"
	"vogo/internal/service"
)

var Monitor = cMonitor{}

type cMonitor struct{}

// GetServerInfo 获取服务器信息
func (c *cMonitor) GetServerInfo(ctx context.Context, req *v1.ServerInfoReq) (res *v1.ServerInfoRes, err error) {
	return service.Monitor().GetServerInfo(ctx)
}
