package online

import (
	"context"

	"vogo/api/admin/monitor/online/v1"
)

// GetList 获取在线用户列表
func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	output, err := c.onlineSvc.List(ctx)
	if err != nil {
		return nil, err
	}
	return mapOnlineListOutput(output), nil
}
