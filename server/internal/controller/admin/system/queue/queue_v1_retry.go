package queue

import (
	"context"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/api/admin/system/queue/v1"
	"vogo/internal/consts"
)

func (c *ControllerV1) Retry(ctx context.Context, req *v1.RetryReq) (*v1.RetryRes, error) {
	return &v1.RetryRes{}, c.queueOpsSvc.Retry(ctx, req.Queue, req.Ids, ghttp.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeySessionVersion).Int64())
}
