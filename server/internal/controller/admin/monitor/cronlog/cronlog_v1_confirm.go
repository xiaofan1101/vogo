package cronlog

import (
	"context"

	"vogo/api/admin/monitor/cronlog/v1"
)

// Confirm 人工确认结果未知的执行
func (c *ControllerV1) Confirm(ctx context.Context, req *v1.ConfirmReq) (*v1.ConfirmRes, error) {
	return &v1.ConfirmRes{}, c.cronSvc.BatchConfirmLog(ctx, req.Ids, req.Result == "succeeded", req.Remark)
}
