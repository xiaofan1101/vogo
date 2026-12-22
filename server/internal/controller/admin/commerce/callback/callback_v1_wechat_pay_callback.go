package callback

import (
	"context"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/api/admin/commerce/callback/v1"
)

func (c *ControllerV1) WechatPayCallback(ctx context.Context, req *v1.WechatPayCallbackReq) (res *v1.WechatPayCallbackRes, err error) {
	r := ghttp.RequestFromCtx(ctx)
	if err := c.commerceSvc.WechatPayCallback(r.GetCtx(), r.Header, r.GetBody()); err != nil {
		logOfficialPaymentCallbackError(ctx, "wechatpay", err)
		r.Response.Status = 400
		r.Response.WriteJson(map[string]string{"code": "FAIL", "message": "失败"})
		return nil, nil
	}
	r.Response.WriteJson(map[string]string{"code": "SUCCESS", "message": "成功"})
	return nil, nil
}
