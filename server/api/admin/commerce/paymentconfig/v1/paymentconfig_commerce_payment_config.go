package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// CommercePaymentConfigReq 支付配置请求
type CommercePaymentConfigReq struct {
	g.Meta `path:"/payment/config" method:"get" tags:"商业化" summary:"获取支付配置"`
}

// CommercePaymentConfigRes 支付配置响应
type CommercePaymentConfigRes struct {
	Items []CommercePaymentProviderConfigItem `json:"items"`
}
