package commerce

import (
	"context"

	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/commerce"
	"vogo/internal/service"
)

var Commerce = cCommerce{}

type cCommerce struct{}

func (c *cCommerce) SubscriptionList(ctx context.Context, req *v1.CommerceSubscriptionListReq) (res *v1.CommerceSubscriptionListRes, err error) {
	return service.Commerce().SubscriptionList(ctx, req)
}

func (c *cCommerce) OrderList(ctx context.Context, req *v1.CommerceOrderListReq) (res *v1.CommerceOrderListRes, err error) {
	return service.Commerce().OrderList(ctx, req)
}

func (c *cCommerce) OrderCreate(ctx context.Context, req *v1.CommerceOrderCreateReq) (res *v1.CommerceOrderCreateRes, err error) {
	return service.Commerce().OrderCreate(ctx, req)
}

func (c *cCommerce) OrderPay(ctx context.Context, req *v1.CommerceOrderPayReq) (res *v1.CommerceOrderPayRes, err error) {
	return service.Commerce().OrderPay(ctx, req)
}

func (c *cCommerce) PaymentList(ctx context.Context, req *v1.CommercePaymentListReq) (res *v1.CommercePaymentListRes, err error) {
	return service.Commerce().PaymentList(ctx, req)
}

func (c *cCommerce) PaymentChannelList(ctx context.Context, req *v1.CommercePaymentChannelListReq) (res *v1.CommercePaymentChannelListRes, err error) {
	return service.Commerce().PaymentChannelList(ctx, req)
}

func (c *cCommerce) PaymentConfig(ctx context.Context, req *v1.CommercePaymentConfigReq) (res *v1.CommercePaymentConfigRes, err error) {
	return service.Commerce().PaymentConfig(ctx, req)
}

func (c *cCommerce) PaymentConfigSave(ctx context.Context, req *v1.CommercePaymentConfigSaveReq) (res *v1.CommercePaymentConfigSaveRes, err error) {
	return service.Commerce().PaymentConfigSave(ctx, req)
}

func (c *cCommerce) PaymentCallback(ctx context.Context, req *v1.CommercePaymentCallbackReq) (res *v1.CommercePaymentCallbackRes, err error) {
	return service.Commerce().PaymentCallback(ctx, req)
}

func (c *cCommerce) AlipayCallback(ctx context.Context, req *v1.CommerceAlipayCallbackReq) (res *v1.CommercePaymentCallbackRes, err error) {
	r := ghttp.RequestFromCtx(ctx)
	if err := service.Commerce().AlipayCallback(r.GetCtx(), r.GetFormMapStrStr()); err != nil {
		r.Response.Status = 400
		r.Response.Write("fail")
		return nil, nil
	}
	r.Response.Write("success")
	return nil, nil
}

func (c *cCommerce) WechatPayCallback(ctx context.Context, req *v1.CommerceWechatPayCallbackReq) (res *v1.CommercePaymentCallbackRes, err error) {
	r := ghttp.RequestFromCtx(ctx)
	if err := service.Commerce().WechatPayCallback(r.GetCtx(), r.Header, r.GetBody()); err != nil {
		r.Response.Status = 400
		r.Response.WriteJson(map[string]string{"code": "FAIL", "message": "失败"})
		return nil, nil
	}
	r.Response.WriteJson(map[string]string{"code": "SUCCESS", "message": "成功"})
	return nil, nil
}

func (c *cCommerce) RefundList(ctx context.Context, req *v1.CommerceRefundListReq) (res *v1.CommerceRefundListRes, err error) {
	return service.Commerce().RefundList(ctx, req)
}

func (c *cCommerce) RefundCreate(ctx context.Context, req *v1.CommerceRefundCreateReq) (res *v1.CommerceRefundCreateRes, err error) {
	return service.Commerce().RefundCreate(ctx, req)
}

func (c *cCommerce) PaymentReconcile(ctx context.Context, req *v1.CommercePaymentReconcileReq) (res *v1.CommercePaymentReconcileRes, err error) {
	return service.Commerce().PaymentReconcile(ctx, req)
}

func (c *cCommerce) InvoiceList(ctx context.Context, req *v1.CommerceInvoiceListReq) (res *v1.CommerceInvoiceListRes, err error) {
	return service.Commerce().InvoiceList(ctx, req)
}

func (c *cCommerce) InvoiceApply(ctx context.Context, req *v1.CommerceInvoiceApplyReq) (res *v1.CommerceInvoiceApplyRes, err error) {
	return service.Commerce().InvoiceApply(ctx, req)
}

func (c *cCommerce) InvoiceStatus(ctx context.Context, req *v1.CommerceInvoiceStatusReq) (res *v1.CommerceInvoiceStatusRes, err error) {
	return service.Commerce().InvoiceStatus(ctx, req)
}

func (c *cCommerce) ContractList(ctx context.Context, req *v1.CommerceContractListReq) (res *v1.CommerceContractListRes, err error) {
	return service.Commerce().ContractList(ctx, req)
}

func (c *cCommerce) ContractSave(ctx context.Context, req *v1.CommerceContractSaveReq) (res *v1.CommerceContractSaveRes, err error) {
	return service.Commerce().ContractSave(ctx, req)
}

func (c *cCommerce) ContractStatus(ctx context.Context, req *v1.CommerceContractStatusReq) (res *v1.CommerceContractStatusRes, err error) {
	return service.Commerce().ContractStatus(ctx, req)
}
