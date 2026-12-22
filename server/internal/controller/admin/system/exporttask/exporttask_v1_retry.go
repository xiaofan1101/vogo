package exporttask

import (
	"context"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/api/admin/system/exporttask/v1"
	"vogo/internal/consts"
)

func (c *ControllerV1) Retry(ctx context.Context, req *v1.RetryReq) (*v1.RetryRes, error) {
	sessionVersion := ghttp.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeySessionVersion).Int64()
	return &v1.RetryRes{}, c.exportTaskSvc.BatchRetry(ctx, req.Ids, sessionVersion)
}
