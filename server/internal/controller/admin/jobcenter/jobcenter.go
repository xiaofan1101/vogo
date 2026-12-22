package jobcenter

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
)

func CurrentUserID(ctx context.Context) int64 {
	if request := g.RequestFromCtx(ctx); request != nil {
		return request.GetCtxVar(consts.CtxKeyUserId).Int64()
	}
	return 0
}
