package exporttask

import (
	"context"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/api/admin/system/exporttask/v1"
	"vogo/internal/consts"
	"vogo/internal/model"
)

func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (*v1.CreateRes, error) {
	r := ghttp.RequestFromCtx(ctx)
	id, err := c.exportTaskSvc.Create(ctx, &model.ExportTaskCreateInput{ExportType: req.ExportType, Query: req.Query, Confirmed: req.Confirmed,
		ActorUserId: r.GetCtxVar(consts.CtxKeyUserId).Int64(), ActorSessionVersion: r.GetCtxVar(consts.CtxKeySessionVersion).Int64()})
	return &v1.CreateRes{Id: id}, err
}
