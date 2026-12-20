// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package callback

import (
	"context"

	"vogo/api/admin/commerce/callback/v1"
)

type ICallbackV1 interface {
	AlipayCallback(ctx context.Context, req *v1.AlipayCallbackReq) (res *v1.AlipayCallbackRes, err error)
	PaymentCallback(ctx context.Context, req *v1.PaymentCallbackReq) (res *v1.PaymentCallbackRes, err error)
	WechatPayCallback(ctx context.Context, req *v1.WechatPayCallbackReq) (res *v1.WechatPayCallbackRes, err error)
}
