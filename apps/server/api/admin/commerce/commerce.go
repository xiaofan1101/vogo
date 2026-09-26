package commerce

import "github.com/gogf/gf/v2/frame/g"

// CommerceSubscriptionListReq 订阅列表请求
type CommerceSubscriptionListReq struct {
	g.Meta   `path:"/subscription/list" method:"get" tags:"商业化" summary:"获取租户订阅列表"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	TenantId string `json:"tenantId"`
	Status   string `json:"status"`
}

// CommerceSubscriptionListRes 订阅列表响应
type CommerceSubscriptionListRes struct {
	Items []CommerceSubscriptionItem `json:"items"`
	Total int                        `json:"total"`
}

// CommerceSubscriptionItem 订阅列表项
type CommerceSubscriptionItem struct {
	Id          string `json:"id"`
	TenantId    string `json:"tenantId"`
	TenantName  string `json:"tenantName"`
	PackageId   string `json:"packageId"`
	PackageName string `json:"packageName"`
	Status      string `json:"status"`
	StartAt     string `json:"startAt"`
	ExpireAt    string `json:"expireAt"`
	AutoRenew   bool   `json:"autoRenew"`
	CreatedAt   string `json:"createdAt"`
}

// CommerceOrderListReq 订单列表请求
type CommerceOrderListReq struct {
	g.Meta   `path:"/order/list" method:"get" tags:"商业化" summary:"获取租户订单列表"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	TenantId string `json:"tenantId"`
	Status   int    `json:"status"`
	OrderNo  string `json:"orderNo"`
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
	PaidAt      string `json:"paidAt"`
	CreatedAt   string `json:"createdAt"`
}

// CommerceOrderCreateReq 创建订单请求
type CommerceOrderCreateReq struct {
	g.Meta          `path:"/order/create" method:"post" tags:"商业化" summary:"创建租户续费订单"`
	TenantId        string `json:"tenantId" v:"required#租户ID不能为空"`
	PackageId       string `json:"packageId" v:"required#套餐ID不能为空"`
	Months          int    `json:"months" v:"required|min:1|max:120#订阅月数不能为空|订阅月数不能小于1|订阅月数不能超过120"`
	UnitAmountCents int64  `json:"unitAmountCents" v:"min:0#单月金额不能小于0"`
	Currency        string `json:"currency" d:"CNY"`
	Subject         string `json:"subject"`
}

// CommerceOrderCreateRes 创建订单响应
type CommerceOrderCreateRes struct {
	Id          string `json:"id"`
	OrderNo     string `json:"orderNo"`
	AmountCents int64  `json:"amountCents"`
}

// CommerceOrderPayReq 订单模拟支付请求
type CommerceOrderPayReq struct {
	g.Meta          `path:"/order/pay" method:"post" tags:"商业化" summary:"模拟支付租户订单"`
	OrderId         string `json:"orderId" v:"required#订单ID不能为空"`
	Provider        string `json:"provider" d:"mockpay"`
	ProviderTradeNo string `json:"providerTradeNo"`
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
	Provider        string `json:"provider" v:"required#支付渠道不能为空"`
	OrderId         string `json:"orderId" v:"required#订单ID不能为空"`
	ProviderTradeNo string `json:"providerTradeNo" v:"required#支付流水号不能为空"`
	AmountCents     int64  `json:"amountCents" v:"min:0#支付金额不能小于0"`
	Timestamp       string `json:"timestamp" v:"required#回调时间不能为空"`
	Nonce           string `json:"nonce" v:"required#随机串不能为空"`
	Signature       string `json:"signature" v:"required#签名不能为空"`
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
	g.Meta   `path:"/payment/list" method:"get" tags:"商业化" summary:"获取支付流水列表"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	TenantId string `json:"tenantId"`
	OrderId  string `json:"orderId"`
	Provider string `json:"provider"`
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

// CommercePaymentProviderConfigItem 支付渠道配置项
type CommercePaymentProviderConfigItem struct {
	Code                         string `json:"code"`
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
	Code               string `json:"code" v:"required#支付渠道不能为空"`
	Name               string `json:"name"`
	Enabled            bool   `json:"enabled"`
	ManualConfirm      bool   `json:"manualConfirm"`
	AppId              string `json:"appId"`
	NotifyUrl          string `json:"notifyUrl"`
	GatewayUrl         string `json:"gatewayUrl"`
	PrivateKey         string `json:"privateKey"`
	AlipayPublicKey    string `json:"alipayPublicKey"`
	AppAuthToken       string `json:"appAuthToken"`
	BaseUrl            string `json:"baseUrl"`
	MchId              string `json:"mchId"`
	MerchantSerialNo   string `json:"merchantSerialNo"`
	MerchantPrivateKey string `json:"merchantPrivateKey"`
	ApiV3Key           string `json:"apiV3Key"`
	PlatformPublicKey  string `json:"platformPublicKey"`
	CallbackSecret     string `json:"callbackSecret"`
}

// CommercePaymentConfigSaveRes 保存支付配置响应
type CommercePaymentConfigSaveRes struct{}

// CommercePaymentItem 支付流水列表项
type CommercePaymentItem struct {
	Id              string `json:"id"`
	TenantId        string `json:"tenantId"`
	OrderId         string `json:"orderId"`
	OrderNo         string `json:"orderNo"`
	Provider        string `json:"provider"`
	ProviderTradeNo string `json:"providerTradeNo"`
	AmountCents     int64  `json:"amountCents"`
	Status          string `json:"status"`
	PaidAt          string `json:"paidAt"`
	CreatedAt       string `json:"createdAt"`
}

// CommerceRefundListReq 退款列表请求
type CommerceRefundListReq struct {
	g.Meta   `path:"/refund/list" method:"get" tags:"商业化" summary:"获取退款列表"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	TenantId string `json:"tenantId"`
	OrderId  string `json:"orderId"`
	Status   string `json:"status"`
}

// CommerceRefundListRes 退款列表响应
type CommerceRefundListRes struct {
	Items []CommerceRefundItem `json:"items"`
	Total int                  `json:"total"`
}

// CommerceRefundItem 退款列表项
type CommerceRefundItem struct {
	Id               string `json:"id"`
	TenantId         string `json:"tenantId"`
	OrderId          string `json:"orderId"`
	OrderNo          string `json:"orderNo"`
	AmountCents      int64  `json:"amountCents"`
	Status           string `json:"status"`
	Reason           string `json:"reason"`
	RefundedAt       string `json:"refundedAt"`
	CreatedAt        string `json:"createdAt"`
	Provider         string `json:"provider"`
	ProviderRefundNo string `json:"providerRefundNo"`
	LastErrorCode    string `json:"lastErrorCode"`
}

// CommerceRefundCreateReq 创建退款请求
type CommerceRefundCreateReq struct {
	g.Meta      `path:"/refund/create" method:"post" tags:"商业化" summary:"创建订单退款" transaction:"service"`
	RequestId   string `json:"requestId" v:"required|regex:^[A-Za-z0-9_-]{16,32}$#退款请求号不能为空|退款请求号格式无效"`
	OrderId     string `json:"orderId" v:"required#订单ID不能为空"`
	AmountCents int64  `json:"amountCents" v:"required|min:1#退款金额不能为空|退款金额必须大于0"`
	Reason      string `json:"reason"`
}

// CommerceRefundCreateRes 创建退款响应
type CommerceRefundCreateRes struct {
	Id     string `json:"id"`
	Status string `json:"status"`
}

// CommercePaymentReconcileReq 支付对账请求
type CommercePaymentReconcileReq struct {
	g.Meta   `path:"/payment/reconcile" method:"post" tags:"商业化" summary:"执行支付对账" transaction:"service"`
	Provider string `json:"provider"`
	Offset   int    `json:"offset" d:"0" v:"min:0"`
	Limit    int    `json:"limit" d:"20" v:"min:1|max:100"`
}

// CommercePaymentReconcileRes 支付对账响应
type CommercePaymentReconcileRes struct {
	Checked       int  `json:"checked"`
	Mismatch      int  `json:"mismatch"`
	NextOffset    int  `json:"nextOffset"`
	HasMore       bool `json:"hasMore"`
	RefundChecked int  `json:"refundChecked"`
	RefundErrors  int  `json:"refundErrors"`
}

// CommerceInvoiceListReq 发票列表请求
type CommerceInvoiceListReq struct {
	g.Meta   `path:"/invoice/list" method:"get" tags:"商业化" summary:"获取发票列表"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	TenantId string `json:"tenantId"`
	Status   string `json:"status"`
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
	OrderId string `json:"orderId" v:"required#订单ID不能为空"`
	Title   string `json:"title" v:"required#发票抬头不能为空"`
	TaxNo   string `json:"taxNo"`
	Remark  string `json:"remark"`
}

// CommerceInvoiceApplyRes 发票申请响应
type CommerceInvoiceApplyRes struct {
	Id string `json:"id"`
}

// CommerceInvoiceStatusReq 发票状态流转请求
type CommerceInvoiceStatusReq struct {
	g.Meta       `path:"/invoice/status" method:"post" tags:"商业化" summary:"流转发票状态"`
	Id           string `json:"id" v:"required#发票ID不能为空"`
	Status       string `json:"status" v:"required#发票状态不能为空"`
	InvoiceNo    string `json:"invoiceNo"`
	AttachmentId string `json:"attachmentId"`
	FileUrl      string `json:"fileUrl" v:"max-length:512#电子发票文件地址不能超过512个字符"`
	Remark       string `json:"remark"`
}

// CommerceInvoiceStatusRes 发票状态流转响应
type CommerceInvoiceStatusRes struct {
	Id     string `json:"id"`
	Status string `json:"status"`
}

// CommerceContractListReq 合同列表请求
type CommerceContractListReq struct {
	g.Meta   `path:"/contract/list" method:"get" tags:"商业化" summary:"获取合同列表"`
	Page     int    `json:"page" d:"1" v:"min:1"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:100"`
	TenantId string `json:"tenantId"`
	Status   string `json:"status"`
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
	Id            string `json:"id"`
	OrderId       string `json:"orderId" v:"required#订单ID不能为空"`
	Name          string `json:"name" v:"required#合同名称不能为空"`
	AttachmentId  string `json:"attachmentId"`
	AttachmentUrl string `json:"attachmentUrl"`
	Status        string `json:"status" d:"draft"`
	Remark        string `json:"remark"`
}

// CommerceContractSaveRes 合同保存响应
type CommerceContractSaveRes struct {
	Id string `json:"id"`
}

// CommerceContractStatusReq 合同状态流转请求
type CommerceContractStatusReq struct {
	g.Meta `path:"/contract/status" method:"post" tags:"商业化" summary:"流转合同状态"`
	Id     string `json:"id" v:"required#合同ID不能为空"`
	Status string `json:"status" v:"required#合同状态不能为空"`
	Remark string `json:"remark"`
}

// CommerceContractStatusRes 合同状态流转响应
type CommerceContractStatusRes struct {
	Id     string `json:"id"`
	Status string `json:"status"`
}
