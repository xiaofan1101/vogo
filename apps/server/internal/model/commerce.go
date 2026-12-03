package model

// CommerceSubscriptionListInput 订阅列表查询参数。
type CommerceSubscriptionListInput struct {
	Page     int
	PageSize int
	TenantId string
	Status   string
}

type CommerceSubscriptionListOutput struct {
	Items []CommerceSubscriptionItem
	Total int
}

type CommerceSubscriptionItem struct {
	Id          string `json:"id"`
	TenantId    string `json:"tenant_id"`
	TenantName  string `json:"tenant_name"`
	PackageId   string `json:"package_id"`
	PackageName string `json:"package_name"`
	Status      string `json:"status"`
	StartAt     string `json:"start_at"`
	ExpireAt    string `json:"expire_at"`
	AutoRenew   bool   `json:"auto_renew"`
	CreatedAt   string `json:"created_at"`
}

type CommerceOrderListInput struct {
	Page     int
	PageSize int
	TenantId string
	Status   int
	OrderNo  string
}

type CommerceOrderListOutput struct {
	Items []CommerceOrderItem
	Total int
}

type CommerceOrderItem struct {
	Id          string `json:"id"`
	OrderNo     string `json:"order_no"`
	TenantId    string `json:"tenant_id"`
	TenantName  string `json:"tenant_name"`
	PackageId   string `json:"package_id"`
	PackageName string `json:"package_name"`
	Subject     string `json:"subject"`
	AmountCents int64  `json:"amount_cents"`
	Currency    string `json:"currency"`
	Months      int    `json:"months"`
	Status      int    `json:"status"`
	PayMethod   string `json:"pay_method"`
	OrderType   string `json:"order_type"`
	PaidAt      string `json:"paid_at"`
	CreatedAt   string `json:"created_at"`
}

type CommerceOrderCreateInput struct {
	TenantId        string
	PackageId       string
	Months          int
	UnitAmountCents int64
	Currency        string
	Subject         string
}

type CommerceOrderCreateOutput struct {
	Id          string
	OrderNo     string
	AmountCents int64
}

type CommerceOrderCloseInput struct {
	OrderId string
}

// CommerceOrderPayInput 后台确认收款参数：VoucherNo 是收款凭证号，Remark 是可选备注。
type CommerceOrderPayInput struct {
	OrderId   string
	Provider  string
	VoucherNo string
	Remark    string
}

type CommerceOrderPayOutput struct {
	OrderId  string
	Status   int
	ExpireAt string
}

type CommercePaymentCallbackInput struct {
	Provider        string
	OrderId         string
	ProviderTradeNo string
	AmountCents     int64
	Timestamp       string
	Nonce           string
	Signature       string
}

type CommercePaymentCallbackOutput struct {
	OrderId  string
	Status   int
	ExpireAt string
}

type CommercePaymentListInput struct {
	Page     int
	PageSize int
	TenantId string
	OrderId  string
	Provider string
}

type CommercePaymentListOutput struct {
	Items []CommercePaymentItem
	Total int
}

type CommercePaymentItem struct {
	Id              string `json:"id"`
	TenantId        string `json:"tenant_id"`
	OrderId         string `json:"order_id"`
	OrderNo         string `json:"order_no"`
	Provider        string `json:"provider"`
	ProviderTradeNo string `json:"provider_trade_no"`
	AmountCents     int64  `json:"amount_cents"`
	Status          string `json:"status"`
	PaidAt          string `json:"paid_at"`
	CreatedAt       string `json:"created_at"`
	Remark          string `json:"remark"`
	ConfirmedByName string `json:"confirmed_by_name"`
	ConfirmedAt     string `json:"confirmed_at"`
}

type CommercePaymentChannelListOutput struct {
	Items []CommercePaymentChannelItem
}

type CommercePaymentChannelListInput struct{}

type CommercePaymentChannelItem struct {
	Code          string
	Name          string
	ManualConfirm bool
}

type CommercePaymentConfigOutput struct {
	Items []CommercePaymentProviderConfigItem
}

type CommercePaymentConfigInput struct{}

type CommercePaymentProviderConfigItem struct {
	Code                         string
	Name                         string
	Enabled                      bool
	ManualConfirm                bool
	AppId                        string
	NotifyUrl                    string
	GatewayUrl                   string
	BaseUrl                      string
	MchId                        string
	MerchantSerialNo             string
	CallbackSecretConfigured     bool
	PrivateKeyConfigured         bool
	AlipayPublicKeyConfigured    bool
	AppAuthTokenConfigured       bool
	MerchantPrivateKeyConfigured bool
	ApiV3KeyConfigured           bool
	PlatformPublicKeyConfigured  bool
}

type CommercePaymentConfigSaveInput struct {
	Code               string
	Name               string
	Enabled            bool
	ManualConfirm      bool
	AppId              string
	NotifyUrl          string
	GatewayUrl         string
	PrivateKey         string
	AlipayPublicKey    string
	AppAuthToken       string
	BaseUrl            string
	MchId              string
	MerchantSerialNo   string
	MerchantPrivateKey string
	ApiV3Key           string
	PlatformPublicKey  string
	CallbackSecret     string
}

type CommercePaymentConfigSaveOutput struct{}

type CommerceRefundListInput struct {
	Page     int
	PageSize int
	TenantId string
	OrderId  string
	Status   string
}

type CommerceRefundListOutput struct {
	Items []CommerceRefundItem
	Total int
}

type CommerceRefundItem struct {
	Id               string `json:"id"`
	TenantId         string `json:"tenant_id"`
	OrderId          string `json:"order_id"`
	OrderNo          string `json:"order_no"`
	AmountCents      int64  `json:"amount_cents"`
	Status           string `json:"status"`
	Reason           string `json:"reason"`
	RefundedAt       string `json:"refunded_at"`
	CreatedAt        string `json:"created_at"`
	Provider         string `json:"provider"`
	ProviderRefundNo string `json:"provider_refund_no"`
	LastErrorCode    string `json:"last_error_code"`
}

type CommerceRefundCreateInput struct {
	RequestId   string
	OrderId     string
	AmountCents int64
	Reason      string
}

type CommerceRefundCreateOutput struct {
	Id     string
	Status string
}

type CommercePaymentReconcileInput struct {
	Provider string
	Offset   int
	Limit    int
}

type CommercePaymentReconcileOutput struct {
	Checked       int
	Mismatch      int
	NextOffset    int
	HasMore       bool
	RefundChecked int
	RefundErrors  int
}

type CommerceInvoiceListInput struct {
	Page     int
	PageSize int
	TenantId string
	Status   string
}

type CommerceInvoiceListOutput struct {
	Items []CommerceInvoiceItem
	Total int
}

type CommerceInvoiceItem struct {
	Id           string `json:"id"`
	TenantId     string `json:"tenant_id"`
	TenantName   string `json:"tenant_name"`
	OrderId      string `json:"order_id"`
	OrderNo      string `json:"order_no"`
	Title        string `json:"title"`
	TaxNo        string `json:"tax_no"`
	InvoiceNo    string `json:"invoice_no"`
	AmountCents  int64  `json:"amount_cents"`
	Status       string `json:"status"`
	Remark       string `json:"remark"`
	AttachmentId int64  `json:"attachment_id"`
	FileUrl      string `json:"file_url"`
	IssuedAt     string `json:"issued_at"`
	CreatedAt    string `json:"created_at"`
}

type CommerceInvoiceApplyInput struct {
	OrderId string
	Title   string
	TaxNo   string
	Remark  string
}

type CommerceInvoiceApplyOutput struct {
	Id string
}

type CommerceInvoiceStatusInput struct {
	Id           string
	Status       string
	InvoiceNo    string
	AttachmentId string
	FileUrl      string
	Remark       string
}

type CommerceInvoiceStatusOutput struct {
	Id     string
	Status string
}

type CommerceContractListInput struct {
	Page     int
	PageSize int
	TenantId string
	Status   string
}

type CommerceContractListOutput struct {
	Items []CommerceContractItem
	Total int
}

type CommerceContractItem struct {
	Id            string `json:"id"`
	TenantId      string `json:"tenant_id"`
	TenantName    string `json:"tenant_name"`
	OrderId       string `json:"order_id"`
	OrderNo       string `json:"order_no"`
	Name          string `json:"name"`
	AttachmentId  int64  `json:"attachment_id"`
	AttachmentUrl string `json:"attachment_url"`
	Status        string `json:"status"`
	Remark        string `json:"remark"`
	ReviewedAt    string `json:"reviewed_at"`
	ArchivedAt    string `json:"archived_at"`
	CreatedAt     string `json:"created_at"`
}

type CommerceContractSaveInput struct {
	Id            string
	OrderId       string
	Name          string
	AttachmentId  string
	AttachmentUrl string
	Status        string
	Remark        string
}

type CommerceContractSaveOutput struct {
	Id string
}

type CommerceContractStatusInput struct {
	Id     string
	Status string
	Remark string
}

type CommerceContractStatusOutput struct {
	Id     string
	Status string
}
