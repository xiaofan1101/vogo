package notice

import (
	"context"

	"vogo/api/admin/system/notice/v1"
)

// GetList 获取通知公告列表
func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	output, err := c.noticeSvc.ListWithStats(ctx, mapNoticeListInput(req))
	if err != nil {
		return nil, err
	}
	return mapNoticeListOutput(output), nil
}
