package callback

import (
	"context"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/api/admin/commerce/callback/v1"
)

func (c *ControllerV1) AlipayCallback(ctx context.Context, req *v1.AlipayCallbackReq) (res *v1.AlipayCallbackRes, err error) {
	r := ghttp.RequestFromCtx(ctx)
	if err := c.commerceSvc.AlipayCallback(r.GetCtx(), r.GetFormMapStrStr()); err != nil {
		logOfficialPaymentCallbackError(ctx, "alipay", err)
		r.Response.Status = 400
		r.Response.Write("fail")
		return nil, nil
	}
	r.Response.Write("success")
	return nil, nil
}
