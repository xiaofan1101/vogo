package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// UpdateReq 保存支付配置请求
type UpdateReq struct {
	g.Meta             `path:"/payment/config/update" method:"post" tags:"商业化" summary:"修改支付配置"`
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

// UpdateRes 保存支付配置响应
type UpdateRes struct{}
