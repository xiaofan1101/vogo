package exporttask

import (
	"context"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/api/admin/system/exporttask/v1"
	"vogo/internal/consts"
	"vogo/internal/model"
)

func (c *ControllerV1) Preview(ctx context.Context, req *v1.PreviewReq) (*v1.PreviewRes, error) {
	r := ghttp.RequestFromCtx(ctx)
	total, confirm, err := c.exportTaskSvc.Preview(ctx, &model.ExportTaskCreateInput{ExportType: req.ExportType, Query: req.Query, ActorUserId: r.GetCtxVar(consts.CtxKeyUserId).Int64(), ActorSessionVersion: r.GetCtxVar(consts.CtxKeySessionVersion).Int64()})
	if err != nil {
		return nil, err
	}
	return &v1.PreviewRes{Total: total, ConfirmRequired: confirm}, nil
}
