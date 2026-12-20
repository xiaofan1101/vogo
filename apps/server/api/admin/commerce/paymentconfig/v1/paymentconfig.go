package v1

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
