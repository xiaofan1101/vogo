package callback

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/safelog"
)

func logOfficialPaymentCallbackError(ctx context.Context, provider string, err error) {
	g.Log().Errorf(ctx, "支付官方回调处理失败 traceId=%s provider=%s error=%s",
		bizctx.TraceID(ctx), provider, safelog.DiagnosticError(err))
}
