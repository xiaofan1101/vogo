package commerce

import "github.com/gogf/gf/v2/frame/g"

// CommerceOrderListReq 订单列表请求
type CommerceOrderListReq struct {
	g.Meta        `path:"/order/list" method:"get" tags:"商业化" summary:"获取租户订单列表"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	TenantId      string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
	Status        int    `json:"status"`
	OrderNo       string `json:"orderNo" v:"max-length:64#commerce.order_no_too_long"`
}

// CommerceOrderListRes 订单列表响应
type CommerceOrderListRes struct {
	Items []CommerceOrderItem `json:"items"`
	Total int                 `json:"total"`
}

// CommerceOrderItem 订单列表项
type CommerceOrderItem struct {
	Id          string `json:"id"`
	OrderNo     string `json:"orderNo"`
	TenantId    string `json:"tenantId"`
	TenantName  string `json:"tenantName"`
	PackageId   string `json:"packageId"`
	PackageName string `json:"packageName"`
	Subject     string `json:"subject"`
	AmountCents int64  `json:"amountCents"`
	Currency    string `json:"currency"`
	Months      int    `json:"months"`
	Status      int    `json:"status"`
	PayMethod   string `json:"payMethod"`
	// PayMethodTypeName 是支付渠道的类型名，按请求语言翻译；未支付的订单为空。
	PayMethodTypeName string `json:"payMethodTypeName"`
	// OrderType 是订单类型：platform 平台建单，renewal 租户在「我的套餐」申请的续费。
	OrderType string `json:"orderType"`
	PaidAt    string `json:"paidAt"`
	CreatedAt string `json:"createdAt"`
}

// CommerceOrderCreateReq 创建订单请求
type CommerceOrderCreateReq struct {
	g.Meta          `path:"/order/create" method:"post" tags:"商业化" summary:"创建租户续费订单"`
	TenantId        string `json:"tenantId" v:"required|max-length:32#common.tenant_id_required|common.tenant_id_too_long"`
	PackageId       string `json:"packageId" v:"required|max-length:32#tenant.package_id_required|tenant.package_id_too_long"`
	Months          int    `json:"months" v:"required|min:1|max:120#commerce.months_required|commerce.months_too_small|commerce.months_too_large"`
	UnitAmountCents int64  `json:"unitAmountCents" v:"min:0#commerce.unit_amount_negative"`
	Currency        string `json:"currency" v:"max-length:8#commerce.currency_too_long" d:"CNY"`
	Subject         string `json:"subject" v:"max-length:200#commerce.subject_too_long"`
}

// CommerceOrderCreateRes 创建订单响应
type CommerceOrderCreateRes struct {
	Id          string `json:"id"`
	OrderNo     string `json:"orderNo"`
	AmountCents int64  `json:"amountCents"`
}

// CommerceOrderPayReq 后台确认订单收款请求：核实款项到账后登记收款凭证，订单按已支付开通。
// 凭证号（如银行流水号、转账单号）作为该渠道的交易号保存在支付流水中，同一渠道的凭证号不能重复登记。
type CommerceOrderPayReq struct {
	g.Meta    `path:"/order/pay" method:"post" tags:"商业化" summary:"登记收款凭证并确认订单收款"`
	OrderId   string `json:"orderId" v:"required|max-length:32#commerce.order_id_required|commerce.order_id_too_long"`
	Provider  string `json:"provider" v:"max-length:32#commerce.provider_too_long" d:"offline"`
	VoucherNo string `json:"voucherNo" v:"required|max-length:128#commerce.voucher_no_required|commerce.voucher_no_too_long" dc:"收款凭证号，如银行流水号、转账单号；去首尾空格后 1-128 个字符"`
	Remark    string `json:"remark" v:"max-length:500#commerce.payment_remark_too_long" dc:"收款备注，可选"`
}

// CommerceOrderCloseReq 关闭待支付订单请求。官方渠道先关闭渠道交易并查单确认；渠道已付款时按付款确认履约。
type CommerceOrderCloseReq struct {
	g.Meta  `path:"/order/close" method:"post" tags:"商业化" summary:"关闭待支付订单" transaction:"service"`
	OrderId string `json:"orderId" v:"required|max-length:32#commerce.order_id_required|commerce.order_id_too_long"`
}

// CommerceOrderCloseRes 关闭订单响应：status 为 3 表示已关闭，为 2 表示渠道已付款、已按付款确认。
type CommerceOrderCloseRes struct {
	OrderId  string `json:"orderId"`
	Status   int    `json:"status"`
	ExpireAt string `json:"expireAt"`
}

// CommerceOrderBatchCloseReq 每笔订单独立核实渠道结果，不在请求事务中访问外部渠道。
type CommerceOrderBatchCloseReq struct {
	g.Meta `path:"/order/batch-close" method:"post" tags:"商业化" summary:"批量关闭待支付订单" transaction:"service"`
	Ids    []string `json:"ids" v:"required|max-length:100|foreach|length:1,32#common.batch_ids_required|common.batch_limit||common.batch_id_invalid"`
}

type CommerceOrderBatchCloseRes struct {
	Items []CommerceOrderBatchCloseItem `json:"items"`
}

type CommerceOrderBatchCloseItem struct {
	OrderId string `json:"orderId"`
	Status  int    `json:"status" dc:"3 已关闭，2 已付款，0 处理失败"`
	Reason  string `json:"reason" dc:"失败原因"`
}

// CommerceOrderPayRes 订单支付响应
type CommerceOrderPayRes struct {
	OrderId  string `json:"orderId"`
	Status   int    `json:"status"`
	ExpireAt string `json:"expireAt"`
}

// CommercePaymentCallbackReq 支付渠道回调请求
type CommercePaymentCallbackReq struct {
	g.Meta          `path:"/callback" method:"post" tags:"商业化" summary:"支付渠道回调"`
	Provider        string `json:"provider" v:"required|max-length:32#commerce.provider_required|commerce.provider_too_long"`
	OrderId         string `json:"orderId" v:"required|max-length:32#commerce.order_id_required|commerce.order_id_too_long"`
	ProviderTradeNo string `json:"providerTradeNo" v:"required|max-length:128#commerce.provider_trade_no_required|commerce.provider_trade_no_too_long"`
	AmountCents     int64  `json:"amountCents" v:"min:0#commerce.payment_amount_negative"`
	Timestamp       string `json:"timestamp" v:"required|max-length:40#commerce.callback_timestamp_required|commerce.callback_timestamp_invalid"`
	Nonce           string `json:"nonce" v:"required|max-length:64#commerce.nonce_required|commerce.nonce_too_long"`
	Signature       string `json:"signature" v:"required|max-length:64#commerce.signature_required|commerce.signature_too_long"`
}

// CommercePaymentCallbackRes 支付渠道回调响应
type CommercePaymentCallbackRes struct {
	OrderId  string `json:"orderId"`
	Status   int    `json:"status"`
	ExpireAt string `json:"expireAt"`
}

// CommerceAlipayCallbackReq 支付宝官方异步通知请求
type CommerceAlipayCallbackReq struct {
	g.Meta `path:"/alipay/callback" method:"post" tags:"商业化" summary:"支付宝官方异步通知"`
}

// CommerceWechatPayCallbackReq 微信支付官方异步通知请求
type CommerceWechatPayCallbackReq struct {
	g.Meta `path:"/wechat-pay/callback" method:"post" tags:"商业化" summary:"微信支付官方异步通知"`
}

// CommercePaymentListReq 支付流水列表请求
type CommercePaymentListReq struct {
	g.Meta        `path:"/payment/list" method:"get" tags:"商业化" summary:"获取支付流水列表"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	TenantId      string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
	OrderId       string `json:"orderId" v:"max-length:32#commerce.order_id_too_long"`
	Provider      string `json:"provider" v:"max-length:32#commerce.provider_too_long"`
}

// CommercePaymentListRes 支付流水列表响应
type CommercePaymentListRes struct {
	Items []CommercePaymentItem `json:"items"`
	Total int                   `json:"total"`
}

// CommercePaymentChannelListReq 支付渠道列表请求
type CommercePaymentChannelListReq struct {
	g.Meta `path:"/payment/channel-list" method:"get" tags:"商业化" summary:"获取启用支付渠道列表"`
}

// CommercePaymentChannelListRes 支付渠道列表响应
type CommercePaymentChannelListRes struct {
	Items []CommercePaymentChannelItem `json:"items"`
}

// CommercePaymentChannelItem 支付渠道列表项
type CommercePaymentChannelItem struct {
	Code          string `json:"code"`
	Name          string `json:"name"`
	ManualConfirm bool   `json:"manualConfirm"`
}

// CommercePaymentConfigReq 支付配置请求
type CommercePaymentConfigReq struct {
	g.Meta `path:"/payment/config" method:"get" tags:"商业化" summary:"获取支付配置"`
}

// CommercePaymentConfigRes 支付配置响应
type CommercePaymentConfigRes struct {
	Items []CommercePaymentProviderConfigItem `json:"items"`
}

// CommercePaymentProviderConfigItem 支付渠道配置项。typeName 是渠道类型名，按请求语言翻译；
// name 是平台填写、给客户看的「渠道名称」，属于配置数据，原样返回。
type CommercePaymentProviderConfigItem struct {
	Code                         string `json:"code"`
	TypeName                     string `json:"typeName"`
	Name                         string `json:"name"`
	Enabled                      bool   `json:"enabled"`
	ManualConfirm                bool   `json:"manualConfirm"`
	AppId                        string `json:"appId"`
	NotifyUrl                    string `json:"notifyUrl"`
	GatewayUrl                   string `json:"gatewayUrl"`
	BaseUrl                      string `json:"baseUrl"`
	MchId                        string `json:"mchId"`
	MerchantSerialNo             string `json:"merchantSerialNo"`
	CallbackSecretConfigured     bool   `json:"callbackSecretConfigured"`
	PrivateKeyConfigured         bool   `json:"privateKeyConfigured"`
	AlipayPublicKeyConfigured    bool   `json:"alipayPublicKeyConfigured"`
	AppAuthTokenConfigured       bool   `json:"appAuthTokenConfigured"`
	MerchantPrivateKeyConfigured bool   `json:"merchantPrivateKeyConfigured"`
	ApiV3KeyConfigured           bool   `json:"apiV3KeyConfigured"`
	PlatformPublicKeyConfigured  bool   `json:"platformPublicKeyConfigured"`
}

// CommercePaymentConfigSaveReq 保存支付配置请求
type CommercePaymentConfigSaveReq struct {
	g.Meta             `path:"/payment/config/save" method:"post" tags:"商业化" summary:"保存支付配置"`
	Code               string `json:"code" v:"required|max-length:32#commerce.provider_required|commerce.provider_too_long"`
	Name               string `json:"name" v:"max-length:100#commerce.provider_name_too_long"`
	Enabled            bool   `json:"enabled"`
	ManualConfirm      bool   `json:"manualConfirm"`
	AppId              string `json:"appId" v:"max-length:128#commerce.app_id_too_long"`
	NotifyUrl          string `json:"notifyUrl" v:"max-length:2048#commerce.notify_url_too_long"`
	GatewayUrl         string `json:"gatewayUrl" v:"max-length:2048#commerce.gateway_url_too_long"`
	PrivateKey         string `json:"privateKey" v:"max-length:16384#commerce.private_key_too_long"`
	AlipayPublicKey    string `json:"alipayPublicKey" v:"max-length:16384#commerce.alipay_public_key_too_long"`
	AppAuthToken       string `json:"appAuthToken" v:"max-length:256#commerce.app_auth_token_too_long"`
	BaseUrl            string `json:"baseUrl" v:"max-length:2048#commerce.base_url_too_long"`
	MchId              string `json:"mchId" v:"max-length:64#commerce.mch_id_too_long"`
	MerchantSerialNo   string `json:"merchantSerialNo" v:"max-length:64#commerce.merchant_serial_no_too_long"`
	MerchantPrivateKey string `json:"merchantPrivateKey" v:"max-length:16384#commerce.merchant_private_key_too_long"`
	ApiV3Key           string `json:"apiV3Key" v:"max-length:64#commerce.api_v3_key_too_long"`
	PlatformPublicKey  string `json:"platformPublicKey" v:"max-length:16384#commerce.platform_public_key_too_long"`
	CallbackSecret     string `json:"callbackSecret" v:"max-length:256#commerce.callback_secret_too_long"`
}

// CommercePaymentConfigSaveRes 保存支付配置响应
type CommercePaymentConfigSaveRes struct{}

// CommercePaymentItem 支付流水列表项。后台手工确认的收款，providerTradeNo 是登记的收款凭证号，
// remark、confirmedByName、confirmedAt 是登记时的备注、确认人用户名快照和确认时间；渠道回调到账的流水这三项为空。
type CommercePaymentItem struct {
	Id       string `json:"id"`
	TenantId string `json:"tenantId"`
	OrderId  string `json:"orderId"`
	OrderNo  string `json:"orderNo"`
	Provider string `json:"provider"`
	// ProviderTypeName 是支付渠道的类型名，按请求语言翻译。
	ProviderTypeName string `json:"providerTypeName"`
	ProviderTradeNo  string `json:"providerTradeNo"`
	AmountCents      int64  `json:"amountCents"`
	Status           string `json:"status"`
	PaidAt           string `json:"paidAt"`
	CreatedAt        string `json:"createdAt"`
	Remark           string `json:"remark"`
	ConfirmedByName  string `json:"confirmedByName"`
	ConfirmedAt      string `json:"confirmedAt"`
}

// CommerceRefundListReq 退款列表请求
type CommerceRefundListReq struct {
	g.Meta        `path:"/refund/list" method:"get" tags:"商业化" summary:"获取退款列表"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	TenantId      string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
	OrderId       string `json:"orderId" v:"max-length:32#commerce.order_id_too_long"`
	Status        string `json:"status" v:"max-length:16#commerce.refund_status_too_long"`
}

// CommerceRefundListRes 退款列表响应
type CommerceRefundListRes struct {
	Items []CommerceRefundItem `json:"items"`
	Total int                  `json:"total"`
}

// CommerceRefundItem 退款列表项
type CommerceRefundItem struct {
	Id          string `json:"id"`
	TenantId    string `json:"tenantId"`
	OrderId     string `json:"orderId"`
	OrderNo     string `json:"orderNo"`
	AmountCents int64  `json:"amountCents"`
	Status      string `json:"status"`
	Reason      string `json:"reason"`
	RefundedAt  string `json:"refundedAt"`
	CreatedAt   string `json:"createdAt"`
	Provider    string `json:"provider"`
	// ProviderTypeName 是原支付渠道的类型名，按请求语言翻译。
	ProviderTypeName string `json:"providerTypeName"`
	ProviderRefundNo string `json:"providerRefundNo"`
	// LastErrorCode 是最近一次查询渠道结果失败的分类编码，LastError 是按请求语言翻译的说明。
	LastErrorCode string `json:"lastErrorCode"`
	LastError     string `json:"lastError"`
}

// CommerceRefundCreateReq 创建退款请求
type CommerceRefundCreateReq struct {
	g.Meta      `path:"/refund/create" method:"post" tags:"商业化" summary:"创建订单退款" transaction:"service"`
	RequestId   string `json:"requestId" v:"required|max-length:32|regex:^[A-Za-z0-9_-]{16,32}$#commerce.refund_request_id_required|commerce.refund_request_id_invalid|commerce.refund_request_id_invalid"`
	OrderId     string `json:"orderId" v:"required|max-length:32#commerce.order_id_required|commerce.order_id_too_long"`
	AmountCents int64  `json:"amountCents" v:"required|min:1#commerce.refund_amount_required|commerce.refund_amount_not_positive"`
	Reason      string `json:"reason" v:"max-length:500#commerce.refund_reason_too_long"`
}

// CommerceRefundCreateRes 创建退款响应
type CommerceRefundCreateRes struct {
	Id     string `json:"id"`
	Status string `json:"status"`
}

// CommerceInvoiceListReq 发票列表请求
type CommerceInvoiceListReq struct {
	g.Meta        `path:"/invoice/list" method:"get" tags:"商业化" summary:"获取发票列表"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	TenantId      string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
	Status        string `json:"status" v:"max-length:16#commerce.invoice_status_too_long"`
}

// CommerceInvoiceListRes 发票列表响应
type CommerceInvoiceListRes struct {
	Items []CommerceInvoiceItem `json:"items"`
	Total int                   `json:"total"`
}

// CommerceInvoiceItem 发票列表项
type CommerceInvoiceItem struct {
	Id           string `json:"id"`
	TenantId     string `json:"tenantId"`
	TenantName   string `json:"tenantName"`
	OrderId      string `json:"orderId"`
	OrderNo      string `json:"orderNo"`
	Title        string `json:"title"`
	TaxNo        string `json:"taxNo"`
	InvoiceNo    string `json:"invoiceNo"`
	AmountCents  int64  `json:"amountCents"`
	Status       string `json:"status"`
	Remark       string `json:"remark"`
	AttachmentId int64  `json:"attachmentId,string"`
	FileUrl      string `json:"fileUrl"`
	IssuedAt     string `json:"issuedAt"`
	CreatedAt    string `json:"createdAt"`
}

// CommerceInvoiceApplyReq 发票申请请求
type CommerceInvoiceApplyReq struct {
	g.Meta  `path:"/invoice/apply" method:"post" tags:"商业化" summary:"申请订单发票"`
	OrderId string `json:"orderId" v:"required|max-length:32#commerce.order_id_required|commerce.order_id_too_long"`
	Title   string `json:"title" v:"required|max-length:200#commerce.invoice_title_required|commerce.invoice_title_too_long"`
	TaxNo   string `json:"taxNo" v:"max-length:64#commerce.tax_no_too_long"`
	Remark  string `json:"remark" v:"max-length:500#common.remark_too_long"`
}

// CommerceInvoiceApplyRes 发票申请响应
type CommerceInvoiceApplyRes struct {
	Id string `json:"id"`
}

// CommerceInvoiceStatusReq 发票状态流转请求
type CommerceInvoiceStatusReq struct {
	g.Meta       `path:"/invoice/status" method:"post" tags:"商业化" summary:"流转发票状态"`
	Id           string `json:"id" v:"required|max-length:32#commerce.invoice_id_required|commerce.invoice_id_too_long"`
	Status       string `json:"status" v:"required|max-length:16#commerce.invoice_status_required|commerce.invoice_status_too_long"`
	InvoiceNo    string `json:"invoiceNo" v:"max-length:64#commerce.invoice_no_too_long"`
	AttachmentId string `json:"attachmentId" v:"max-length:20#commerce.attachment_id_invalid"`
	FileUrl      string `json:"fileUrl" v:"max-length:512#commerce.invoice_file_url_too_long"`
	Remark       string `json:"remark" v:"max-length:500#common.remark_too_long"`
}

// CommerceInvoiceStatusRes 发票状态流转响应
type CommerceInvoiceStatusRes struct {
	Id     string `json:"id"`
	Status string `json:"status"`
}

// CommerceContractListReq 合同列表请求
type CommerceContractListReq struct {
	g.Meta        `path:"/contract/list" method:"get" tags:"商业化" summary:"获取合同列表"`
	SortBy        string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Page          int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize      int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	TenantId      string `json:"tenantId" v:"max-length:32#common.tenant_id_too_long"`
	Status        string `json:"status" v:"max-length:16#commerce.contract_status_too_long"`
}

// CommerceContractListRes 合同列表响应
type CommerceContractListRes struct {
	Items []CommerceContractItem `json:"items"`
	Total int                    `json:"total"`
}

// CommerceContractItem 合同列表项
type CommerceContractItem struct {
	Id            string `json:"id"`
	TenantId      string `json:"tenantId"`
	TenantName    string `json:"tenantName"`
	OrderId       string `json:"orderId"`
	OrderNo       string `json:"orderNo"`
	Name          string `json:"name"`
	AttachmentId  int64  `json:"attachmentId,string"`
	AttachmentUrl string `json:"attachmentUrl"`
	Status        string `json:"status"`
	Remark        string `json:"remark"`
	ReviewedAt    string `json:"reviewedAt"`
	ArchivedAt    string `json:"archivedAt"`
	CreatedAt     string `json:"createdAt"`
}

// CommerceContractSaveReq 合同保存请求
type CommerceContractSaveReq struct {
	g.Meta        `path:"/contract/save" method:"post" tags:"商业化" summary:"保存合同信息"`
	Id            string `json:"id" v:"max-length:32#commerce.contract_id_too_long"`
	OrderId       string `json:"orderId" v:"required|max-length:32#commerce.order_id_required|commerce.order_id_too_long"`
	Name          string `json:"name" v:"required|max-length:200#commerce.contract_name_required|commerce.contract_name_too_long"`
	AttachmentId  string `json:"attachmentId" v:"max-length:20#commerce.attachment_id_invalid"`
	AttachmentUrl string `json:"attachmentUrl" v:"max-length:512#commerce.contract_attachment_url_too_long"`
	Status        string `json:"status" v:"max-length:16#commerce.contract_status_too_long" d:"draft"`
	Remark        string `json:"remark" v:"max-length:500#common.remark_too_long"`
}

// CommerceContractSaveRes 合同保存响应
type CommerceContractSaveRes struct {
	Id string `json:"id"`
}

// CommerceContractStatusReq 合同状态流转请求
type CommerceContractStatusReq struct {
	g.Meta `path:"/contract/status" method:"post" tags:"商业化" summary:"流转合同状态"`
	Id     string `json:"id" v:"required|max-length:32#commerce.contract_id_required|commerce.contract_id_too_long"`
	Status string `json:"status" v:"required|max-length:16#commerce.contract_status_required|commerce.contract_status_too_long"`
	Remark string `json:"remark" v:"max-length:500#common.remark_too_long"`
}

// CommerceContractStatusRes 合同状态流转响应
type CommerceContractStatusRes struct {
	Id     string `json:"id"`
	Status string `json:"status"`
}

// CommerceContractBatchReviewReq 只允许提交审核，不能指定审批结果。
type CommerceContractBatchReviewReq struct {
	g.Meta `path:"/contract/batch-review" method:"post" tags:"商业化" summary:"批量提交合同审核"`
	Ids    []string `json:"ids" v:"required|max-length:100|foreach|length:1,32#common.batch_ids_required|common.batch_limit||common.batch_id_invalid"`
}
type CommerceContractBatchReviewRes struct{}
