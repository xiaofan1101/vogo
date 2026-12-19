package commerce

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/commerce"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/safelog"
	"vogo/internal/model"
	commerceservice "vogo/internal/service/commerce"
)

var Commerce = cCommerce{}

type cCommerce struct{}

func (c *cCommerce) OrderList(ctx context.Context, req *v1.CommerceOrderListReq) (res *v1.CommerceOrderListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "tenantOrder", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := commerceservice.Commerce().OrderList(ctx, &model.CommerceOrderListInput{
		Page: req.Page, PageSize: req.PageSize, TenantId: req.TenantId, Status: req.Status, OrderNo: req.OrderNo,
	})
	if err != nil {
		return nil, err
	}
	return orderListResponse(ctx, output), nil
}

func (c *cCommerce) OrderCreate(ctx context.Context, req *v1.CommerceOrderCreateReq) (res *v1.CommerceOrderCreateRes, err error) {
	output, err := commerceservice.Commerce().OrderCreate(ctx, &model.CommerceOrderCreateInput{
		TenantId: req.TenantId, PackageId: req.PackageId, Months: req.Months,
		UnitAmountCents: req.UnitAmountCents, Currency: req.Currency, Subject: req.Subject,
	})
	if err != nil {
		return nil, err
	}
	return &v1.CommerceOrderCreateRes{Id: output.Id, OrderNo: output.OrderNo, AmountCents: output.AmountCents}, nil
}

func (c *cCommerce) OrderPay(ctx context.Context, req *v1.CommerceOrderPayReq) (res *v1.CommerceOrderPayRes, err error) {
	output, err := commerceservice.Commerce().OrderPay(ctx, &model.CommerceOrderPayInput{
		OrderId: req.OrderId, Provider: req.Provider, VoucherNo: req.VoucherNo, Remark: req.Remark,
	})
	if err != nil {
		return nil, err
	}
	return orderPayResponse(output), nil
}

func (c *cCommerce) OrderClose(ctx context.Context, req *v1.CommerceOrderCloseReq) (res *v1.CommerceOrderCloseRes, err error) {
	output, err := commerceservice.Commerce().OrderClose(ctx, &model.CommerceOrderCloseInput{OrderId: req.OrderId})
	if err != nil {
		return nil, err
	}
	return &v1.CommerceOrderCloseRes{OrderId: output.OrderId, Status: output.Status, ExpireAt: output.ExpireAt}, nil
}

func (c *cCommerce) OrderBatchClose(ctx context.Context, req *v1.CommerceOrderBatchCloseReq) (*v1.CommerceOrderBatchCloseRes, error) {
	items, err := commerceservice.Commerce().OrderBatchClose(ctx, req.Ids)
	if err != nil {
		return nil, err
	}
	res := &v1.CommerceOrderBatchCloseRes{Items: make([]v1.CommerceOrderBatchCloseItem, len(items))}
	for i, item := range items {
		res.Items[i] = v1.CommerceOrderBatchCloseItem(item)
	}
	return res, nil
}

func (c *cCommerce) PaymentList(ctx context.Context, req *v1.CommercePaymentListReq) (res *v1.CommercePaymentListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "tenantPayment", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := commerceservice.Commerce().PaymentList(ctx, &model.CommercePaymentListInput{
		Page: req.Page, PageSize: req.PageSize, TenantId: req.TenantId, OrderId: req.OrderId, Provider: req.Provider,
	})
	if err != nil {
		return nil, err
	}
	return paymentListResponse(ctx, output), nil
}

func (c *cCommerce) PaymentChannelList(ctx context.Context, req *v1.CommercePaymentChannelListReq) (res *v1.CommercePaymentChannelListRes, err error) {
	output, err := commerceservice.Commerce().PaymentChannelList(ctx, &model.CommercePaymentChannelListInput{})
	if err != nil {
		return nil, err
	}
	return paymentChannelListResponse(output), nil
}

func (c *cCommerce) PaymentConfig(ctx context.Context, req *v1.CommercePaymentConfigReq) (res *v1.CommercePaymentConfigRes, err error) {
	output, err := commerceservice.Commerce().PaymentConfig(ctx, &model.CommercePaymentConfigInput{})
	if err != nil {
		return nil, err
	}
	return paymentConfigResponse(ctx, output), nil
}

func (c *cCommerce) PaymentConfigSave(ctx context.Context, req *v1.CommercePaymentConfigSaveReq) (res *v1.CommercePaymentConfigSaveRes, err error) {
	_, err = commerceservice.Commerce().PaymentConfigSave(ctx, &model.CommercePaymentConfigSaveInput{
		Code: req.Code, Name: req.Name, Enabled: req.Enabled, ManualConfirm: req.ManualConfirm,
		AppId: req.AppId, NotifyUrl: req.NotifyUrl, GatewayUrl: req.GatewayUrl,
		PrivateKey: req.PrivateKey, AlipayPublicKey: req.AlipayPublicKey, AppAuthToken: req.AppAuthToken,
		BaseUrl: req.BaseUrl, MchId: req.MchId, MerchantSerialNo: req.MerchantSerialNo,
		MerchantPrivateKey: req.MerchantPrivateKey, ApiV3Key: req.ApiV3Key,
		PlatformPublicKey: req.PlatformPublicKey, CallbackSecret: req.CallbackSecret,
	})
	if err != nil {
		return nil, err
	}
	return &v1.CommercePaymentConfigSaveRes{}, nil
}

func (c *cCommerce) PaymentCallback(ctx context.Context, req *v1.CommercePaymentCallbackReq) (res *v1.CommercePaymentCallbackRes, err error) {
	output, err := commerceservice.Commerce().PaymentCallback(ctx, &model.CommercePaymentCallbackInput{
		Provider: req.Provider, OrderId: req.OrderId, ProviderTradeNo: req.ProviderTradeNo,
		AmountCents: req.AmountCents, Timestamp: req.Timestamp, Nonce: req.Nonce, Signature: req.Signature,
	})
	if err != nil {
		return nil, err
	}
	return &v1.CommercePaymentCallbackRes{OrderId: output.OrderId, Status: output.Status, ExpireAt: output.ExpireAt}, nil
}

func (c *cCommerce) AlipayCallback(ctx context.Context, req *v1.CommerceAlipayCallbackReq) (res *v1.CommercePaymentCallbackRes, err error) {
	r := ghttp.RequestFromCtx(ctx)
	if err := commerceservice.Commerce().AlipayCallback(r.GetCtx(), r.GetFormMapStrStr()); err != nil {
		logOfficialPaymentCallbackError(ctx, "alipay", err)
		r.Response.Status = 400
		r.Response.Write("fail")
		return nil, nil
	}
	r.Response.Write("success")
	return nil, nil
}

func (c *cCommerce) WechatPayCallback(ctx context.Context, req *v1.CommerceWechatPayCallbackReq) (res *v1.CommercePaymentCallbackRes, err error) {
	r := ghttp.RequestFromCtx(ctx)
	if err := commerceservice.Commerce().WechatPayCallback(r.GetCtx(), r.Header, r.GetBody()); err != nil {
		logOfficialPaymentCallbackError(ctx, "wechatpay", err)
		r.Response.Status = 400
		r.Response.WriteJson(map[string]string{"code": "FAIL", "message": "失败"})
		return nil, nil
	}
	r.Response.WriteJson(map[string]string{"code": "SUCCESS", "message": "成功"})
	return nil, nil
}

func logOfficialPaymentCallbackError(ctx context.Context, provider string, err error) {
	g.Log().Errorf(ctx, "支付官方回调处理失败 traceId=%s provider=%s error=%s",
		bizctx.TraceID(ctx), provider, safelog.DiagnosticError(err))
}

func (c *cCommerce) RefundList(ctx context.Context, req *v1.CommerceRefundListReq) (res *v1.CommerceRefundListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "tenantRefund", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := commerceservice.Commerce().RefundList(ctx, &model.CommerceRefundListInput{
		Page: req.Page, PageSize: req.PageSize, TenantId: req.TenantId, OrderId: req.OrderId, Status: req.Status,
	})
	if err != nil {
		return nil, err
	}
	return refundListResponse(ctx, output), nil
}

func (c *cCommerce) RefundCreate(ctx context.Context, req *v1.CommerceRefundCreateReq) (res *v1.CommerceRefundCreateRes, err error) {
	output, err := commerceservice.Commerce().RefundCreate(ctx, &model.CommerceRefundCreateInput{
		RequestId: req.RequestId, OrderId: req.OrderId, AmountCents: req.AmountCents, Reason: req.Reason,
	})
	if err != nil {
		return nil, err
	}
	return &v1.CommerceRefundCreateRes{Id: output.Id, Status: output.Status}, nil
}

func (c *cCommerce) InvoiceList(ctx context.Context, req *v1.CommerceInvoiceListReq) (res *v1.CommerceInvoiceListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "tenantInvoice", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := commerceservice.Commerce().InvoiceList(ctx, &model.CommerceInvoiceListInput{
		Page: req.Page, PageSize: req.PageSize, TenantId: req.TenantId, Status: req.Status,
	})
	if err != nil {
		return nil, err
	}
	return invoiceListResponse(output), nil
}

func (c *cCommerce) InvoiceApply(ctx context.Context, req *v1.CommerceInvoiceApplyReq) (res *v1.CommerceInvoiceApplyRes, err error) {
	output, err := commerceservice.Commerce().InvoiceApply(ctx, &model.CommerceInvoiceApplyInput{
		OrderId: req.OrderId, Title: req.Title, TaxNo: req.TaxNo, Remark: req.Remark,
	})
	if err != nil {
		return nil, err
	}
	return &v1.CommerceInvoiceApplyRes{Id: output.Id}, nil
}

func (c *cCommerce) InvoiceStatus(ctx context.Context, req *v1.CommerceInvoiceStatusReq) (res *v1.CommerceInvoiceStatusRes, err error) {
	output, err := commerceservice.Commerce().InvoiceStatus(ctx, &model.CommerceInvoiceStatusInput{
		Id: req.Id, Status: req.Status, InvoiceNo: req.InvoiceNo,
		AttachmentId: req.AttachmentId, FileUrl: req.FileUrl, Remark: req.Remark,
	})
	if err != nil {
		return nil, err
	}
	return &v1.CommerceInvoiceStatusRes{Id: output.Id, Status: output.Status}, nil
}

func (c *cCommerce) ContractList(ctx context.Context, req *v1.CommerceContractListReq) (res *v1.CommerceContractListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "tenantContract", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := commerceservice.Commerce().ContractList(ctx, &model.CommerceContractListInput{
		Page: req.Page, PageSize: req.PageSize, TenantId: req.TenantId, Status: req.Status,
	})
	if err != nil {
		return nil, err
	}
	return contractListResponse(output), nil
}

func (c *cCommerce) ContractSave(ctx context.Context, req *v1.CommerceContractSaveReq) (res *v1.CommerceContractSaveRes, err error) {
	output, err := commerceservice.Commerce().ContractSave(ctx, &model.CommerceContractSaveInput{
		Id: req.Id, OrderId: req.OrderId, Name: req.Name, AttachmentId: req.AttachmentId,
		AttachmentUrl: req.AttachmentUrl, Status: req.Status, Remark: req.Remark,
	})
	if err != nil {
		return nil, err
	}
	return &v1.CommerceContractSaveRes{Id: output.Id}, nil
}

func (c *cCommerce) ContractBatchReview(ctx context.Context, req *v1.CommerceContractBatchReviewReq) (*v1.CommerceContractBatchReviewRes, error) {
	if err := commerceservice.Commerce().ContractBatchReview(ctx, req.Ids); err != nil {
		return nil, err
	}
	return &v1.CommerceContractBatchReviewRes{}, nil
}

func (c *cCommerce) ContractStatus(ctx context.Context, req *v1.CommerceContractStatusReq) (res *v1.CommerceContractStatusRes, err error) {
	output, err := commerceservice.Commerce().ContractStatus(ctx, &model.CommerceContractStatusInput{
		Id: req.Id, Status: req.Status, Remark: req.Remark,
	})
	if err != nil {
		return nil, err
	}
	return &v1.CommerceContractStatusRes{Id: output.Id, Status: output.Status}, nil
}

// orderListResponse 组装订单列表；支付渠道类型名按请求语言翻译。
func orderListResponse(ctx context.Context, output *model.CommerceOrderListOutput) *v1.CommerceOrderListRes {
	items := make([]v1.CommerceOrderItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.CommerceOrderItem{
			Id: item.Id, OrderNo: item.OrderNo, TenantId: item.TenantId, TenantName: item.TenantName,
			PackageId: item.PackageId, PackageName: item.PackageName, Subject: item.Subject,
			AmountCents: item.AmountCents, Currency: item.Currency, Months: item.Months, Status: item.Status,
			PayMethod: item.PayMethod, PayMethodTypeName: commerceservice.PaymentProviderTypeName(ctx, item.PayMethod),
			OrderType: item.OrderType, PaidAt: item.PaidAt, CreatedAt: item.CreatedAt,
		})
	}
	return &v1.CommerceOrderListRes{Items: items, Total: output.Total}
}

func orderPayResponse(output *model.CommerceOrderPayOutput) *v1.CommerceOrderPayRes {
	return &v1.CommerceOrderPayRes{OrderId: output.OrderId, Status: output.Status, ExpireAt: output.ExpireAt}
}

// paymentListResponse 组装支付流水列表；支付渠道类型名按请求语言翻译。
func paymentListResponse(ctx context.Context, output *model.CommercePaymentListOutput) *v1.CommercePaymentListRes {
	items := make([]v1.CommercePaymentItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.CommercePaymentItem{
			Id: item.Id, TenantId: item.TenantId, OrderId: item.OrderId, OrderNo: item.OrderNo,
			Provider: item.Provider, ProviderTypeName: commerceservice.PaymentProviderTypeName(ctx, item.Provider),
			ProviderTradeNo: item.ProviderTradeNo, AmountCents: item.AmountCents,
			Status: item.Status, PaidAt: item.PaidAt, CreatedAt: item.CreatedAt,
			Remark: item.Remark, ConfirmedByName: item.ConfirmedByName, ConfirmedAt: item.ConfirmedAt,
		})
	}
	return &v1.CommercePaymentListRes{Items: items, Total: output.Total}
}

func paymentChannelListResponse(output *model.CommercePaymentChannelListOutput) *v1.CommercePaymentChannelListRes {
	items := make([]v1.CommercePaymentChannelItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.CommercePaymentChannelItem{
			Code: item.Code, Name: item.Name, ManualConfirm: item.ManualConfirm,
		})
	}
	return &v1.CommercePaymentChannelListRes{Items: items}
}

// paymentConfigResponse 组装收款配置；渠道类型名按请求语言翻译，「渠道名称」是平台填写的数据，原样返回。
func paymentConfigResponse(ctx context.Context, output *model.CommercePaymentConfigOutput) *v1.CommercePaymentConfigRes {
	items := make([]v1.CommercePaymentProviderConfigItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.CommercePaymentProviderConfigItem{
			Code: item.Code, TypeName: commerceservice.PaymentProviderTypeName(ctx, item.Code), Name: item.Name,
			Enabled: item.Enabled, ManualConfirm: item.ManualConfirm,
			AppId: item.AppId, NotifyUrl: item.NotifyUrl, GatewayUrl: item.GatewayUrl,
			BaseUrl: item.BaseUrl, MchId: item.MchId, MerchantSerialNo: item.MerchantSerialNo,
			CallbackSecretConfigured:     item.CallbackSecretConfigured,
			PrivateKeyConfigured:         item.PrivateKeyConfigured,
			AlipayPublicKeyConfigured:    item.AlipayPublicKeyConfigured,
			AppAuthTokenConfigured:       item.AppAuthTokenConfigured,
			MerchantPrivateKeyConfigured: item.MerchantPrivateKeyConfigured,
			ApiV3KeyConfigured:           item.ApiV3KeyConfigured,
			PlatformPublicKeyConfigured:  item.PlatformPublicKeyConfigured,
		})
	}
	return &v1.CommercePaymentConfigRes{Items: items}
}

// refundListResponse 组装退款列表；原支付渠道类型名按请求语言翻译。
func refundListResponse(ctx context.Context, output *model.CommerceRefundListOutput) *v1.CommerceRefundListRes {
	items := make([]v1.CommerceRefundItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.CommerceRefundItem{
			Id: item.Id, TenantId: item.TenantId, OrderId: item.OrderId, OrderNo: item.OrderNo,
			AmountCents: item.AmountCents, Status: item.Status, Reason: item.Reason,
			RefundedAt: item.RefundedAt, CreatedAt: item.CreatedAt, Provider: item.Provider,
			ProviderTypeName: commerceservice.PaymentProviderTypeName(ctx, item.Provider),
			ProviderRefundNo: item.ProviderRefundNo, LastErrorCode: item.LastErrorCode,
			LastError: commerceservice.RefundErrorText(ctx, item.LastErrorCode),
		})
	}
	return &v1.CommerceRefundListRes{Items: items, Total: output.Total}
}

func invoiceListResponse(output *model.CommerceInvoiceListOutput) *v1.CommerceInvoiceListRes {
	items := make([]v1.CommerceInvoiceItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.CommerceInvoiceItem{
			Id: item.Id, TenantId: item.TenantId, TenantName: item.TenantName,
			OrderId: item.OrderId, OrderNo: item.OrderNo, Title: item.Title, TaxNo: item.TaxNo,
			InvoiceNo: item.InvoiceNo, AmountCents: item.AmountCents, Status: item.Status,
			Remark: item.Remark, AttachmentId: item.AttachmentId, FileUrl: item.FileUrl,
			IssuedAt: item.IssuedAt, CreatedAt: item.CreatedAt,
		})
	}
	return &v1.CommerceInvoiceListRes{Items: items, Total: output.Total}
}

func contractListResponse(output *model.CommerceContractListOutput) *v1.CommerceContractListRes {
	items := make([]v1.CommerceContractItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.CommerceContractItem{
			Id: item.Id, TenantId: item.TenantId, TenantName: item.TenantName,
			OrderId: item.OrderId, OrderNo: item.OrderNo, Name: item.Name,
			AttachmentId: item.AttachmentId, AttachmentUrl: item.AttachmentUrl,
			Status: item.Status, Remark: item.Remark, ReviewedAt: item.ReviewedAt,
			ArchivedAt: item.ArchivedAt, CreatedAt: item.CreatedAt,
		})
	}
	return &v1.CommerceContractListRes{Items: items, Total: output.Total}
}
