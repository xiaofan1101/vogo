package monitor

import (
	"context"

	"vogo/api/admin/monitor/monitor/v1"
)

// ServerInfo 获取服务器信息
func (c *ControllerV1) ServerInfo(ctx context.Context, req *v1.ServerInfoReq) (res *v1.ServerInfoRes, err error) {
	output, err := c.monitorSvc.GetServerInfo(ctx)
	if err != nil {
		return nil, err
	}
	return mapServerInfoOutput(output), nil
}
