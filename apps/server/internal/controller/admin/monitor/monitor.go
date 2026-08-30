package monitor

import (
	"context"

	v1 "vogo/api/admin/monitor"
	"vogo/internal/service"
)

var Monitor = cMonitor{}

type cMonitor struct{}

// GetServerInfo 获取服务器信息
func (c *cMonitor) GetServerInfo(ctx context.Context, req *v1.ServerInfoReq) (res *v1.ServerInfoRes, err error) {
	output, err := service.Monitor().GetServerInfo(ctx)
	if err != nil {
		return nil, err
	}
	return mapServerInfoOutput(output), nil
}
